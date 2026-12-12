package setup

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// usage_panel contains the Antigravity UI plugin that renders the gateway usage
// dashboard in the App's side pane. It is a sidecar-backed UI plugin: the app
// starts main.mjs with the local Node runtime and shows dashboard.html in an
// auxiliary pane iframe. Keep the payload metadata-only.
//
//go:embed all:usage_panel
var usagePanelFS embed.FS

const (
	usagePluginName   = "agyb"
	usageSidecarID    = "agyb/usage"
	usagePanelMarker  = ".agyb-managed"
	usagePanelMessage = "Managed by agyb install; removed by agyb uninstall.\n"
)

// UsagePanelDir returns the plugin directory that agyb owns. It sits next to
// config.json so a per-user Antigravity config keeps its plugin in the same
// tree.
func UsagePanelDir(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "plugins", usagePluginName)
}

// usagePanelManaged reports whether the directory was written by agyb. A
// hand-made plugin that happens to use the same name has no marker and is left
// untouched.
func usagePanelManaged(configPath string) bool {
	_, err := os.Stat(filepath.Join(UsagePanelDir(configPath), usagePanelMarker))
	return err == nil
}

// writeUsagePanel installs or refreshes the side-panel plugin. The files are
// small, so they are rewritten on every install; that also upgrades a panel
// written by an older agyb.
func writeUsagePanel(configPath string) (string, error) {
	dir := UsagePanelDir(configPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, usagePanelMarker), []byte(usagePanelMessage), 0o644); err != nil {
		return "", err
	}
	err := fs.WalkDir(usagePanelFS, "usage_panel", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel := strings.TrimPrefix(path, "usage_panel/")
		if rel == "usage_panel" || rel == "" {
			return nil
		}
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := usagePanelFS.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		return "", err
	}
	return dir, nil
}

// removeUsagePanel removes only a directory that agyb created. It reports
// whether anything was removed.
func removeUsagePanel(configPath string) (bool, error) {
	if !usagePanelManaged(configPath) {
		return false, nil
	}
	if err := os.RemoveAll(UsagePanelDir(configPath)); err != nil {
		return false, err
	}
	return true, nil
}

// removeSidecarState clears the per-project sidecar entry the App adds the
// first time the panel runs. Leaving it behind would point at a deleted
// sidecar.
func removeSidecarState(raw map[string]any, id string) bool {
	sidecars, ok := raw["sidecars"].(map[string]any)
	if !ok {
		return false
	}
	if _, exists := sidecars[id]; !exists {
		return false
	}
	delete(sidecars, id)
	if len(sidecars) == 0 {
		delete(raw, "sidecars")
	}
	return true
}

// usagePanelInstallError keeps install failures readable without leaking the
// embedded filesystem's long paths.
func usagePanelInstallError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("usage panel: %w (quit Antigravity and retry, or pass --no-usage-panel)", err)
	}
	return fmt.Errorf("usage panel: %w", err)
}
