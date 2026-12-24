//go:build !handler

package main

import (
	"reflect"
	"testing"
)

func wantTracking(t *testing.T, want Tracking) {
	t.Helper()
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Tracking, want) {
		t.Errorf("saved %+v, want %+v", cfg.Tracking, want)
	}
}

func TestUISettings(t *testing.T) {
	m := newTestUI(t, ruleA)
	press(m, "4")
	wantScreen(t, m, "Remove tracking parameters  ○ off", "→ opens unchanged")
	press(m, "enter")
	wantScreen(t, m, "Remove tracking parameters  ● on", "→ opens https://example.com/page?id=42")
	wantTracking(t, Tracking{Remove: true})

	press(m, "down", "enter", "ref", "enter") // add a parameter
	press(m, "down", "down", "enter")         // add a site, by pasting
	paste(m, "*.bank.com")
	press(m, "enter")
	wantScreen(t, m, "Also remove                 ref", "Leave alone                 *.bank.com", "fbclid=abc&ref=1")
	wantTracking(t, Tracking{Remove: true, Params: []string{"ref"}, Except: []string{"*.bank.com"}})

	press(m, "up", "up", "enter", "_*", "enter") // edit the parameter
	wantTracking(t, Tracking{Remove: true, Params: []string{"ref_*"}, Except: []string{"*.bank.com"}})
	press(m, "d", "n")
	press(m, "enter", "x", "esc")
	wantTracking(t, Tracking{Remove: true, Params: []string{"ref_*"}, Except: []string{"*.bank.com"}})
	press(m, "d")
	wantScreen(t, m, "Delete ref_*?")
	press(m, "y")
	press(m, "g", "enter")
	wantTracking(t, Tracking{Except: []string{"*.bank.com"}})
	wantRules(t, ruleA)
}

func TestUISettingsRejectsBadEntries(t *testing.T) {
	m := newTestUI(t)
	press(m, "4", "down", "enter", "enter")
	wantScreen(t, m, "a parameter name is required")
	press(m, "a=b", "enter")
	wantScreen(t, m, "invalid parameter", "a=b")
	press(m, "esc", "enter", "ref", "enter", "down", "enter", "ref", "enter")
	wantScreen(t, m, "already in the list")
	press(m, "esc", "down", "enter")
	paste(m, "https://example.com")
	press(m, "enter")
	wantScreen(t, m, "leave off the scheme")
	press(m, "esc", "d") // nothing to delete on the line that adds
	if m.deleting {
		t.Error("asked to delete the line that adds an entry")
	}
	wantTracking(t, Tracking{Params: []string{"ref"}})
}

func TestUISettingsKeepsChangesMadeElsewhere(t *testing.T) {
	m := newTestUI(t)
	press(m, "4", "down", "enter", "ref", "enter", "enter", "2")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Tracking.Params = nil
	if err := saveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	press(m, "enter")
	wantScreen(t, m, "changed elsewhere")
	if m.setting != nil {
		t.Error("still editing an entry that is gone")
	}
	wantTracking(t, Tracking{})
}
