// docs/code/eventlog.md#webgo

package eventlog

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

type Web struct {
	SettingsFile         string
	DeviceStateDirectory string
}

func (w Web) resolve() (string, error) {
	if _, err := w.settingsFilePath(); err != nil {
		return "", err
	}
	return resolveWebPath(w.DeviceStateDirectory, "device state directory")
}

func (w Web) settingsFilePath() (string, error) {
	return resolveWebPath(w.SettingsFile, "settings file")
}

func resolveWebPath(value, label string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("eventlog: web %s is empty", label)
	}
	if strings.ContainsRune(value, 0) {
		return "", fmt.Errorf("eventlog: web %s contains a NUL byte", label)
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("eventlog: resolve web %s: %w", label, err)
	}
	return filepath.Clean(absolute), nil
}
