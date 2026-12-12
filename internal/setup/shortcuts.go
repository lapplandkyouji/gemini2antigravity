package setup

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// usageDebugFlag makes Antigravity expose Chromium's loopback-only DevTools
// endpoint. Port 0 asks Chromium to choose a free port and write it to
// DevToolsActivePort; agyb serve reads that file and injects the usage menu.
const usageDebugFlag = "--remote-debugging-port=0"

// usageMenuStatePath keeps the original shortcut arguments so uninstall can
// restore them. It sits next to the usage log, not in the Antigravity config.
func usageMenuStatePath(configPath string) string {
	base := filepath.Dir(configPath)
	if strings.EqualFold(filepath.Base(base), "config") {
		base = filepath.Dir(base)
	}
	return filepath.Join(base, "agyb", "ui-menu.json")
}

// installUsageMenuShortcuts adds the DevTools flag to the user's Antigravity
// shortcuts. It returns how many shortcuts were updated. Failures are reported
// to the caller as warnings: the gateway itself does not depend on this.
func installUsageMenuShortcuts(configPath string) (int, error) {
	if runtime.GOOS != "windows" {
		return 0, nil
	}
	statePath := usageMenuStatePath(configPath)
	if err := os.MkdirAll(filepath.Dir(statePath), 0o700); err != nil {
		return 0, err
	}
	return runShortcutPowerShell("install", statePath)
}

// restoreUsageMenuShortcuts puts the original arguments back. It only touches
// shortcuts whose current arguments still match what agyb wrote, so a user edit
// made after install is preserved.
func restoreUsageMenuShortcuts(configPath string) (int, error) {
	if runtime.GOOS != "windows" {
		return 0, nil
	}
	return runShortcutPowerShell("restore", usageMenuStatePath(configPath))
}

func runShortcutPowerShell(mode, statePath string) (int, error) {
	powershell, err := exec.LookPath("powershell.exe")
	if err != nil {
		powershell, err = exec.LookPath("pwsh.exe")
	}
	if err != nil {
		return 0, fmt.Errorf("PowerShell not found")
	}

	script, err := os.CreateTemp("", "agyb-shortcuts-*.ps1")
	if err != nil {
		return 0, err
	}
	defer os.Remove(script.Name())
	if _, err := script.WriteString(shortcutPowerShell); err != nil {
		script.Close()
		return 0, err
	}
	if err := script.Close(); err != nil {
		return 0, err
	}

	out, err := os.CreateTemp("", "agyb-shortcuts-*.out")
	if err != nil {
		return 0, err
	}
	outPath := out.Name()
	out.Close()
	defer os.Remove(outPath)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, powershell, "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass", "-File", script.Name(),
		"-Mode", mode, "-StatePath", statePath, "-OutPath", outPath, "-Flag", usageDebugFlag)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("%v: %s", err, strings.TrimSpace(string(output)))
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		return 0, err
	}
	count, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return 0, fmt.Errorf("unexpected shortcut result %q", strings.TrimSpace(string(data)))
	}
	return count, nil
}

