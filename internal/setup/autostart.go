package setup

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// AutostartStatus reports whether the current binary is registered to start the
// gateway when the user signs in.
type AutostartStatus struct {
	Supported bool   `json:"supported"`
	Enabled   bool   `json:"enabled"`
	Path      string `json:"path,omitempty"`
	Command   string `json:"command,omitempty"`
}

// GatewayAutostartStatus describes the sign-in entry that keeps the gateway
// running for Antigravity. It never creates or removes anything.
func GatewayAutostartStatus() (AutostartStatus, error) {
	path, supported, err := autostartPath()
	if err != nil {
		return AutostartStatus{}, err
	}
	status := AutostartStatus{Supported: supported, Path: path}
	if command, err := autostartCommand(); err == nil {
		status.Command = command
	}
	if !supported {
		return status, nil
	}
	if _, err := os.Stat(path); err == nil {
		status.Enabled = true
	} else if !os.IsNotExist(err) {
		return status, err
	}
	return status, nil
}

// EnableGatewayAutostart registers this binary to run "serve" at sign-in. It is
// opt-in: install only calls it when the user passes --autostart.
func EnableGatewayAutostart() error {
	path, supported, err := autostartPath()
	if err != nil {
		return err
	}
	if !supported {
		return fmt.Errorf("autostart is not supported on %s", runtime.GOOS)
	}
	exe, err := autostartExecutable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeAutostartEntry(path, exe)
}

// DisableGatewayAutostart removes the sign-in entry. It is safe to call when
// no entry exists.
func DisableGatewayAutostart() error {
	path, supported, err := autostartPath()
	if err != nil {
		return err
	}
	if !supported {
		return fmt.Errorf("autostart is not supported on %s", runtime.GOOS)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// autostartCommand shows the command the sign-in entry runs, for status output.
func autostartCommand() (string, error) {
	exe, err := autostartExecutable()
	if err != nil {
		return "", err
	}
	if strings.ContainsAny(exe, " \t") {
		return `"` + exe + `" serve`, nil
	}
	return exe + " serve", nil
}

func autostartExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Abs(exe)
}
