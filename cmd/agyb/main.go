// Command agyb runs the Antigravity gateway and manages its shared config.
//
//	agyb serve
//	agyb install --port 4981
//	agyb uninstall
//	agyb doctor
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"gemini-web-to-api/internal/commons/configs"
	"gemini-web-to-api/internal/modules"
	"gemini-web-to-api/internal/server"
	"gemini-web-to-api/internal/setup"
	"gemini-web-to-api/pkg/logger"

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
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `agyb - Antigravity gateway for Gemini Web

Commands:
  serve       start the local gateway (default)
  install     write ~/.gemini/config/config.json gateway + models
  uninstall   remove only the gateway and models blocks
  doctor      inspect the config and live gateway

Run "agyb install -h" for install flags.
`)
}

func runServer() {
	fx.New(
		fx.Provide(
			configs.New,
			func(cfg *configs.Config) (*zap.Logger, error) {
				return logger.New(cfg.LogLevel)
			},
		),
		server.Module,
		modules.Module,
		fx.NopLogger,
	).Run()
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

func runUninstall(args []string) int {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	var opts setup.UninstallOptions
	fs.StringVar(&opts.ConfigPath, "config", "", "Antigravity config path")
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

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
