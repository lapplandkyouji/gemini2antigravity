// Package setup reads and writes the shared Antigravity configuration that
// points the App and CLI at this local gateway. It deliberately edits only the
// gateway, models and one reasoning-display user setting, preserving plugins,
// sidecars and all other userSettings.
package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/providers"
)

const (
	DefaultPort           = "4981"
	DefaultWireProtocol   = "genai"
	DefaultMaxTokens      = 128000
	DefaultMaxOutputToken = 65535
	DefaultThinkingLevel  = "high"
)

// Gateway mirrors the Antigravity config.gateway object.
type Gateway struct {
	Enabled      bool   `json:"enabled"`
	URL          string `json:"url"`
	APIKey       string `json:"apiKey,omitempty"`
	WireProtocol string `json:"wireProtocol,omitempty"`
}

// Models mirrors the Antigravity config.models object.
type Models struct {
	DefaultModelID string  `json:"defaultModelId,omitempty"`
	List           []Model `json:"list"`
}

// Model is one entry in config.models.list.
type Model struct {
	ModelID          string `json:"modelId"`
	DisplayName      string `json:"displayName,omitempty"`
	MaxTokens        int    `json:"maxTokens,omitempty"`
	MaxOutputTokens  int    `json:"maxOutputTokens,omitempty"`
	SupportsThinking bool   `json:"supportsThinking,omitempty"`
	SupportsImages   bool   `json:"supportsImages,omitempty"`
	ThinkingLevel    string `json:"thinkingLevel,omitempty"`
}

type InstallOptions struct {
	ConfigPath      string
	Port            string
	URL             string
	APIKey          string
	WireProtocol    string
	ModelsURL       string
	ModelIDs        []string
	DefaultModel    string
	MaxTokens       int
	MaxOutputTokens int
	ThinkingLevel   string
	GatewayOnly     bool
	NoUsagePanel    bool
	NoUsageMenu     bool
	Autostart       bool
	Force           bool
	DryRun          bool
}

type UninstallOptions struct {
	ConfigPath     string
	KeepUsagePanel bool
	KeepUsageMenu  bool
	KeepAutostart  bool
	Force          bool
	DryRun         bool
}

type DoctorOptions struct {
	ConfigPath string
	URL        string
	APIKey     string
}

// ConfigPath returns the shared Antigravity config path for this user.
func ConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".gemini", "config", "config.json"), nil
}

func normalizeURL(raw string, port string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if port == "" {
			port = DefaultPort
		}
		return "http://127.0.0.1:" + port
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "http://" + raw
	}
	return strings.TrimRight(raw, "/")
}

func normalizeOptions(opts *InstallOptions) error {
	if opts.ConfigPath == "" {
		path, err := ConfigPath()
		if err != nil {
			return err
		}
		opts.ConfigPath = path
	}
	opts.Port = strings.TrimSpace(opts.Port)
	if opts.Port == "" {
		opts.Port = DefaultPort
	}
	opts.URL = normalizeURL(opts.URL, opts.Port)
	opts.WireProtocol = strings.ToLower(strings.TrimSpace(opts.WireProtocol))
	if opts.WireProtocol == "" {
		opts.WireProtocol = DefaultWireProtocol
	}
	if opts.WireProtocol != "genai" && opts.WireProtocol != "openai" {
		return fmt.Errorf("invalid wire protocol %q: use genai or openai", opts.WireProtocol)
	}
	if opts.ModelsURL == "" {
		opts.ModelsURL = opts.URL + "/v1beta/models"
	}
	if opts.MaxTokens <= 0 {
		opts.MaxTokens = DefaultMaxTokens
	}
	if opts.MaxOutputTokens <= 0 {
		opts.MaxOutputTokens = DefaultMaxOutputToken
	}
	opts.ThinkingLevel = strings.ToLower(strings.TrimSpace(opts.ThinkingLevel))
	if opts.ThinkingLevel == "" {
		opts.ThinkingLevel = DefaultThinkingLevel
	}
	switch opts.ThinkingLevel {
	case "low", "medium", "high":
	case "xhigh", "max", "minimal", "none":
		opts.ThinkingLevel = "high"
	default:
		return fmt.Errorf("invalid thinking level %q: use low, medium or high", opts.ThinkingLevel)
	}
	return nil
}

