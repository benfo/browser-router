//go:build !handler

package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func levels(checks []check) []checkLevel {
	var out []checkLevel
	for _, c := range checks {
		out = append(out, c.level)
	}
	return out
}

func TestCheckConfig(t *testing.T) {
	isolateConfig(t)
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	if cfg, checks := checkConfig(); cfg == nil || checks[0].level != checkOK {
		t.Errorf("missing config file: %v", checks)
	}
	writeFile(t, path, "rules: [\n")
	if cfg, checks := checkConfig(); cfg != nil || checks[0].level != checkFail {
		t.Errorf("malformed config: %v", checks)
	}
}

func TestCheckBrowsersAndRules(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "browser.exe")
	writeFile(t, exe, "")
	at := func(path string) BrowserDef { return BrowserDef{Windows: path, Darwin: path, Linux: path} }
	gone := at(filepath.Join(dir, "gone.exe"))
	cfg := &Config{
		Default:  BrowserTarget{Browser: "a-present"},
		Browsers: map[string]BrowserDef{"a-present": at(exe), "b-used": gone, "c-unused": gone},
		Rules: []Rule{
			{Match: "example.com", Browser: "b-used"},
			{Match: "regex:[bad", Browser: "a-present"},
			{Match: "example.org", Browser: "nosuchbrowser"},
			{Match: "example.net", Browser: "a-present", Private: true},
		},
	}
	if got, want := levels(checkBrowsers(cfg)), []checkLevel{checkOK, checkFail, checkWarn}; !reflect.DeepEqual(got, want) {
		t.Errorf("browsers: got %v, want %v", got, want)
	}
	if got, want := levels(checkRules(cfg)), []checkLevel{checkOK, checkFail, checkFail, checkFail, checkOK}; !reflect.DeepEqual(got, want) {
		t.Errorf("rules: got %v, want %v", got, want)
	}
}

func TestCheckRulesThatNeverRun(t *testing.T) {
	cfg := defaultConfig()
	cfg.Rules = []Rule{
		{Match: "*.example.com", Browser: "chrome"},
		{Match: "a.example.com", Browser: "chrome"},
		{Match: "b.example.com", Browser: "nosuchbrowser"}, // the worse problem is shown
	}
	checks := checkRules(cfg)
	if got, want := levels(checks), []checkLevel{checkOK, checkWarn, checkFail, checkOK}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if !strings.Contains(checks[1].message, "never runs, because #1 *.example.com") {
		t.Errorf("got %q", checks[1].message)
	}
}

func TestCheckAppRules(t *testing.T) {
	setInstalledApps(t, "zoommtg")
	cfg := defaultConfig()
	cfg.Rules = []Rule{
		{Match: "*.zoom.us", App: "zoom"},
		{Match: "teams.microsoft.com", App: "teams"},
		{Match: "example.com", App: "nosuchapp"},
	}
	checks := checkRules(cfg)
	if got, want := levels(checks), []checkLevel{checkOK, checkWarn, checkFail, checkOK}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if !strings.Contains(checks[1].message, "Teams") {
		t.Errorf("got %q", checks[1].message)
	}
}

func TestCheckTracking(t *testing.T) {
	tests := []struct {
		tracking Tracking
		want     []checkLevel
	}{
		{Tracking{}, nil},
		{Tracking{Remove: true, Params: []string{"ref", "x_*"}, Except: []string{"*.example.com"}}, []checkLevel{checkOK}},
		{Tracking{Params: []string{"ref"}}, []checkLevel{checkWarn}},
		{Tracking{Remove: true, Params: []string{"*", "a=b"}, Except: []string{"https://example.com"}}, []checkLevel{checkFail, checkFail, checkFail, checkOK}},
	}
	for _, tt := range tests {
		if got := levels(checkTracking(&Config{Tracking: tt.tracking})); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%+v: got %v, want %v", tt.tracking, got, tt.want)
		}
	}
}
