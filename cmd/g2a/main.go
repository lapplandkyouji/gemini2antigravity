// Command g2a runs the Gemini2Antigravity gateway and manages its shared config.
//
//	g2a serve
//	g2a install --port 4981
//	g2a uninstall
//	g2a doctor
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/lapplandkyouji/gemini2antigravity/internal/commons/configs"
	"github.com/lapplandkyouji/gemini2antigravity/internal/modules"
	"github.com/lapplandkyouji/gemini2antigravity/internal/server"
	"github.com/lapplandkyouji/gemini2antigravity/internal/setup"
	"github.com/lapplandkyouji/gemini2antigravity/internal/uimenu"
	usagepkg "github.com/lapplandkyouji/gemini2antigravity/internal/usage"
	"github.com/lapplandkyouji/gemini2antigravity/pkg/logger"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

func main() {
	if len(os.Args) < 2 {
		runServer()
		return
	}
	switch strings.ToLower(os.Args[1]) {
	case "serve":
		runServer()
	case "install":
		os.Exit(runInstall(os.Args[2:]))
	case "uninstall":
		os.Exit(runUninstall(os.Args[2:]))
	case "doctor":
		os.Exit(runDoctor(os.Args[2:]))
	case "usage":
		os.Exit(runUsage(os.Args[2:]))
	case "autostart":
		os.Exit(runAutostart(os.Args[2:]))
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `Gemini2Antigravity - Antigravity gateway for Gemini Web

Commands:
  serve       start the local gateway (default)
  install     write ~/.gemini/config/config.json gateway + models
  uninstall   remove only the gateway and models blocks
  doctor      inspect the config and live gateway
  usage       show gateway token usage (dashboard: /usage)
  autostart   start the gateway at sign-in (enable, disable, status)

Run "g2a install -h" for install flags.
`)
}

func runServer() {
	app := fx.New(
		fx.Provide(
			configs.New,
			func(cfg *configs.Config) (*zap.Logger, error) {
				return logger.New(cfg.LogLevel)
			},
		),
		server.Module,
		modules.Module,
		fx.Invoke(startUsageMenu),
		fx.NopLogger,
	)
	app.Run()
}

// startUsageMenu injects the gateway usage item into Antigravity's model
// picker. It is best-effort: the gateway keeps serving when the app is not
// running, the DevTools port is closed, or AGY_UI_MENU=0.
func startUsageMenu(cfg *configs.Config, lc fx.Lifecycle) {
	if !uimenu.Enabled() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go uimenu.Run(ctx, uimenu.Options{
				GatewayURL: uimenu.LoopbackURL(cfg.Server.Port),
			})
			return nil
		},
		OnStop: func(context.Context) error {
			cancel()
			return nil
		},
	})
}

func runInstall(args []string) int {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	var opts setup.InstallOptions
	fs.StringVar(&opts.ConfigPath, "config", "", "Antigravity config path (default ~/.gemini/config/config.json)")
	fs.StringVar(&opts.Port, "port", setup.DefaultPort, "gateway port")
	fs.StringVar(&opts.URL, "url", "", "gateway URL (default http://127.0.0.1:<port>)")
	fs.StringVar(&opts.APIKey, "api-key", "", "gateway API key (must match AGY_BRIDGE_API_KEY)")
	fs.StringVar(&opts.WireProtocol, "wire", setup.DefaultWireProtocol, "wire protocol: genai or openai")
	fs.StringVar(&opts.ModelsURL, "models-url", "", "catalog URL (default <url>/v1beta/models)")
	fs.StringVar(&opts.DefaultModel, "default-model", "", "default model id (default: a flash model, else first)")
	fs.IntVar(&opts.MaxTokens, "max-tokens", setup.DefaultMaxTokens, "context window advertised to Antigravity")
	fs.IntVar(&opts.MaxOutputTokens, "max-output-tokens", setup.DefaultMaxOutputToken, "max output tokens advertised to Antigravity")
	fs.StringVar(&opts.ThinkingLevel, "thinking-level", setup.DefaultThinkingLevel, "thinking level: low, medium or high")
	fs.BoolVar(&opts.GatewayOnly, "gateway-only", false, "write only the gateway block and let Antigravity use the live catalog")
	fs.BoolVar(&opts.NoUsagePanel, "no-usage-panel", false, "skip the in-App usage side panel plugin")
	fs.BoolVar(&opts.NoUsageMenu, "no-usage-menu", false, "skip the model picker View Usage item")
	fs.BoolVar(&opts.Autostart, "autostart", false, "start the gateway at sign-in")
	fs.BoolVar(&opts.Force, "force", false, "write even if Antigravity is running")
	fs.BoolVar(&opts.DryRun, "dry-run", false, "print the merged config without writing")
	var modelList string
	fs.StringVar(&modelList, "models", "", "comma-separated model ids, instead of fetching the catalog")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	opts.ModelIDs = splitList(modelList)
	if err := setup.Install(opts); err != nil {
		fmt.Fprintln(os.Stderr, "install failed:", err)
		return 1
	}
	return 0
}

