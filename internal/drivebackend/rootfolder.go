// docs/code/drivebackend.md#rootfoldergo

package drivebackend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gunesis-game/eventlog/internal/drive"
)

const (
	rootName     = "eventlog"
	rootTagKey   = "eventlog"
	rootTagValue = "root"
)

var ErrNotShared = errors.New("the eventlog folder is not shared with this account")

type rootCache struct {
	Owner string `json:"owner"`
	Root  string `json:"root"`
}

func findRoot(ctx context.Context, client *drive.Client, options Options) (string, error) {
	owner := strings.ToLower(options.Owner)
	account := strings.ToLower(options.Account)
	if cached := readRootCache(options.CacheFile); cached.Owner == owner && cached.Root != "" {
		f, err := client.Get(ctx, cached.Root)
		switch {
		case err == nil && isRoot(f, owner):
			return f.ID, nil
		case err != nil && !isMissingOrRefused(err):
			return "", fmt.Errorf("drive backend: check the cached eventlog folder: %w", err)
		}
	}
	root, found, err := searchRoot(ctx, client, owner)
	if err != nil {
		return "", err
	}
	if !found {
		if account != owner {
			return "", fmt.Errorf("drive backend: %s cannot see the eventlog folder of %s: %w", account, owner, ErrNotShared)
		}
		if _, err := client.CreateFolder(ctx, rootName, "root", map[string]string{rootTagKey: rootTagValue}); err != nil {
			return "", fmt.Errorf("drive backend: create the eventlog folder: %w", err)
		}
		time.Sleep(createReconciliationDelay)
		if root, found, err = searchRoot(ctx, client, owner); err != nil {
			return "", err
		}
		if !found {
			return "", errors.New("drive backend: the created eventlog folder is not found")
		}
	}
	if err := writeRootCache(options.CacheFile, rootCache{Owner: owner, Root: root}); err != nil {
		return "", fmt.Errorf("drive backend: cache the eventlog folder: %w", err)
	}
	return root, nil
}

func searchRoot(ctx context.Context, client *drive.Client, owner string) (string, bool, error) {
	q := "appProperties has { key=" + quote(rootTagKey) + " and value=" + quote(rootTagValue) + " } and mimeType = " + quote(drive.FolderMimeType) + " and " + quote(owner) + " in owners and trashed = false"
	files, err := client.List(ctx, q, "createdTime")
	if err != nil {
		return "", false, fmt.Errorf("drive backend: search for the eventlog folder: %w", err)
	}
	var candidates []drive.File
	for _, f := range files {
		if isRoot(f, owner) {
			candidates = append(candidates, f)
		}
	}
	winner, ok := oldest(candidates)
	return winner.ID, ok, nil
}

func isRoot(f drive.File, owner string) bool {
	return f.IsFolder() && !f.Trashed && f.AppProperties[rootTagKey] == rootTagValue && len(f.Owners) > 0 && strings.EqualFold(f.Owners[0].EmailAddress, owner)
}

func isMissingOrRefused(err error) bool {
	var driveErr *drive.Error
	return errors.As(err, &driveErr) && (driveErr.Status == 404 || driveErr.Status == 403)
}

func readRootCache(path string) rootCache {
	var cached rootCache
	if path == "" {
		return cached
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return rootCache{}
	}
	if json.Unmarshal(raw, &cached) != nil {
		return rootCache{}
	}
	return cached
}

func writeRootCache(path string, cached rootCache) error {
	if path == "" {
		return nil
	}
	raw, err := json.Marshal(cached)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}
