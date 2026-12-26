package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func known(t *testing.T, name string) knownBrowser {
	t.Helper()
	kb, ok := findKnownBrowser(name)
	if !ok {
		t.Fatalf("%s missing from catalog", name)
	}
	return kb
}

func checkProfileArgs(t *testing.T, kb knownBrowser, profiles []BrowserProfile, want map[string]string) {
	t.Helper()
	for name, arg := range want {
		p, ok := kb.findProfile(name, profiles)
		if !ok || kb.profileArg(p) != arg {
			t.Errorf("%s profile %q → %q (found %v), want %q", kb.ConfigKey, name, kb.profileArg(p), ok, arg)
		}
	}
	if p, ok := kb.findProfile("missing", profiles); ok {
		t.Errorf("found unexpected profile %v", p)
	}
}

func TestChromiumProfiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Local State"),
		`{"profile":{"info_cache":{"Profile 2":{"name":"Profile 1"},"Profile 1":{"name":"Work"},"Default":{"name":"Personal"}}}}`)
	profiles, err := chromiumProfiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []BrowserProfile{{"Default", "Personal"}, {"Profile 1", "Work"}, {"Profile 2", "Profile 1"}}
	if !reflect.DeepEqual(profiles, want) {
		t.Fatalf("got %v, want %v", profiles, want)
	}
	checkProfileArgs(t, known(t, "chrome"), profiles, map[string]string{
		"Work":      "Profile 1",
		"work":      "Profile 1",
		"Default":   "Default",
		"Profile 1": "Profile 1", // the folder wins over another profile's display name
	})
}

func TestFirefoxProfiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "profiles.ini"),
		"[Install123]\nDefault=Profiles/abc.default\n\n[Profile1]\nName=dev\nIsRelative=1\nPath=Profiles/xyz.dev\n\n[Profile0]\nName=default\nPath=Profiles/abc.default\n\n[General]\nVersion=2\n")
	profiles, err := firefoxProfiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []BrowserProfile{{"xyz.dev", "dev"}, {"abc.default", "default"}}
	if !reflect.DeepEqual(profiles, want) {
		t.Fatalf("got %v, want %v", profiles, want)
	}
	checkProfileArgs(t, known(t, "firefox"), profiles, map[string]string{
		"dev":     "dev",
		"xyz.dev": "dev",
		"DEV":     "dev",
	})
}

func TestBuildArgs(t *testing.T) {
	const u = "https://example.com"
	tests := []struct {
		target BrowserTarget
		want   []string
	}{
		{BrowserTarget{Browser: "chrome", Profile: "Profile 1"}, []string{"--x", "--profile-directory=Profile 1", u}},
		{BrowserTarget{Browser: "firefox", Profile: "dev"}, []string{"--x", "-P", "dev", u}},
		{BrowserTarget{Browser: "chrome", Profile: ""}, []string{"--x", u}},
	}
	for _, tt := range tests {
		if got := buildArgs(tt.target, launchOptions{}, u, BrowserDef{Args: []string{"--x"}}); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("buildArgs(%v) = %q, want %q", tt.target, got, tt.want)
		}
	}
}
