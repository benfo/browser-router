//go:build !handler

package main

import (
	"path/filepath"
	"reflect"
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
