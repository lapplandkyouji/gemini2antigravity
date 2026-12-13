//go:build linux

package setup

import (
	"os"
	"path/filepath"
	"strings"
)

// autostartPath is the XDG autostart entry for the current user. Desktop
// environments that implement the spec launch it at sign-in.
func autostartPath() (string, bool, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", false, err
	}
	return filepath.Join(dir, "autostart", "g2a.desktop"), true, nil
}

func writeAutostartEntry(path, exe string) error {
	content := strings.Join([]string{
		"[Desktop Entry]",
		"Type=Application",
		"Name=Gemini2Antigravity Gateway",
		"Comment=Local Gemini Web gateway for Antigravity",
		"Exec=" + desktopExecArg(exe) + " serve",
		"Terminal=false",
		"X-GNOME-Autostart-enabled=true",
		"",
	}, "\n")
	return os.WriteFile(path, []byte(content), 0o644)
}

// desktopExecArg quotes one Exec argument as described by the Desktop Entry
// specification: backslashes and double quotes are escaped inside quotes.
func desktopExecArg(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return `"` + value + `"`
}
