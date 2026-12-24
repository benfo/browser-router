package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func stubRegisteredExe(t *testing.T, path string) {
	t.Helper()
	original := registeredExe
	registeredExe = func(string) string { return path }
	t.Cleanup(func() { registeredExe = original })
}

func TestBrowserExe(t *testing.T) {
	dir := t.TempDir()
	configured := filepath.Join(dir, "configured.exe")
	detected := filepath.Join(dir, "detected.exe")
	for _, path := range []string{configured, detected} {
		writeFile(t, path, "")
	}
	missing := filepath.Join(dir, "missing.exe")
	at := func(path string) BrowserDef { return BrowserDef{Windows: path, Darwin: path, Linux: path} }

	// vivaldi is in the catalog but not installed on CI machines
	if exeExists(known(t, "vivaldi").usualExe()) {
		t.Skip("Vivaldi is installed")
	}
	stubRegisteredExe(t, detected)
	tests := []struct {
		name, browser, path, want string
	}{
		{"configured path wins", "vivaldi", configured, configured},
		{"detected when configured is missing", "vivaldi", missing, detected},
		{"detected when nothing is configured", "vivaldi", "", detected},
		{"custom browser is left alone", "custom", missing, missing},
		{"a folder is not an executable", "vivaldi", dir, detected},
	}
	for _, tt := range tests {
		if got := browserExe(tt.browser, at(tt.path)); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}

	stubRegisteredExe(t, "")
	if got := browserExe("vivaldi", at(missing)); got != missing {
		t.Errorf("not installed: got %q, want the configured path %q", got, missing)
	}
}

func TestStoreFirefoxProfiles(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Microsoft Store installs are Windows only")
	}
	kb := known(t, "firefox")
	if exeExists(kb.usualExe()) {
		t.Skip("Firefox is installed at its usual path")
	}
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	exe := filepath.Join(dir, "WindowsApps", "Mozilla.Firefox_1.0_x64__abc", "firefox.exe")
	writeFile(t, exe, "")
	stubRegisteredExe(t, exe)

	data := filepath.Join(dir, "Packages", "Mozilla.Firefox_abc", "LocalCache", "Roaming", "Mozilla", "Firefox")
	writeFile(t, filepath.Join(data, "profiles.ini"), "[Profile0]\nName=dev\nPath=Profiles/x.dev\n")
	if got := kb.dataDir(); got != data {
		t.Errorf("dataDir = %q, want %q", got, data)
	}
	if got := resolveProfile("firefox", "x.dev"); got != "dev" {
		t.Errorf("resolveProfile = %q, want dev", got)
	}

	if err := os.RemoveAll(filepath.Join(dir, "Packages")); err != nil {
		t.Fatal(err)
	}
	if got := kb.dataDir(); got == data {
		t.Error("dataDir points at a missing Store folder")
	}
}
