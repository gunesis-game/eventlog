// docs/code/eventlog.md#web_testgo

package eventlog

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// RT-02
func TestWebStorageDescriptor(t *testing.T) {
	root := t.TempDir()
	settingsPath := filepath.Join(root, "config", "settings.json")
	statePath := filepath.Join(root, "state", "device")
	settings, err := buildConfigSettings([]Option{WithStorage(Web{SettingsFile: settingsPath, DeviceStateDirectory: statePath})})
	if err != nil {
		t.Fatal(err)
	}
	wantSettings, err := filepath.Abs(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	wantState, err := filepath.Abs(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !settings.webStorage || settings.webSettingsFile != filepath.Clean(wantSettings) || settings.storageDirectory != filepath.Clean(wantState) {
		t.Fatalf("web configuration = %+v", settings)
	}
	if _, err := os.Stat(wantSettings); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Config unexpectedly created or accepted an existing settings file: %v", err)
	}
	if _, err := os.Stat(wantState); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Config created the device state directory: %v", err)
	}
	if _, err := sharedLogRuntime(context.Background(), settings); err == nil || !strings.Contains(err.Error(), "web storage backend is not initialized") {
		t.Fatalf("web runtime initialization = %v", err)
	}
	if _, err := os.Stat(wantState); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("web initialization fell back to local storage: %v", err)
	}
	invalid := []Web{
		{DeviceStateDirectory: statePath},
		{SettingsFile: settingsPath},
		{SettingsFile: " ", DeviceStateDirectory: statePath},
		{SettingsFile: settingsPath, DeviceStateDirectory: ""},
		{SettingsFile: "bad\x00path", DeviceStateDirectory: statePath},
		{SettingsFile: settingsPath, DeviceStateDirectory: "bad\x00path"},
	}
	for i, web := range invalid {
		if _, err := buildConfigSettings([]Option{WithStorage(web)}); err == nil {
			t.Errorf("invalid Web descriptor %d was accepted", i)
		}
	}
	if _, err := buildConfigSettings([]Option{WithStorage(Web{SettingsFile: settingsPath, DeviceStateDirectory: statePath}), WithStorage(Local{Directory: statePath})}); err == nil {
		t.Fatal("duplicate storage options were accepted")
	}
}
