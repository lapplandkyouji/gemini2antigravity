package setup

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestShortcutPowerShellRoundTrip(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("shortcut editing is Windows-only")
	}
	powershell, err := exec.LookPath("powershell.exe")
	if err != nil {
		t.Skip("Windows PowerShell is not available")
	}

	dir := t.TempDir()
	link := filepath.Join(dir, "Antigravity.lnk")
	target := filepath.Join(dir, "Antigravity.exe")
	create := fmt.Sprintf(
		"$ws = New-Object -ComObject WScript.Shell; $s = $ws.CreateShortcut('%s'); $s.TargetPath = '%s'; $s.Arguments = '--keep-me'; $s.Save()",
		escapePowerShell(link), escapePowerShell(target),
	)
	if out, err := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", create).CombinedOutput(); err != nil {
		t.Fatalf("create shortcut: %v: %s", err, strings.TrimSpace(string(out)))
	}

	statePath := filepath.Join(dir, "ui-menu.json")
	state := map[string]any{"applied": []map[string]string{{
		"path":          link,
		"target":        target,
		"original_args": "--keep-me",
		"applied_args":  "--keep-me",
	}}}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}

	count, err := runShortcutPowerShell("install", statePath)
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if count != 1 {
		t.Fatalf("install count = %d, want 1", count)
	}
	if got, want := readShortcutArguments(t, powershell, link), "--keep-me "+usageDebugFlag; got != want {
		t.Fatalf("installed arguments = %q, want %q", got, want)
	}

	count, err = runShortcutPowerShell("restore", statePath)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if count != 1 {
		t.Fatalf("restore count = %d, want 1", count)
	}
	if got := readShortcutArguments(t, powershell, link); got != "--keep-me" {
		t.Fatalf("restored arguments = %q, want %q", got, "--keep-me")
	}
	if _, err := os.Stat(statePath); !os.IsNotExist(err) {
		t.Fatalf("state file still exists after restore: %v", err)
	}
}

func readShortcutArguments(t *testing.T, powershell, link string) string {
	t.Helper()
	script := fmt.Sprintf("$ws = New-Object -ComObject WScript.Shell; ($ws.CreateShortcut('%s')).Arguments", escapePowerShell(link))
	out, err := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script).Output()
	if err != nil {
		t.Fatalf("read shortcut: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func escapePowerShell(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}
