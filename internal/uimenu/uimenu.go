// Package uimenu adds the gateway usage item to Antigravity's model picker.
//
// Antigravity renders its hub in an Electron window. The model picker's native
// "View Usage" entry is backed by Google's quota API and is hidden when the app
// runs through a local gateway. There is no plugin hook for that popup, so this
// package attaches to the app's opt-in DevTools port and injects a small,
// self-contained menu item. It does not patch or modify the app binary.
//
// The injector only talks to loopback: the DevTools port is local and the
// injected script reads the gateway's metadata-only /usage.json endpoint.
package uimenu

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

//go:embed inject.js
var injectJS string

const (
	defaultGatewayURL    = "http://127.0.0.1:4981"
	scanInterval         = 3 * time.Second
	refreshInterval      = 10 * time.Second
	targetPrefix         = "https://127.0.0.1:"
	debugPortFile        = "DevToolsActivePort"
	defaultFiveHourLimit = 13
	defaultWeeklyLimit   = 50
	fiveHourLimitEnv     = "AGY_5H_LIMIT"
	weeklyLimitEnv       = "AGY_WEEKLY_LIMIT"
)

// Options configures the injector. Zero values are safe.
type Options struct {
	// GatewayURL is the local gateway origin embedded in the injected script.
	GatewayURL string
	// PortFile overrides the DevToolsActivePort path (tests and non-standard
	// Antigravity installs).
	PortFile string
	// DebugPort overrides the port from PortFile. Tests use it.
	DebugPort string
}

// Enabled reports whether the injector should run. It is on by default and can
// be disabled with AGY_UI_MENU=0 for users who do not want the opt-in debug port.
func Enabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AGY_UI_MENU"))) {
	case "0", "false", "off", "no":
		return false
	default:
		return true
	}
}

// LoopbackURL returns the browser-facing origin of a gateway bound to a local
// port. The injector always talks to 127.0.0.1, even if the listener is bound to
// a wildcard address.
func LoopbackURL(port string) string {
	port = strings.TrimSpace(port)
	if port == "" {
		port = "4981"
	}
	return "http://127.0.0.1:" + port
}

// DefaultGatewayURL resolves the port from the environment. Callers that have
// already loaded the config should use LoopbackURL with the resolved port.
func DefaultGatewayURL() string {
	return LoopbackURL(os.Getenv("PORT"))
}

// budgetLimit reads a positive request budget from the environment. The model
// picker labels the value as a local gateway budget, never as Google quota.
func budgetLimit(name string, fallback int) string {
	value := strings.TrimSpace(os.Getenv(name))
	number, err := strconv.Atoi(value)
	if err != nil || number <= 0 {
		number = fallback
	}
	return strconv.Itoa(number)
}

// buildScript fills the placeholders in inject.js. Keeping this in one place
// lets tests exercise the same substitution the injector uses at runtime.
func buildScript(gateway string) string {
	script := strings.ReplaceAll(injectJS, "__AGYB_GATEWAY_URL__", gateway)
	script = strings.ReplaceAll(script, "__AGYB_5H_LIMIT__", budgetLimit(fiveHourLimitEnv, defaultFiveHourLimit))
	script = strings.ReplaceAll(script, "__AGYB_WEEKLY_LIMIT__", budgetLimit(weeklyLimitEnv, defaultWeeklyLimit))
	return script
}

// Run watches Antigravity's DevTools endpoint and keeps the injected menu
// installed. It blocks until ctx is canceled.
func Run(ctx context.Context, opts Options) {
	gateway := strings.TrimRight(strings.TrimSpace(opts.GatewayURL), "/")
	if gateway == "" {
		gateway = defaultGatewayURL
	}
	script := buildScript(gateway)
	m := &manager{
		script:  script,
		clients: make(map[string]*cdpClient),
		opts:    opts,
	}
	m.scan(ctx)
	ticker := time.NewTicker(scanInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			m.closeAll()
			return
		case <-ticker.C:
			m.scan(ctx)
		}
	}
}

type manager struct {
	mu      sync.Mutex
	script  string
	clients map[string]*cdpClient
	opts    Options
	port    string
}

