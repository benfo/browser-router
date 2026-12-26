//go:build !handler

package main

import (
	"strings"
	"testing"
)

func TestRulesAddWarnsAboutRulesThatNeverRun(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string // none means no warning
	}{
		{"unrelated", []string{"--match", "example.org"}, nil},
		{"blocked", []string{"--match", "mail.google.com"}, []string{"never runs, because rule #2 *.google.com", "rules remove 4\n", "--position 2\n"}},
		{"above the broader rule", []string{"--match", "mail.google.com", "--position", "2"}, nil},
		{"same pattern", []string{"--match", "a.com"}, []string{"never runs, because rule #1 a.com", "rules remove 1\n"}},
		{"blocks another", []string{"--match", "*.github.com", "--position", "1"}, []string{"rule #4 github.com never runs now"}},
		{"position past the end", []string{"--match", "mail.google.com", "--position", "99"}, []string{"rules remove 4\n"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateConfig(t)
			cfg := defaultConfig()
			for _, match := range []string{"a.com", "*.google.com", "github.com"} {
				cfg.Rules = append(cfg.Rules, Rule{Match: match, Browser: "chrome"})
			}
			if err := saveConfig(cfg); err != nil {
				t.Fatal(err)
			}
			run := func(args ...string) string {
				return captureStdout(t, func() {
					cmd := rulesCmd()
					cmd.SetArgs(args)
					if err := cmd.Execute(); err != nil {
						t.Error(err)
					}
				})
			}
			out := run(append([]string{"add", "--browser", "edge"}, tt.args...)...)
			for _, want := range tt.want {
				if !strings.Contains(out, want) {
					t.Errorf("%q is missing from:\n%s", want, out)
				}
			}
			warned := len(tt.want) > 0
			if strings.Contains(out, "Warning") != warned {
				t.Errorf("unexpected output:\n%s", out)
			}
			if list := run("list"); strings.Contains(list, "never runs: see #") != warned {
				t.Errorf("unexpected list:\n%s", list)
			}
			if len(savedRules(t)) != 4 {
				t.Error("the rule was not added")
			}
		})
	}
}