// Install merges the gateway and models blocks into the Antigravity config.
func Install(opts InstallOptions) error {
	if err := normalizeOptions(&opts); err != nil {
		return err
	}
	running, err := AntigravityRunning()
	if err != nil {
		return fmt.Errorf("check Antigravity processes: %w", err)
	}
	if running && !opts.Force && !opts.DryRun {
		return errors.New("Antigravity is running; quit the App and CLI completely before install (or pass --force)")
	}

	raw, err := readObject(opts.ConfigPath)
	if err != nil {
		return err
	}
	// Capture the user's original Conversation steps preference before enabling
	// verbose mode, so uninstall can put it back. A state file from an earlier
	// install wins, which keeps the true original across reinstalls.
	state, err := captureVerboseState(raw, opts.ConfigPath)
	if err != nil {
		return err
	}

	models := &Models{}
	if !opts.GatewayOnly {
		modelIDs := opts.ModelIDs
		if len(modelIDs) == 0 {
			found, fetchErr := FetchModels(opts.ModelsURL, opts.APIKey)
			if fetchErr != nil {
				return fmt.Errorf("could not fetch models from %s: %w; start `g2a serve` first, pass --models-url, or use --gateway-only", opts.ModelsURL, fetchErr)
			}
			for _, m := range found {
				models.List = append(models.List, toConfigModels(m, opts)...)
			}
			modelIDs = modelIDsFromModels(models.List)
		} else {
			for _, id := range modelIDs {
				id = strings.TrimSpace(id)
				if id == "" {
					continue
				}
				models.List = append(models.List, toConfigModels(modelInfo{ID: id, DisplayName: id}, opts)...)
			}
		}
		models.List = dedupeModels(models.List)
		if len(models.List) == 0 {
			return errors.New("no models found; use --gateway-only to install without a model list")
		}
		models.DefaultModelID = defaultModelForInstall(raw, models.List, opts.DefaultModel, opts.ThinkingLevel)
	}

	raw["gateway"] = Gateway{
		Enabled:      true,
		URL:          opts.URL,
		APIKey:       strings.TrimSpace(opts.APIKey),
		WireProtocol: opts.WireProtocol,
	}
	// Antigravity hides planner thought summaries unless this Appearance >
	// Chat > Conversation steps preference is Verbose. The hub still records
	// them, so enabling the preference is all that visible reasoning needs.
	enableVerboseSteps(raw)
	if opts.GatewayOnly {
		delete(raw, "models")
	} else {
		raw["models"] = models
	}

	if opts.DryRun {
		return printJSON(raw)
	}
	panelDir := ""
	if !opts.NoUsagePanel {
		dir, err := writeUsagePanel(opts.ConfigPath)
		if err != nil {
			return usagePanelInstallError(err)
		}
		panelDir = dir
	}
	if err := writeVerboseState(opts.ConfigPath, state); err != nil {
		return err
	}
	if err := backupFile(opts.ConfigPath); err != nil {
		return err
	}
	if err := writeObjectAtomic(opts.ConfigPath, raw); err != nil {
		return err
	}
	menuShortcuts := 0
	var menuErr error
	if !opts.NoUsageMenu {
		menuShortcuts, menuErr = installUsageMenuShortcuts(opts.ConfigPath)
	}

	fmt.Printf("Installed Antigravity gateway at %s\n", opts.URL)
	fmt.Printf("Config: %s\n", opts.ConfigPath)
	if opts.GatewayOnly {
		fmt.Println("Models: live catalog from the gateway")
	} else {
		fmt.Printf("Models: %d (default %s)\n", len(models.List), models.DefaultModelID)
	}
	fmt.Println("Reasoning: verbose view enabled (thoughts appear when Gemini Web returns them)")
	if panelDir != "" {
		fmt.Printf("Usage panel: %s\n", panelDir)
		fmt.Println("  Side pane: Plugins > Gateway Usage")
	}
	if !opts.NoUsageMenu {
		switch {
		case menuErr != nil:
			fmt.Printf("Usage menu: warning: %v\n", menuErr)
			fmt.Println("  Start Antigravity with --remote-debugging-port=0 to enable it.")
		case menuShortcuts > 0:
			fmt.Printf("Usage menu: enabled in %d Antigravity shortcut(s)\n", menuShortcuts)
			fmt.Println("  Model picker: View Usage")
		default:
			fmt.Println("Usage menu: no Antigravity shortcut found")
			fmt.Println("  Start Antigravity with --remote-debugging-port=0 to enable it.")
		}
	}
	if opts.Autostart {
		if err := EnableGatewayAutostart(); err != nil {
			fmt.Printf("Autostart: warning: %v\n", err)
		} else if status, err := GatewayAutostartStatus(); err == nil {
			fmt.Printf("Autostart: enabled at %s\n", status.Path)
		} else {
			fmt.Println("Autostart: enabled")
		}
	}
	fmt.Println("Restart Antigravity to load the new configuration.")
	return nil
}

