//go:build windows

package setup

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// autostartPath is the current user's Startup shortcut. The entry runs only
// when that user signs in and does not need administrator rights.
func autostartPath() (string, bool, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", false, err
	}
	return filepath.Join(dir, "Microsoft", "Windows", "Start Menu", "Programs", "Startup",
		"Gemini2Antigravity Gateway.lnk"), true, nil
}

func writeAutostartEntry(path, exe string) error {
	powershell, err := exec.LookPath("powershell.exe")
	if err != nil {
		powershell, err = exec.LookPath("pwsh.exe")
	}
	if err != nil {
		return fmt.Errorf("PowerShell not found")
	}

	script, err := os.CreateTemp("", "g2a-autostart-*.ps1")
	if err != nil {
		return err
	}
	defer os.Remove(script.Name())
	if _, err := script.WriteString(autostartShortcutPowerShell); err != nil {
		script.Close()
		return err
	}
	if err := script.Close(); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, powershell, "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass", "-File", script.Name(),
		"-Link", path, "-Target", exe, "-Arguments", "serve",
		"-WorkDir", filepath.Dir(exe))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("create startup shortcut: %v: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// WindowStyle 7 starts the gateway minimized instead of opening a full console.
// The shortcut still points at the current g2a binary, so re-run enable after
// moving or replacing the binary.
const autostartShortcutPowerShell = `param(
  [Parameter(Mandatory=$true)][string]$Link,
  [Parameter(Mandatory=$true)][string]$Target,
  [Parameter(Mandatory=$true)][string]$Arguments,
  [Parameter(Mandatory=$true)][string]$WorkDir
)
$ErrorActionPreference = 'Stop'
$ws = New-Object -ComObject WScript.Shell
$s = $ws.CreateShortcut($Link)
$s.TargetPath = $Target
$s.Arguments = $Arguments
$s.WorkingDirectory = $WorkDir
$s.WindowStyle = 7
$s.Description = 'Gemini2Antigravity gateway'
$s.Save()
`
