package uimenu

import (
	"strings"
	"testing"
)

func TestEnabled(t *testing.T) {
	for _, value := range []string{"", "1", "true", "on"} {
		t.Setenv("AGY_UI_MENU", value)
		if !Enabled() {
			t.Fatalf("Enabled() = false for %q", value)
		}
	}
	for _, value := range []string{"0", "false", "off", "no"} {
		t.Setenv("AGY_UI_MENU", value)
		if Enabled() {
			t.Fatalf("Enabled() = true for %q", value)
		}
	}
}

func TestGatewayURLs(t *testing.T) {
	if got := LoopbackURL("5555"); got != "http://127.0.0.1:5555" {
		t.Fatalf("LoopbackURL() = %q", got)
	}
	if got := LoopbackURL(""); got != "http://127.0.0.1:4981" {
		t.Fatalf("LoopbackURL() = %q", got)
	}
	t.Setenv("PORT", "5555")
	if got := DefaultGatewayURL(); got != "http://127.0.0.1:5555" {
		t.Fatalf("DefaultGatewayURL() = %q", got)
	}
}

func TestParsePortFile(t *testing.T) {
	if got := parsePortFile("9222\n/devtools/browser/abc\n"); got != "9222" {
		t.Fatalf("parsePortFile() = %q", got)
	}
	for _, value := range []string{"", "\n/devtools/browser/abc", "abc\n", "12 34\n"} {
		if got := parsePortFile(value); got != "" {
			t.Fatalf("parsePortFile(%q) = %q, want empty", value, got)
		}
	}
}

func TestIsHubPage(t *testing.T) {
	if !isHubPage(cdpTarget{Type: "page", URL: "https://127.0.0.1:55398/c/abc", WebSocketDebuggerURL: "ws://x"}) {
		t.Fatal("loopback hub page not recognized")
	}
	if !isHubPage(cdpTarget{Type: "page", URL: "https://localhost:55398/", WebSocketDebuggerURL: "ws://x"}) {
		t.Fatal("localhost hub page not recognized")
	}
	for _, target := range []cdpTarget{
		{Type: "page", URL: "https://example.com/", WebSocketDebuggerURL: "ws://x"},
		{Type: "webview", URL: "https://127.0.0.1:55398/", WebSocketDebuggerURL: "ws://x"},
		{Type: "page", URL: "https://127.0.0.1:55398/"},
	} {
		if isHubPage(target) {
			t.Fatalf("unexpected hub target: %#v", target)
		}
	}
}

func TestInjectScriptUsesGatewayPlaceholder(t *testing.T) {
	if !strings.Contains(injectJS, "__AGYB_GATEWAY_URL__") {
		t.Fatal("inject.js is missing the gateway placeholder")
	}
	script := strings.ReplaceAll(injectJS, "__AGYB_GATEWAY_URL__", "http://127.0.0.1:5555")
	if strings.Contains(script, "__AGYB_GATEWAY_URL__") || !strings.Contains(script, "http://127.0.0.1:5555") {
		t.Fatal("gateway placeholder was not replaced")
	}
}
