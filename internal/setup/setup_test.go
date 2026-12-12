package setup

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestEnableVerboseSteps(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  map[string]any
		want map[string]any
	}{
		{
			name: "creates settings when absent",
			raw:  map[string]any{},
			want: map[string]any{"verboseConversationSteps": true},
		},
		{
			name: "preserves unrelated settings",
			raw: map[string]any{"userSettings": map[string]any{
				"permissionPreset":         "AGENT_PERMISSION_PRESET_TURBO",
				"verboseConversationSteps": false,
			}},
			want: map[string]any{
				"permissionPreset":         "AGENT_PERMISSION_PRESET_TURBO",
				"verboseConversationSteps": true,
			},
		},
		{
			name: "replaces a non-object value",
			raw:  map[string]any{"userSettings": "broken"},
			want: map[string]any{"verboseConversationSteps": true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enableVerboseSteps(tc.raw)
			settings, ok := tc.raw["userSettings"].(map[string]any)
			if !ok {
				t.Fatalf("userSettings is %T, want map", tc.raw["userSettings"])
			}
			if len(settings) != len(tc.want) {
				t.Fatalf("settings=%#v, want %#v", settings, tc.want)
			}
			for key, want := range tc.want {
				if got := settings[key]; got != want {
					t.Fatalf("settings[%q]=%#v, want %#v", key, got, want)
				}
			}
		})
	}
}

func TestChooseDefaultModelUsesEffortVariant(t *testing.T) {
	var models []Model
	for _, base := range []string{"gemini-3-flash", "gemini-3-pro"} {
		for _, level := range []string{"low", "medium", "high"} {
			models = append(models, Model{
				ModelID:       base + "-effort-" + level + "-web",
				ThinkingLevel: level,
			})
		}
	}
	for _, tc := range []struct {
		requested, effort, want string
	}{
		{"", "high", "gemini-3-flash-effort-high-web"},
		{"gemini-3-flash", "high", "gemini-3-flash-effort-high-web"},
		{"gemini-3-flash-web", "low", "gemini-3-flash-effort-low-web"},
		{"GEMINI-3-PRO", "medium", "gemini-3-pro-effort-medium-web"},
		{"gemini-3-pro-effort-low-web", "high", "gemini-3-pro-effort-low-web"},
		{"unknown", "high", "gemini-3-flash-effort-high-web"},
	} {
		if got := chooseDefaultModel(models, tc.requested, tc.effort); got != tc.want {
			t.Fatalf("chooseDefaultModel(%q, %q)=%q, want %q", tc.requested, tc.effort, got, tc.want)
		}
	}
	if got := chooseDefaultModel(nil, "", "high"); got != "" {
		t.Fatalf("empty catalog default = %q, want empty", got)
	}
}

func TestDefaultModelForInstallKeepsTheUsersPick(t *testing.T) {
	models := []Model{
		{ModelID: "gemini-auto-effort-high-web", ThinkingLevel: "high"},
		{ModelID: "gemini-deeper-analysis-effort-high-web", ThinkingLevel: "high"},
	}
	raw := map[string]any{"models": map[string]any{
		"defaultModelId": "gemini-deeper-analysis-effort-high-web",
	}}
	if got := defaultModelForInstall(raw, models, "", "high"); got != "gemini-deeper-analysis-effort-high-web" {
		t.Fatalf("defaultModelForInstall() = %q, want the existing default", got)
	}
	if got := defaultModelForInstall(raw, models, "gemini-auto", "high"); got != "gemini-auto-effort-high-web" {
		t.Fatalf("defaultModelForInstall() = %q, want the explicit request", got)
	}
	if got := defaultModelForInstall(map[string]any{}, models, "", "high"); got != "gemini-auto-effort-high-web" {
		t.Fatalf("defaultModelForInstall() = %q, want the first effort match", got)
	}
}

func TestToConfigModelsAdvertisesEffortVariants(t *testing.T) {
	got := toConfigModels(modelInfo{ID: "gemini-3-flash-web", DisplayName: "Gemini 3 Flash"}, InstallOptions{
		MaxTokens:       128000,
		MaxOutputTokens: 65535,
		ThinkingLevel:   "medium",
	})
	if len(got) != 3 {
		t.Fatalf("variants = %#v, want low/medium/high", got)
	}
	for i, level := range []string{"low", "medium", "high"} {
		wantID := "gemini-3-flash-effort-" + level + "-web"
		if got[i].ModelID != wantID {
			t.Fatalf("variant %d ID = %q, want %q", i, got[i].ModelID, wantID)
		}
		if got[i].DisplayName != "Gemini 3 Flash (Web) · "+strings.ToUpper(level[:1])+level[1:] {
			t.Fatalf("variant %d display = %q", i, got[i].DisplayName)
		}
		if !got[i].SupportsThinking || !got[i].SupportsImages || got[i].ThinkingLevel != level {
			t.Fatalf("variant %d capabilities = %#v", i, got[i])
		}
	}
	base := toConfigModel(modelInfo{ID: "gemini-x-web", DisplayName: "Gemini X (web)"}, InstallOptions{})
	if base.DisplayName != "Gemini X (web)" {
		t.Fatalf("display name was duplicated: %q", base.DisplayName)
	}
}