// enableVerboseSteps turns on Antigravity's detailed conversation view, which
// is what renders planner thought summaries. Other user settings are preserved.
func enableVerboseSteps(raw map[string]any) {
	settings, ok := raw["userSettings"].(map[string]any)
	if !ok {
		settings = map[string]any{}
	}
	settings["verboseConversationSteps"] = true
	raw["userSettings"] = settings
}

// verboseState records what the installer changed, so uninstall can undo only
// that change and leave later user edits alone. Existed distinguishes a false
// preference from an absent key.
type verboseState struct {
	Existed bool `json:"existed"`
	Value   bool `json:"value,omitempty"`
}

func verboseStatePath(configPath string) string {
	return configPath + ".g2a-state.json"
}

// captureVerboseState reads the original preference. An existing state file is
// kept as-is, so running install twice does not record the value install wrote.
func captureVerboseState(raw map[string]any, configPath string) (*verboseState, error) {
	statePath := verboseStatePath(configPath)
	data, err := os.ReadFile(statePath)
	if err == nil {
		var state verboseState
		if err := json.Unmarshal(data, &state); err != nil {
			return nil, fmt.Errorf("parse %s: %w; remove it and reinstall", statePath, err)
		}
		return &state, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	settings, _ := raw["userSettings"].(map[string]any)
	value, existed := settings["verboseConversationSteps"].(bool)
	return &verboseState{Existed: existed, Value: value}, nil
}

func writeVerboseState(configPath string, state *verboseState) error {
	if state == nil {
		return nil
	}
	return writeObjectAtomic(verboseStatePath(configPath), map[string]any{
		"existed": state.Existed,
		"value":   state.Value,
	})
}

// readVerboseState returns nil when the config has no state from this installer.
func readVerboseState(configPath string) (*verboseState, error) {
	data, err := os.ReadFile(verboseStatePath(configPath))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var state verboseState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("parse %s: %w", verboseStatePath(configPath), err)
	}
	return &state, nil
}

// restoreVerboseSteps puts the original preference back, but only while it is
// still the true value the installer wrote. A user who switched it off in the
// meantime keeps that choice.
func restoreVerboseSteps(raw map[string]any, state *verboseState) {
	if state == nil {
		return
	}
	settings, ok := raw["userSettings"].(map[string]any)
	if !ok {
		return
	}
	current, ok := settings["verboseConversationSteps"].(bool)
	if !ok || !current {
		return
	}
	if state.Existed {
		settings["verboseConversationSteps"] = state.Value
		return
	}
	delete(settings, "verboseConversationSteps")
}