func runAutostart(args []string) int {
	fs := flag.NewFlagSet("autostart", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	action := "status"
	if fs.NArg() > 0 {
		action = strings.ToLower(fs.Arg(0))
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "usage: g2a autostart [enable|disable|status]")
		return 2
	}
	switch action {
	case "enable":
		if err := setup.EnableGatewayAutostart(); err != nil {
			fmt.Fprintln(os.Stderr, "autostart failed:", err)
			return 1
		}
	case "disable":
		if err := setup.DisableGatewayAutostart(); err != nil {
			fmt.Fprintln(os.Stderr, "autostart failed:", err)
			return 1
		}
	case "status":
	case "help", "-h", "--help":
		fmt.Fprint(os.Stderr, "usage: g2a autostart [enable|disable|status]\n")
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown autostart action %q\n\nusage: g2a autostart [enable|disable|status]\n", action)
		return 2
	}
	status, err := setup.GatewayAutostartStatus()
	if err != nil {
		fmt.Fprintln(os.Stderr, "autostart failed:", err)
		return 1
	}
	printAutostart(status)
	return 0
}

func printAutostart(status setup.AutostartStatus) {
	switch {
	case !status.Supported:
		fmt.Println("Autostart: not supported on this platform")
	case status.Enabled:
		fmt.Println("Autostart: enabled")
		if status.Path != "" {
			fmt.Printf("  Entry: %s\n", status.Path)
		}
		if status.Command != "" {
			fmt.Printf("  Command: %s\n", status.Command)
		}
		fmt.Println("  The gateway starts when you sign in, so Antigravity can use it immediately.")
	default:
		fmt.Println("Autostart: disabled")
		if status.Path != "" {
			fmt.Printf("  Entry: %s\n", status.Path)
		}
		if status.Command != "" {
			fmt.Printf("  Command: %s\n", status.Command)
		}
		fmt.Println("  Enable it with: g2a autostart enable")
	}
}

func runUninstall(args []string) int {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	var opts setup.UninstallOptions
	fs.StringVar(&opts.ConfigPath, "config", "", "Antigravity config path")
	fs.BoolVar(&opts.KeepUsagePanel, "keep-usage-panel", false, "keep the in-App usage side panel plugin")
	fs.BoolVar(&opts.KeepUsageMenu, "keep-usage-menu", false, "keep the model picker View Usage item")
	fs.BoolVar(&opts.KeepAutostart, "keep-autostart", false, "keep the gateway sign-in entry")
	fs.BoolVar(&opts.Force, "force", false, "write even if Antigravity is running")
	fs.BoolVar(&opts.DryRun, "dry-run", false, "print the result without writing")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if err := setup.Uninstall(opts); err != nil {
		fmt.Fprintln(os.Stderr, "uninstall failed:", err)
		return 1
	}
	return 0
}

func runDoctor(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	var opts setup.DoctorOptions
	fs.StringVar(&opts.ConfigPath, "config", "", "Antigravity config path")
	fs.StringVar(&opts.URL, "url", "", "gateway URL override")
	fs.StringVar(&opts.APIKey, "api-key", "", "gateway API key")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if err := setup.Doctor(opts); err != nil {
		fmt.Fprintln(os.Stderr, "doctor failed:", err)
		return 1
	}
	return 0
}