func TestToConfigModelsUsesReportedThinkingLevels(t *testing.T) {
	got := toConfigModels(modelInfo{
		ID: "gemini-auto-web", DisplayName: "Auto",
		ThinkingLevels: []string{"low", "high"},
	}, InstallOptions{})
	if len(got) != 2 {
		t.Fatalf("variants = %#v, want only the reported levels", got)
	}
	for i, level := range []string{"low", "high"} {
		if got[i].ModelID != "gemini-auto-effort-"+level+"-web" || got[i].ThinkingLevel != level {
			t.Fatalf("variant %d = %#v, want %s", i, got[i], level)
		}
	}

	plain := toConfigModels(modelInfo{ID: "gemini-auto-web", DisplayName: "Auto", ThinkingLevels: []string{}}, InstallOptions{})
	if len(plain) != 1 {
		t.Fatalf("no-level variants = %#v, want one plain entry", plain)
	}
	if plain[0].ModelID != "gemini-auto-web" || plain[0].ThinkingLevel != "" || plain[0].SupportsThinking {
		t.Fatalf("plain entry = %#v, want no effort suffix or thinking support", plain[0])
	}
}

func TestChooseDefaultModelPrefersPlainAutoWhenNoLevels(t *testing.T) {
	models := []Model{
		{ModelID: "gemini-3-flash-effort-high-web", ThinkingLevel: "high"},
		{ModelID: "gemini-auto-web"},
	}
	if got := chooseDefaultModel(models, "", "high"); got != "gemini-auto-web" {
		t.Fatalf("chooseDefaultModel() = %q, want the plain Auto entry", got)
	}
}

func TestChooseDefaultModelClampsAutoEffort(t *testing.T) {
	models := []Model{
		{ModelID: "gemini-auto-effort-low-web", ThinkingLevel: "low"},
		{ModelID: "gemini-auto-effort-medium-web", ThinkingLevel: "medium"},
		{ModelID: "gemini-3-flash-effort-high-web", ThinkingLevel: "high"},
	}
	if got := chooseDefaultModel(models, "", "high"); got != "gemini-auto-effort-medium-web" {
		t.Fatalf("chooseDefaultModel() = %q, want the strongest Auto level below high", got)
	}
}