// Uninstall removes only the gateway and models blocks.
func Uninstall(opts UninstallOptions) error {
	if opts.ConfigPath == "" {
		path, err := ConfigPath()
		if err != nil {
			return err
		}
		opts.ConfigPath = path
	}
	running, err := AntigravityRunning()
	if err != nil {
		return fmt.Errorf("check Antigravity processes: %w", err)
	}
	if running && !opts.Force && !opts.DryRun {
		return errors.New("Antigravity is running; quit the App and CLI completely before uninstall (or pass --force)")
	}
	raw, err := readObject(opts.ConfigPath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Printf("No config at %s; nothing to uninstall.\n", opts.ConfigPath)
			if !opts.DryRun {
				removeGatewayAutostart(opts.KeepAutostart)
			}
			return nil
		}
		return err
	}
	state, err := readVerboseState(opts.ConfigPath)
	if err != nil {
		return err
	}
	delete(raw, "gateway")
	delete(raw, "models")
	restoreVerboseSteps(raw, state)
	removePanel := !opts.KeepUsagePanel && usagePanelManaged(opts.ConfigPath)
	if removePanel {
		removeSidecarState(raw, usageSidecarID)
	}
	if opts.DryRun {
		return printJSON(raw)
	}
	if err := backupFile(opts.ConfigPath); err != nil {
		return err
	}
	if err := writeObjectAtomic(opts.ConfigPath, raw); err != nil {
		return err
	}
	if err := os.Remove(verboseStatePath(opts.ConfigPath)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if removePanel {
		if _, err := removeUsagePanel(opts.ConfigPath); err != nil {
			return fmt.Errorf("remove usage panel: %w", err)
		}
	}
	restoredShortcuts := 0
	var shortcutErr error
	if !opts.KeepUsageMenu {
		restoredShortcuts, shortcutErr = restoreUsageMenuShortcuts(opts.ConfigPath)
	}
	fmt.Printf("Removed gateway and models from %s\n", opts.ConfigPath)
	if removePanel {
		fmt.Println("Removed the in-App usage panel.")
	}
	if !opts.KeepUsageMenu {
		switch {
		case shortcutErr != nil:
			fmt.Printf("Could not restore Antigravity shortcuts: %v\n", shortcutErr)
		case restoredShortcuts > 0:
			fmt.Printf("Restored the original arguments for %d Antigravity shortcut(s).\n", restoredShortcuts)
		}
	}
	if state != nil {
		fmt.Println("Restored the previous Conversation steps preference.")
	}
	removeGatewayAutostart(opts.KeepAutostart)
	fmt.Println("Restart Antigravity to restore normal sign-in and native models.")
	return nil
}

// removeGatewayAutostart cleans up the opt-in sign-in entry during uninstall.
// A missing entry, an unsupported platform, or a user who kept it is not an
// error: uninstall still restores the native models.
func removeGatewayAutostart(keep bool) {
	if keep {
		return
	}
	status, err := GatewayAutostartStatus()
	if err != nil || !status.Enabled {
		return
	}
	if err := DisableGatewayAutostart(); err != nil {
		fmt.Printf("Could not remove gateway autostart: %v\n", err)
		return
	}
	fmt.Println("Removed the gateway autostart entry.")
}

