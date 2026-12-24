//go:build !handler

package main

import (
	"path/filepath"
	"runtime/debug"
	"testing"
)

func TestVersionOf(t *testing.T) {
	for version, want := range map[string]string{"v0.2.0": "v0.2.0", "(devel)": unknownVersion, "": unknownVersion} {
		if got := versionOf(&debug.BuildInfo{Main: debug.Module{Version: version}}, true); got != want {
			t.Errorf("%q → %q, want %q", version, got, want)
		}
	}
	if got := versionOf(nil, false); got != unknownVersion {
		t.Errorf("no build info → %q", got)
	}
}

func TestFileVersionOfOtherFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-go.exe")
	if got := fileVersion(path); got != unknownVersion {
		t.Errorf("missing file → %q", got)
	}
	writeFile(t, path, "not a Go program")
	if got := fileVersion(path); got != unknownVersion {
		t.Errorf("other file → %q", got)
	}
}

func TestCheckHandlerVersion(t *testing.T) {
	tests := []struct {
		own, handler string
		want         checkLevel
	}{
		{"v0.2.0", "v0.2.0", checkOK},
		{"v0.2.0", "v0.1.1", checkWarn},
		{"v0.2.0", unknownVersion, checkWarn},
		{unknownVersion, unknownVersion, checkWarn},
	}
	for _, tt := range tests {
		if got := checkHandlerVersion(tt.own, tt.handler); got.level != tt.want {
			t.Errorf("own %s, handler %s: %v", tt.own, tt.handler, got)
		}
	}
}