func runUsage(args []string) int {
	fs := flag.NewFlagSet("usage", flag.ContinueOnError)
	var (
		url    string
		apiKey string
		file   string
		asJSON bool
		open   bool
		recent int
	)
	fs.StringVar(&url, "url", "", "gateway URL (default from ~/.gemini/config/config.json)")
	fs.StringVar(&apiKey, "api-key", "", "gateway API key, when configured")
	fs.StringVar(&file, "file", "", "read this JSONL usage file instead of the gateway")
	fs.BoolVar(&asJSON, "json", false, "print the summary as JSON")
	fs.BoolVar(&open, "open", false, "open the /usage dashboard in the browser")
	fs.IntVar(&recent, "recent", 10, "recent attempts to show (0 shows all retained)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	base := strings.TrimRight(strings.TrimSpace(url), "/")
	if base == "" {
		base = setup.ConfiguredGatewayURL("")
	}
	if open {
		if err := openBrowser(base + "/usage"); err != nil {
			fmt.Fprintln(os.Stderr, "could not open browser:", err)
		}
	}

	var (
		summary usagepkg.Summary
		err     error
	)
	if file != "" {
		summary, err = usagepkg.ReadFile(file, time.Now())
	} else {
		summary, err = fetchUsageSummary(base, apiKey)
		if err != nil {
			local := usagepkg.DefaultPath()
			fallback, fallbackErr := usagepkg.ReadFile(local, time.Now())
			if fallbackErr != nil {
				fmt.Fprintf(os.Stderr, "gateway usage failed: %v\n", err)
				return 1
			}
			fmt.Fprintf(os.Stderr, "gateway not reachable (%v); reading %s\n", err, local)
			summary = fallback
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "usage failed:", err)
		return 1
	}
	if asJSON {
		encoded, err := json.MarshalIndent(summary, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "usage failed:", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}
	printUsage(summary, recent)
	return 0
}

func fetchUsageSummary(base, apiKey string) (usagepkg.Summary, error) {
	request, err := http.NewRequest(http.MethodGet, base+"/usage.json", nil)
	if err != nil {
		return usagepkg.Summary{}, err
	}
	request.Header.Set("Accept", "application/json")
	if key := strings.TrimSpace(apiKey); key != "" {
		request.Header.Set("x-goog-api-key", key)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return usagepkg.Summary{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return usagepkg.Summary{}, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	var summary usagepkg.Summary
	if err := json.NewDecoder(response.Body).Decode(&summary); err != nil {
		return usagepkg.Summary{}, err
	}
	return summary, nil
}

func printUsage(summary usagepkg.Summary, recent int) {
	if summary.Path != "" {
		fmt.Printf("Usage file: %s\n", summary.Path)
	}
	fmt.Printf("Requests: %d (errors %d)  prompt %d  completion %d  thought %d  total %d  time %s\n",
		summary.Totals.Requests, summary.Totals.Errors,
		summary.Totals.PromptTokens, summary.Totals.CompletionTokens,
		summary.Totals.ThoughtTokens, summary.Totals.TotalTokens,
		formatDuration(summary.Totals.DurationMS))
	fmt.Printf("Today:    %d requests, %d tokens, %d errors\n",
		summary.Today.Requests, summary.Today.TotalTokens, summary.Today.Errors)

	if len(summary.ByModel) > 0 {
		fmt.Println("\nBy model:")
		table := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "MODEL\tEFFORT\tREQUESTS\tERRORS\tPROMPT\tCOMPLETION\tTHOUGHT\tTOTAL")
		for _, row := range summary.ByModel {
			fmt.Fprintf(table, "%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\n",
				row.Model, orAuto(row.Effort), row.Requests, row.Errors,
				row.PromptTokens, row.CompletionTokens, row.ThoughtTokens, row.TotalTokens)
		}
		table.Flush()
	}

	if len(summary.ByDay) > 0 {
		fmt.Println("\nBy day:")
		table := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "DAY\tREQUESTS\tERRORS\tPROMPT\tCOMPLETION\tTHOUGHT\tTOTAL")
		for _, row := range summary.ByDay {
			fmt.Fprintf(table, "%s\t%d\t%d\t%d\t%d\t%d\t%d\n",
				row.Day, row.Requests, row.Errors,
				row.PromptTokens, row.CompletionTokens, row.ThoughtTokens, row.TotalTokens)
		}
		table.Flush()
	}

	entries := summary.Recent
	if recent > 0 && len(entries) > recent {
		entries = entries[:recent]
	}
	if len(entries) > 0 {
		fmt.Println("\nRecent attempts:")
		table := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "TIME\tMODEL\tEFFORT\tMODE\tSTATUS\tDURATION\tPROMPT\tCOMPLETION\tTHOUGHT\tTOTAL")
		for _, entry := range entries {
			fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\t%d\t%d\t%d\t%d\n",
				entry.Time.Local().Format("2006-01-02 15:04:05"),
				entry.Model, orAuto(entry.Effort), modeLabel(entry.Stream),
				entry.Status, formatDuration(entry.DurationMS),
				entry.PromptTokens, entry.CompletionTokens, entry.ThoughtTokens, entry.TotalTokens)
		}
		table.Flush()
	}
}

func orAuto(value string) string {
	if strings.TrimSpace(value) == "" {
		return "auto"
	}
	return value
}

func modeLabel(stream bool) string {
	if stream {
		return "stream"
	}
	return "sync"
}

func formatDuration(ms int64) string {
	switch {
	case ms < 1000:
		return fmt.Sprintf("%d ms", ms)
	case ms < 60000:
		return fmt.Sprintf("%.1f s", float64(ms)/1000)
	default:
		return fmt.Sprintf("%.1f min", float64(ms)/60000)
	}
}

func openBrowser(target string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start()
	case "darwin":
		return exec.Command("open", target).Start()
	default:
		return exec.Command("xdg-open", target).Start()
	}
}

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