// Doctor prints the current configuration and checks the live gateway.
func Doctor(opts DoctorOptions) error {
	path := opts.ConfigPath
	if path == "" {
		var err error
		path, err = ConfigPath()
		if err != nil {
			return err
		}
	}
	fmt.Printf("Config: %s\n", path)
	raw, err := readObject(path)
	if err != nil {
		return err
	}
	gatewayRaw, ok := raw["gateway"]
	if !ok {
		fmt.Println("gateway: not configured")
	} else {
		encoded, _ := json.MarshalIndent(gatewayRaw, "", "  ")
		fmt.Printf("gateway: %s\n", encoded)
	}
	modelsRaw, ok := raw["models"]
	if !ok {
		fmt.Println("models: not configured (gateway must serve a live catalog)")
	} else {
		encoded, _ := json.MarshalIndent(modelsRaw, "", "  ")
		fmt.Printf("models: %s\n", encoded)
	}

	running, err := AntigravityRunning()
	if err != nil {
		fmt.Printf("process check: %v\n", err)
	} else if running {
		fmt.Println("Antigravity: running")
	} else {
		fmt.Println("Antigravity: not running")
	}

	url := normalizeURL(opts.URL, DefaultPort)
	if g, ok := gatewayRaw.(map[string]any); ok {
		if v, ok := g["url"].(string); ok && strings.TrimSpace(v) != "" {
			url = normalizeURL(v, DefaultPort)
		}
	}
	fmt.Printf("gateway health: ")
	resp, err := httpGet(context.Background(), url+"/health", opts.APIKey)
	if err != nil {
		fmt.Printf("FAIL (%v)\n", err)
	} else {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		fmt.Printf("%d %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	fmt.Printf("model catalog: ")
	models, err := FetchModels(url+"/v1beta/models", opts.APIKey)
	if err != nil {
		fmt.Printf("FAIL (%v)\n", err)
	} else {
		fmt.Printf("%d models\n", len(models))
		for _, m := range models {
			fmt.Printf("  - %s (%s)\n", m.ID, m.DisplayName)
		}
	}
	return nil
}

type modelInfo struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	// ThinkingLevels is nil when the gateway did not report levels (older
	// gateway), an empty slice when the model has none, and otherwise the
	// supported low/medium/high subset.
	ThinkingLevels []string `json:"thinking_levels"`
}

// FetchModels reads the gateway's live genai catalog, falling back to the
// OpenAI catalog shape. The gateway exposes both.
func FetchModels(modelsURL, apiKey string) ([]modelInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	resp, err := httpGet(ctx, modelsURL, apiKey)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var genai struct {
		Models []struct {
			Name           string   `json:"name"`
			DisplayName    string   `json:"displayName"`
			ThinkingLevels []string `json:"thinkingLevels"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &genai); err == nil && len(genai.Models) > 0 {
		out := make([]modelInfo, 0, len(genai.Models))
		for _, m := range genai.Models {
			id := strings.TrimPrefix(m.Name, "models/")
			if id == "" {
				continue
			}
			out = append(out, modelInfo{ID: id, DisplayName: m.DisplayName, ThinkingLevels: m.ThinkingLevels})
		}
		if len(out) > 0 {
			return out, nil
		}
	}

	var openai struct {
		Data []struct {
			ID      string `json:"id"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &openai); err == nil && len(openai.Data) > 0 {
		out := make([]modelInfo, 0, len(openai.Data))
		for _, m := range openai.Data {
			if m.ID != "" {
				out = append(out, modelInfo{ID: m.ID, DisplayName: m.ID})
			}
		}
		return out, nil
	}
	return nil, errors.New("no models in gateway response")
}

func httpGet(ctx context.Context, url, apiKey string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("x-goog-api-key", apiKey)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	return client.Do(req)
}

// ConfiguredGatewayURL returns the gateway URL from the shared config, falling
// back to the default loopback endpoint. The usage command uses it so a custom
// port in the config does not require repeating --url.
func ConfiguredGatewayURL(configPath string) string {
	if configPath == "" {
		path, err := ConfigPath()
		if err != nil {
			return normalizeURL("", DefaultPort)
		}
		configPath = path
	}
	raw, err := readObject(configPath)
	if err != nil {
		return normalizeURL("", DefaultPort)
	}
	if gatewayRaw, ok := raw["gateway"].(map[string]any); ok {
		if value, ok := gatewayRaw["url"].(string); ok && strings.TrimSpace(value) != "" {
			return normalizeURL(value, DefaultPort)
		}
	}
	return normalizeURL("", DefaultPort)
}

func toConfigModel(m modelInfo, opts InstallOptions) Model {
	name := strings.TrimSpace(m.DisplayName)
	if name == "" {
		name = m.ID
	}
	if !strings.Contains(strings.ToLower(name), "(web)") {
		name += " (Web)"
	}
	return Model{
		ModelID:          m.ID,
		DisplayName:      name,
		MaxTokens:        opts.MaxTokens,
		MaxOutputTokens:  opts.MaxOutputTokens,
		SupportsThinking: true,
		SupportsImages:   true,
		ThinkingLevel:    opts.ThinkingLevel,
	}
}

// toConfigModels turns one Web model into the picker entries this account can
// actually use. Antigravity has no separate thinking-effort control, so each
// supported level becomes an ID suffix and the gateway applies it per request.
// A model the catalog reports without levels gets one plain entry; a catalog
// that did not report levels (older gateway) keeps the historical three.
func toConfigModels(m modelInfo, opts InstallOptions) []Model {
	base := toConfigModel(m, opts)
	levels := m.ThinkingLevels
	if levels == nil {
		levels = providers.ThinkingEffortLevels()
	}
	if len(levels) == 0 {
		base.SupportsThinking = false
		base.ThinkingLevel = ""
		return []Model{base}
	}
	variants := make([]Model, 0, len(levels))
	for _, level := range levels {
		variant := base
		variant.ModelID = providers.ThinkingEffortModelID(m.ID, level)
		variant.DisplayName = fmt.Sprintf("%s · %s", base.DisplayName, strings.ToUpper(level[:1])+level[1:])
		variant.ThinkingLevel = level
		variants = append(variants, variant)
	}
	return variants
}

func dedupeModels(models []Model) []Model {
	seen := make(map[string]bool, len(models))
	out := models[:0]
	for _, model := range models {
		key := strings.ToLower(strings.TrimSpace(model.ModelID))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, model)
	}
	return out
}

func modelIDsFromModels(models []Model) []string {
	ids := make([]string, 0, len(models))
	for _, m := range models {
		ids = append(ids, m.ModelID)
	}
	return ids
}

// modelBaseName strips both the Web suffix and an effort suffix, so a requested
// name can be matched against any of its picker variants.
func modelBaseName(modelID string) string {
	base, _, variant := providers.SplitThinkingEffort(modelID)
	if !variant {
		base = modelID
	}
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(base), "-web"))
}

