//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// lookupRegisteredExe finds a browser that isn't at its usual path, such as a
// per-user or Microsoft Store install. Store paths contain the version, so they
// are looked up each time and never saved to the config.
func lookupRegisteredExe(exeName string) string {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		k, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\App Paths\`+exeName, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		path, _, err := k.GetStringValue("")
		k.Close()
		path = strings.Trim(path, `"`)
		if err == nil && exeExists(path) {
			return path
		}
	}

	// App Paths can be stale after a Store update; the execution alias never is.
	alias := filepath.Join(os.Getenv("LOCALAPPDATA"), `Microsoft\WindowsApps`, exeName)
	if exeExists(alias) {
		return alias
	}
	return ""
}