// The script is intentionally limited to the current user's shortcut roots and
// only edits .lnk files that launch Antigravity.exe. It never touches the app
// directory or the registry.
const shortcutPowerShell = `param(
  [Parameter(Mandatory=$true)][ValidateSet('install','restore')][string]$Mode,
  [Parameter(Mandatory=$true)][string]$StatePath,
  [Parameter(Mandatory=$true)][string]$OutPath,
  [Parameter(Mandatory=$true)][string]$Flag
)
$ErrorActionPreference = 'Stop'
$ws = New-Object -ComObject WScript.Shell

function Is-Antigravity([string]$target) {
  if ([string]::IsNullOrWhiteSpace($target)) { return $false }
  return [IO.Path]::GetFileName($target) -ieq 'Antigravity.exe'
}
function Add-DebugFlag([string]$value) {
  if ($value -match '(^|\s)--remote-debugging-port(=|\s|$)') { return $value }
  return (($value + ' ' + $Flag).Trim())
}
function Remove-DebugFlag([string]$value) {
  $pattern = '(?:^|\s)' + [regex]::Escape($Flag) + '(?=\s|$)'
  return ($value -replace $pattern, '').Trim()
}

if ($Mode -eq 'install') {
  $state = $null
  if (Test-Path -LiteralPath $StatePath) {
    try { $state = Get-Content -LiteralPath $StatePath -Raw | ConvertFrom-Json } catch { $state = $null }
  }
  $entries = @()
  $known = @()
  if ($state -and $state.applied) {
    $known = @($state.applied | Where-Object { $_ -and -not [string]::IsNullOrWhiteSpace([string]$_.path) })
  }
  if ($known.Count -gt 0) {
    foreach ($entry in $known) {
      if (-not (Test-Path -LiteralPath $entry.path)) { continue }
      try { $s = $ws.CreateShortcut($entry.path) } catch { continue }
      if (-not (Is-Antigravity $s.TargetPath)) { continue }
      $applied = Add-DebugFlag ([string]$s.Arguments)
      $s.Arguments = $applied
      $s.Save()
      $entries += [pscustomobject]@{
        path = [string]$entry.path
        target = [string]$s.TargetPath
        original_args = [string]$entry.original_args
        applied_args = $applied
      }
    }
  } else {
    $roots = @(
      (Join-Path ([Environment]::GetFolderPath('StartMenu')) 'Programs'),
      (Join-Path ([Environment]::GetFolderPath('CommonStartMenu')) 'Programs'),
      [Environment]::GetFolderPath('Desktop'),
      [Environment]::GetFolderPath('CommonDesktopDirectory'),
      (Join-Path $env:APPDATA 'Microsoft\Internet Explorer\Quick Launch\User Pinned\TaskBar')
    ) | Where-Object { $_ -and (Test-Path -LiteralPath $_) } | Select-Object -Unique
    $shortcuts = @()
    foreach ($root in $roots) {
      $shortcuts += Get-ChildItem -LiteralPath $root -Recurse -Filter '*.lnk' -ErrorAction SilentlyContinue
    }
    foreach ($lnk in $shortcuts) {
      try { $s = $ws.CreateShortcut($lnk.FullName) } catch { continue }
      if (-not (Is-Antigravity $s.TargetPath)) { continue }
      $original = [string]$s.Arguments
      $applied = Add-DebugFlag $original
      if ($applied -ne $original) {
        $s.Arguments = $applied
        $s.Save()
      }
      $entries += [pscustomobject]@{
        path = [string]$lnk.FullName
        target = [string]$s.TargetPath
        original_args = $original
        applied_args = $applied
      }
    }
  }
  [pscustomobject]@{ applied = @($entries) } |
    ConvertTo-Json -Depth 6 |
    Set-Content -LiteralPath $StatePath -Encoding UTF8
  Set-Content -LiteralPath $OutPath -Value ([string]$entries.Count) -Encoding ASCII
  exit 0
}

if ($Mode -eq 'restore') {
  $count = 0
  if (Test-Path -LiteralPath $StatePath) {
    try { $state = Get-Content -LiteralPath $StatePath -Raw | ConvertFrom-Json } catch { $state = $null }
    if ($state -and $state.applied) {
      $known = @($state.applied | Where-Object { $_ -and -not [string]::IsNullOrWhiteSpace([string]$_.path) })
      foreach ($entry in $known) {
        if (-not (Test-Path -LiteralPath $entry.path)) { continue }
        try { $s = $ws.CreateShortcut($entry.path) } catch { continue }
        if (-not (Is-Antigravity $s.TargetPath)) { continue }
        $current = [string]$s.Arguments
        if ($current -eq [string]$entry.applied_args) {
          $s.Arguments = [string]$entry.original_args
          $s.Save()
          $count++
        } elseif ($current -match '(^|\s)--remote-debugging-port(=|\s|$)') {
          $s.Arguments = Remove-DebugFlag $current
          $s.Save()
          $count++
        }
      }
    }
    Remove-Item -LiteralPath $StatePath -Force -ErrorAction SilentlyContinue
  }
  Set-Content -LiteralPath $OutPath -Value ([string]$count) -Encoding ASCII
  exit 0
}
`