func TestFetchModelsParsesThinkingLevels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[
			{"name":"models/gemini-auto-web","displayName":"Auto","thinkingLevels":[]},
			{"name":"models/gemini-flash-web","displayName":"Flash","thinkingLevels":["low","high"]},
			{"name":"models/gemini-unknown-web","displayName":"Unknown"}
		]}`))
	}))
	defer server.Close()

	models, err := FetchModels(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 3 {
		t.Fatalf("models = %#v", models)
	}
	if models[0].ThinkingLevels == nil || len(models[0].ThinkingLevels) != 0 {
		t.Fatalf("no-level model = %#v, want a reported empty list", models[0].ThinkingLevels)
	}
	if !reflect.DeepEqual(models[1].ThinkingLevels, []string{"low", "high"}) {
		t.Fatalf("reported levels = %#v", models[1].ThinkingLevels)
	}
	if models[2].ThinkingLevels != nil {
		t.Fatalf("absent levels = %#v, want nil", models[2].ThinkingLevels)
	}
}

func TestDedupeModelsKeepsTheFirstVariant(t *testing.T) {
	models := []Model{
		{ModelID: "gemini-x-effort-high-web", DisplayName: "First"},
		{ModelID: "GEMINI-X-EFFORT-HIGH-WEB", DisplayName: "Duplicate"},
		{ModelID: "gemini-x-effort-low-web", DisplayName: "Low"},
	}
	got := dedupeModels(models)
	if len(got) != 2 || got[0].DisplayName != "First" || got[1].DisplayName != "Low" {
		t.Fatalf("dedupeModels = %#v", got)
	}
}

func TestVerboseStateRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings map[string]any
	}{
		{name: "false is restored", settings: map[string]any{"verboseConversationSteps": false}},
		{name: "true is preserved", settings: map[string]any{"verboseConversationSteps": true}},
		{name: "absent key is removed", settings: map[string]any{"permissionPreset": "AGENT_PERMISSION_PRESET_TURBO"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.json")
			raw := map[string]any{"userSettings": tc.settings}
			state, err := captureVerboseState(raw, configPath)
			if err != nil {
				t.Fatal(err)
			}
			enableVerboseSteps(raw)
			if err := writeVerboseState(configPath, state); err != nil {
				t.Fatal(err)
			}

			stored, err := readVerboseState(configPath)
			if err != nil {
				t.Fatal(err)
			}
			restoreVerboseSteps(raw, stored)

			settings := raw["userSettings"].(map[string]any)
			for key, want := range tc.settings {
				if got := settings[key]; got != want {
					t.Fatalf("settings[%q]=%#v, want %#v", key, got, want)
				}
			}
			if len(tc.settings) == 1 && tc.settings["verboseConversationSteps"] == nil {
				if _, ok := settings["verboseConversationSteps"]; ok {
					t.Fatal("verboseConversationSteps was not removed")
				}
			}
		})
	}
}

func TestCaptureVerboseStateKeepsTheFirstInstallValue(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := writeVerboseState(configPath, &verboseState{Existed: true, Value: false}); err != nil {
		t.Fatal(err)
	}
	raw := map[string]any{"userSettings": map[string]any{"verboseConversationSteps": true}}
	state, err := captureVerboseState(raw, configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !state.Existed || state.Value {
		t.Fatalf("state=%#v, want the first install's false value", state)
	}
}

func TestRestoreVerboseStepsLeavesAUserChange(t *testing.T) {
	raw := map[string]any{"userSettings": map[string]any{"verboseConversationSteps": false}}
	restoreVerboseSteps(raw, &verboseState{Existed: true, Value: true})
	if got := raw["userSettings"].(map[string]any)["verboseConversationSteps"]; got != false {
		t.Fatalf("verboseConversationSteps=%#v, want the user's false", got)
	}
}

func TestWriteUsagePanelWritesManagedFiles(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config", "config.json")
	dir, err := writeUsagePanel(configPath)
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(filepath.Dir(configPath), "plugins", "agyb")
	if dir != wantDir {
		t.Fatalf("panel dir=%q, want %q", dir, wantDir)
	}
	for _, name := range []string{
		"plugin.json",
		usagePanelMarker,
		filepath.Join("sidecars", "usage", "sidecar.json"),
		filepath.Join("sidecars", "usage", "main.mjs"),
		filepath.Join("sidecars", "usage", "dashboard.html"),
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
	if !usagePanelManaged(configPath) {
		t.Fatal("panel should be marked as agyb-managed")
	}
	sidecar, err := os.ReadFile(filepath.Join(dir, "sidecars", "usage", "sidecar.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sidecar), "SIDECAR_UI_ENTRYPOINT_AUX_PANE") {
		t.Fatalf("sidecar.json does not declare an aux pane view: %s", sidecar)
	}
	dashboard, err := os.ReadFile(filepath.Join(dir, "sidecars", "usage", "dashboard.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dashboard), "Gemini Web usage") {
		t.Fatal("dashboard.html does not contain the panel title")
	}

	removed, err := removeUsagePanel(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !removed {
		t.Fatal("removeUsagePanel reported false for a managed panel")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("panel dir still exists after removal: %v", err)
	}
}

func TestWriteUsagePanelRefreshesAnExistingCopy(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	if _, err := writeUsagePanel(configPath); err != nil {
		t.Fatal(err)
	}
	if _, err := writeUsagePanel(configPath); err != nil {
		t.Fatalf("second install failed: %v", err)
	}
}

func TestRemoveUsagePanelLeavesUnmanagedDirectory(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	dir := UsagePanelDir(configPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	removed, err := removeUsagePanel(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if removed {
		t.Fatal("removeUsagePanel removed a directory without the agyb marker")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("unmanaged directory was removed: %v", err)
	}
}

func TestReadObjectAcceptsUTF8BOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	body := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"gateway":{"enabled":true}}`)...)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := readObject(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["gateway"].(map[string]any); !ok {
		t.Fatalf("gateway block missing: %#v", raw)
	}
}

func TestRemoveSidecarState(t *testing.T) {
	raw := map[string]any{"sidecars": map[string]any{
		usageSidecarID:        map[string]any{"schemaVersion": 1},
		"swarm/swarm_board":   map[string]any{"schemaVersion": 1},
		"another/other-panel": map[string]any{"schemaVersion": 1},
	}}
	if !removeSidecarState(raw, usageSidecarID) {
		t.Fatal("removeSidecarState reported false for an existing id")
	}
	sidecars := raw["sidecars"].(map[string]any)
	if len(sidecars) != 2 || sidecars[usageSidecarID] != nil {
		t.Fatalf("sidecars=%#v, want the agyb entry removed and the rest kept", sidecars)
	}
	if removeSidecarState(raw, usageSidecarID) {
		t.Fatal("removeSidecarState reported true for a missing id")
	}
	removeSidecarState(raw, "swarm/swarm_board")
	removeSidecarState(raw, "another/other-panel")
	if _, exists := raw["sidecars"]; exists {
		t.Fatal("empty sidecars block should be deleted")
	}
}
