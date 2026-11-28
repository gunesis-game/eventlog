// docs/code/filesystem.md#pathgo

package filesystem

import (
	"fmt"
	"path"
	"strings"
)

func cleanPath(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	if strings.ContainsAny(p, "\\\x00") || strings.HasPrefix(p, "/") || strings.Contains(p, ":") {
		return "", fmt.Errorf("invalid storage path %q", p)
	}
	cleaned := path.Clean(p)
	if cleaned != p || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("invalid storage path %q", p)
	}
	return cleaned, nil
}

func IsFilePath(p string) bool {
	if p == "" {
		return false
	}
	_, err := cleanPath(p)
	return err == nil
}
