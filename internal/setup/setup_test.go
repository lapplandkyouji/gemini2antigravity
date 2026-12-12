package setup

import (
	"path/filepath"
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

func TestChooseDefaultModelUsesWebSuffix(t *testing.T) {
	models := []Model{{ModelID: "gemini-3-flash-web"}, {ModelID: "gemini-3-pro-web"}}
	for _, tc := range []struct{ requested, want string }{
		{"", "gemini-3-flash-web"},
		{"gemini-3-flash", "gemini-3-flash-web"},
		{"gemini-3-flash-web", "gemini-3-flash-web"},
		{"GEMINI-3-PRO", "gemini-3-pro-web"},
		{"gemini-3-pro-web", "gemini-3-pro-web"},
	} {
		if got := chooseDefaultModel(models, tc.requested); got != tc.want {
			t.Fatalf("chooseDefaultModel(%q)=%q, want %q", tc.requested, got, tc.want)
		}
	}
}

func TestToConfigModelAdvertisesWebDisplayName(t *testing.T) {
	got := toConfigModel(modelInfo{ID: "gemini-3-flash-web", DisplayName: "Gemini 3 Flash"}, InstallOptions{
		MaxTokens:       128000,
		MaxOutputTokens: 65535,
		ThinkingLevel:   "medium",
	})
	if got.ModelID != "gemini-3-flash-web" || got.DisplayName != "Gemini 3 Flash (Web)" {
		t.Fatalf("model=%#v", got)
	}
	if !got.SupportsThinking || !got.SupportsImages || got.ThinkingLevel != "medium" {
		t.Fatalf("model capabilities=%#v", got)
	}
	already := toConfigModel(modelInfo{ID: "gemini-x-web", DisplayName: "Gemini X (web)"}, InstallOptions{})
	if already.DisplayName != "Gemini X (web)" {
		t.Fatalf("display name was duplicated: %q", already.DisplayName)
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
