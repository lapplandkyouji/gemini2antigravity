//go:build windows

package setup

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutostartShortcutRoundTrip(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "gateway.lnk")
	exe := filepath.Join(dir, "g2a.exe")
	if err := writeAutostartEntry(link, exe); err != nil {
		t.Fatalf("write autostart entry: %v", err)
	}
	if _, err := os.Stat(link); err != nil {
		t.Fatalf("shortcut missing: %v", err)
	}

	powershell, err := exec.LookPath("powershell.exe")
	if err != nil {
		powershell, err = exec.LookPath("pwsh.exe")
	}
	if err != nil {
		t.Skip("PowerShell not available")
	}
	script := fmt.Sprintf(
		"$ws = New-Object -ComObject WScript.Shell; $s = $ws.CreateShortcut('%s'); "+
			"\"$($s.TargetPath)|$($s.Arguments)|$($s.WorkingDirectory)|$($s.WindowStyle)\"",
		escapePowerShell(link))
	out, err := exec.Command(powershell, "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass", "-Command", script).Output()
	if err != nil {
		t.Fatalf("read shortcut: %v", err)
	}
	got := strings.TrimSpace(string(out))
	want := exe + "|serve|" + dir + "|7"
	if !strings.EqualFold(got, want) {
		t.Fatalf("shortcut = %q, want %q", got, want)
	}
}
