package setup

import (
	"path/filepath"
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