// geminiThinkingLevelRank orders the three effort names so a missing default
// can fall back the same way the Gemini Web picker does.
func geminiThinkingLevelRank(level string) int {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "low":
		return 1
	case "medium":
		return 2
	case "high":
		return 3
	default:
		return 0
	}
}

// existingDefaultModelID reads the model the user already selected. Reinstalling
// without --default-model should not silently switch their picker to model[0].
func existingDefaultModelID(raw map[string]any) string {
	models, ok := raw["models"].(map[string]any)
	if !ok {
		return ""
	}
	id, _ := models["defaultModelId"].(string)
	return strings.TrimSpace(id)
}

func defaultModelForInstall(raw map[string]any, models []Model, requested, effort string) string {
	if strings.TrimSpace(requested) == "" {
		requested = existingDefaultModelID(raw)
	}
	return chooseDefaultModel(models, requested, effort)
}

// chooseDefaultModel selects the variant for the requested model at the
// requested effort. It accepts a base Web ID, a legacy native name, or an exact
// effort variant, and falls back to Flash and then the first model.
func chooseDefaultModel(models []Model, requested, effort string) string {
	effort = strings.ToLower(strings.TrimSpace(effort))
	if effort == "" {
		effort = DefaultThinkingLevel
	}
	if requested = strings.TrimSpace(requested); requested != "" {
		if base, variantEffort, ok := providers.SplitThinkingEffort(requested); ok {
			requested = base
			effort = variantEffort
		}
		wantedBase := strings.ToLower(strings.TrimSuffix(requested, "-web"))
		for _, m := range models {
			if strings.EqualFold(m.ModelID, requested) {
				return m.ModelID
			}
			if modelBaseName(m.ModelID) != wantedBase {
				continue
			}
			if _, _, variant := providers.SplitThinkingEffort(m.ModelID); !variant || m.ThinkingLevel == effort {
				return m.ModelID
			}
		}
	}
	// Auto is the safest default: Google routes it to the models this account
	// may use. Prefer the requested effort, then the strongest offered level not
	// above it (Google's own clamping), then the weakest Auto entry.
	autoFallback, autoFallbackRank := "", -1
	effortRank := geminiThinkingLevelRank(effort)
	for _, m := range models {
		if modelBaseName(m.ModelID) != "gemini-auto" {
			continue
		}
		if m.ThinkingLevel == "" || m.ThinkingLevel == effort {
			return m.ModelID
		}
		if rank := geminiThinkingLevelRank(m.ThinkingLevel); rank <= effortRank && rank > autoFallbackRank {
			autoFallback, autoFallbackRank = m.ModelID, rank
		}
	}
	if autoFallback != "" {
		return autoFallback
	}
	for _, m := range models {
		if modelBaseName(m.ModelID) == "gemini-auto" {
			return m.ModelID
		}
	}
	for _, m := range models {
		if strings.Contains(strings.ToLower(modelBaseName(m.ModelID)), "flash") && m.ThinkingLevel == effort {
			return m.ModelID
		}
	}
	for _, m := range models {
		if m.ThinkingLevel == effort {
			return m.ModelID
		}
	}
	if len(models) > 0 {
		return models[0].ModelID
	}
	return ""
}