func (m *manager) scan(ctx context.Context) {
	port := debugPort(m.opts)
	if port == "" {
		m.closeAll()
		return
	}
	targets, err := listTargets(port)
	if err != nil {
		m.closeAll()
		return
	}
	live := make(map[string]bool, len(targets))
	for _, target := range targets {
		if !isHubPage(target) {
			continue
		}
		live[target.ID] = true
		m.mu.Lock()
		client, exists := m.clients[target.ID]
		if exists && client.isClosed() {
			delete(m.clients, target.ID)
			exists = false
		}
		m.mu.Unlock()
		if exists {
			continue
		}
		client, err := newCDPClient(target.WebSocketDebuggerURL)
		if err != nil {
			continue
		}
		m.mu.Lock()
		m.clients[target.ID] = client
		m.mu.Unlock()
		go client.run(ctx, m.script)
		debugf("attached to %s", target.URL)
	}
	m.mu.Lock()
	for id, client := range m.clients {
		if !live[id] {
			client.close()
			delete(m.clients, id)
		}
	}
	m.mu.Unlock()
}

func (m *manager) closeAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, client := range m.clients {
		client.close()
		delete(m.clients, id)
	}
}

type cdpTarget struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	Title                string `json:"title"`
	URL                  string `json:"url"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

func isHubPage(target cdpTarget) bool {
	if target.Type != "page" || target.WebSocketDebuggerURL == "" {
		return false
	}
	return strings.HasPrefix(target.URL, targetPrefix) ||
		strings.HasPrefix(target.URL, "https://localhost:")
}

func listTargets(port string) ([]cdpTarget, error) {
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get(fmt.Sprintf("http://127.0.0.1:%s/json/list", port))
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("devtools list: HTTP %d", response.StatusCode)
	}
	var targets []cdpTarget
	if err := json.NewDecoder(response.Body).Decode(&targets); err != nil {
		return nil, err
	}
	return targets, nil
}

// debugPort resolves the DevTools port. Antigravity is launched with
// --remote-debugging-port=0 by agyb install; Chromium then writes the chosen
// port to DevToolsActivePort in the app's userData directory.
func debugPort(opts Options) string {
	if port := strings.TrimSpace(opts.DebugPort); port != "" {
		return port
	}
	if port := strings.TrimSpace(os.Getenv("AGY_ANTIGRAVITY_DEBUG_PORT")); port != "" {
		return port
	}
	path := strings.TrimSpace(opts.PortFile)
	if path == "" {
		path = defaultPortFile()
	}
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return parsePortFile(string(data))
}

func parsePortFile(data string) string {
	lines := strings.Split(strings.TrimSpace(data), "\n")
	if len(lines) == 0 {
		return ""
	}
	port := strings.TrimSpace(lines[0])
	if port == "" {
		return ""
	}
	for _, r := range port {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return port
}

func defaultPortFile() string {
	configDir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(configDir) == "" {
		return ""
	}
	for _, name := range []string{"Antigravity", "antigravity"} {
		path := filepath.Join(configDir, name, debugPortFile)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return filepath.Join(configDir, "Antigravity", debugPortFile)
}

type cdpClient struct {
	conn     *websocket.Conn
	mu       sync.Mutex
	nextID   int64
	closed   chan struct{}
	closeOne sync.Once
}

func newCDPClient(wsURL string) (*cdpClient, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	conn, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		return nil, err
	}
	return &cdpClient{conn: conn, closed: make(chan struct{})}, nil
}

func (c *cdpClient) run(ctx context.Context, script string) {
	defer c.close()
	go c.readLoop()

	_ = c.send("Page.enable", nil)
	_ = c.send("Runtime.enable", nil)
	_ = c.send("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": script})
	c.inject(script)

	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.closed:
			return
		case <-ticker.C:
			// The script has an idempotency guard, so a periodic evaluate
			// repairs the menu after a renderer reload even if the
			// addScriptToEvaluateOnNewDocument registration was dropped.
			c.inject(script)
		}
	}
}

func (c *cdpClient) inject(script string) {
	_ = c.send("Runtime.evaluate", map[string]any{
		"expression":    script,
		"returnByValue": true,
		"awaitPromise":  false,
	})
}

func (c *cdpClient) send(method string, params any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	message := map[string]any{"id": c.nextID, "method": method}
	if params != nil {
		message["params"] = params
	}
	select {
	case <-c.closed:
		return fmt.Errorf("devtools connection closed")
	default:
	}
	return c.conn.WriteJSON(message)
}

func (c *cdpClient) readLoop() {
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			c.close()
			return
		}
	}
}

func (c *cdpClient) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

func (c *cdpClient) close() {
	c.closeOne.Do(func() {
		close(c.closed)
		_ = c.conn.Close()
	})
}

func debugf(format string, args ...any) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AGY_UI_MENU_DEBUG"))) {
	case "1", "true", "on", "yes":
		fmt.Fprintf(os.Stderr, "[ui-menu] "+format+"\n", args...)
	}
}
