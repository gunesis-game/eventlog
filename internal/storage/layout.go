// docs/code/storage.md#layoutgo

package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/gunesis-game/eventlog/internal/filesystem"
	"github.com/gunesis-game/eventlog/internal/identity"
)

const (
	deviceFileName        = "device.json"
	lockFileName          = "lock"
	logFileName           = "log.json"
	devicesDirName        = "devices"
	identityFormatVersion = 1

	localDeviceStateDir = "device"
	localLogDir         = "eventlog"
)

type logIdentity struct {
	FormatVersion int    `json:"format_version"`
	LogID         string `json:"log_id"`
}

type deviceIdentity struct {
	FormatVersion int    `json:"format_version"`
	DeviceID      string `json:"device_id"`
}

func deviceLogDir(device identity.UUID) string {
	return path.Join(devicesDirName, device.String())
}

func readIdentity(files *filesystem.Client, name string, id func(raw []byte) (int, string, error)) (identity.UUID, error) {
	raw, err := files.Read(name, 0, -1)
	if err != nil {
		return identity.UUID{}, err
	}
	version, text, err := id(raw)
	if err != nil {
		return identity.UUID{}, fmt.Errorf("%w: %s: %v", errCorruptStorage, name, err)
	}
	if version != identityFormatVersion {
		return identity.UUID{}, fmt.Errorf("%w: %s: unsupported format version %d", errCorruptStorage, name, version)
	}
	value, err := identity.ParseUUID(text)
	if err != nil || value.IsZero() {
		return identity.UUID{}, fmt.Errorf("%w: %s: invalid identity %q", errCorruptStorage, name, text)
	}
	return value, nil
}

func readLogID(files *filesystem.Client) (identity.UUID, error) {
	return readIdentity(files, logFileName, func(raw []byte) (int, string, error) {
		var content logIdentity
		err := json.Unmarshal(raw, &content)
		return content.FormatVersion, content.LogID, err
	})
}

func readDeviceID(files *filesystem.Client) (identity.UUID, error) {
	return readIdentity(files, deviceFileName, func(raw []byte) (int, string, error) {
		var content deviceIdentity
		err := json.Unmarshal(raw, &content)
		return content.FormatVersion, content.DeviceID, err
	})
}

func ensureIdentity(files *filesystem.Client, name string, read func(*filesystem.Client) (identity.UUID, error), content func(identity.UUID) any) (identity.UUID, error) {
	value, err := read(files)
	if !errors.Is(err, fs.ErrNotExist) {
		return value, err
	}
	value = identity.NewRandom()
	raw, err := json.Marshal(content(value))
	if err != nil {
		return identity.UUID{}, err
	}
	if err := files.Replace(name, raw); errors.Is(err, fs.ErrExist) {
		return read(files)
	} else if err != nil {
		return identity.UUID{}, fmt.Errorf("write %s: %w", name, err)
	}
	return value, nil
}

func ensureLogID(files *filesystem.Client) (identity.UUID, error) {
	return ensureIdentity(files, logFileName, readLogID, func(id identity.UUID) any {
		return logIdentity{FormatVersion: identityFormatVersion, LogID: id.String()}
	})
}

func ensureDeviceID(files *filesystem.Client) (identity.UUID, error) {
	return ensureIdentity(files, deviceFileName, readDeviceID, func(id identity.UUID) any {
		return deviceIdentity{FormatVersion: identityFormatVersion, DeviceID: id.String()}
	})
}