func readObject(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil
		}
		return nil, err
	}
	// A UTF-8 BOM from Notepad or a PowerShell redirect is not part of JSON.
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if raw == nil {
		raw = map[string]any{}
	}
	return raw, nil
}

func writeObjectAtomic(path string, raw map[string]any) error {
	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		// Windows cannot replace an existing file with os.Rename.
		if removeErr := os.Remove(path); removeErr != nil && !os.IsNotExist(removeErr) {
			return err
		}
		if err := os.Rename(tmpName, path); err != nil {
			return err
		}
	}
	return nil
}

func backupFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	backup := fmt.Sprintf("%s.bak-%s", path, time.Now().Format("20060102-150405"))
	if err := os.WriteFile(backup, data, 0o600); err != nil {
		return err
	}
	fmt.Printf("Backup: %s\n", backup)
	return nil
}

func printJSON(v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

// AntigravityRunning reports whether the Electron App or the agy CLI is
// currently running. Install should not race a process that rewrites config.
func AntigravityRunning() (bool, error) {
	if runtime.GOOS == "windows" {
		out, err := exec.Command("tasklist", "/FI", "IMAGENAME eq Antigravity.exe", "/NH").Output()
		if err != nil {
			return false, err
		}
		if strings.Contains(strings.ToLower(string(out)), "antigravity.exe") {
			return true, nil
		}
		out, err = exec.Command("tasklist", "/FI", "IMAGENAME eq agy.exe", "/NH").Output()
		if err != nil {
			return false, err
		}
		return strings.Contains(strings.ToLower(string(out)), "agy.exe"), nil
	}
	out, err := exec.Command("pgrep", "-f", "Antigravity|agy").Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return false, nil
		}
		return false, err
	}
	return len(strings.TrimSpace(string(out))) > 0, nil
}

// SortModels keeps generated configs deterministic.
func SortModels(models []Model) {
	sort.SliceStable(models, func(i, j int) bool { return models[i].ModelID < models[j].ModelID })
}
