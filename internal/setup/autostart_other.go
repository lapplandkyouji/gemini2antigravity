//go:build !windows && !darwin && !linux

package setup

import "errors"

func autostartPath() (string, bool, error) {
	return "", false, nil
}

func writeAutostartEntry(string, string) error {
	return errors.New("autostart is not supported on this platform")
}
