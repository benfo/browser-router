//go:build !handler

package main

import (
	"bytes"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestProgressBar(t *testing.T) {
	tests := []struct {
		total, done int64
		want        string
	}{
		{4e6, 0, strings.Repeat("░", 24) + "    0%  0.0 of 4.0 MB"},
		{4e6, 1e6, strings.Repeat("█", 6) + strings.Repeat("░", 18) + "   25%  1.0 of 4.0 MB"},
		{4e6, 4e6, strings.Repeat("█", 24) + "  100%  4.0 of 4.0 MB"},
		{4e6, 5e6, strings.Repeat("█", 24) + "  100%  5.0 of 4.0 MB"}, // more than announced
		{-1, 1e6, "1.0 MB"},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		bar := &progressBar{out: &out, label: "Downloading v0.3.0"}
		bar.start(tt.total)
		bar.Write(make([]byte, tt.done))
		bar.finish()
		lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\r")
		if got, want := lines[len(lines)-1], "Downloading v0.3.0  "+tt.want; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		for _, line := range lines {
			if lipgloss.Width(line) >= progressMinWidth {
				t.Errorf("line would wrap: %q", line)
			}
		}
	}
}

func TestUpdateShowsProgress(t *testing.T) {
	for _, show := range []bool{true, false} {
		f := newUpdateFixture(t, "v0.2.0")
		f.showBar = show
		if err := f.run(false, false); err != nil {
			t.Fatal(err)
		}
		f.expect(t, "new")
		if got := strings.Contains(f.out.String(), "100%"); got != show || strings.Contains(f.out.String(), "\r") != show {
			t.Errorf("bar on %v: %q", show, f.out)
		}
		if !strings.HasSuffix(f.out.String(), "\nInstalled v0.3.0\n") {
			t.Errorf("got %q", f.out)
		}
	}
}
