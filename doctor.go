//go:build !handler

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

type checkLevel int

const (
	checkOK checkLevel = iota
	checkWarn
	checkFail
)

type check struct {
	level   checkLevel
	message string
}

func (c check) String() string {
	return [...]string{"  ok    ", "  warn  ", "  FAIL  "}[c.level] + c.message
}

func doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check the registration, config, browsers and rules for problems",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true

			failed := printChecks("Default browser", checkRegistration())
			cfg, checks := checkConfig()
			failed += printChecks("Config", checks)
			if cfg != nil {
				failed += printChecks("Browsers", checkBrowsers(cfg))
				failed += printChecks("Rules", checkRules(cfg))
				if checks := checkTracking(cfg); len(checks) > 0 {
					failed += printChecks("Tracking parameters", checks)
				}
			}
			if entry := lastLogEntry(); entry != "" {
				path, _ := logPath()
				fmt.Printf("Last logged problem (%s)\n  %s\n\n", path, entry)
			}

			if failed > 0 {
				return fmt.Errorf("%d problem(s) found", failed)
			}
			fmt.Println("No problems that would stop links from opening correctly.")
			return nil
		},
	}
}

func printChecks(title string, checks []check) (failed int) {
	fmt.Println(title)
	for _, c := range checks {
		fmt.Println(c)
		if c.level == checkFail {
			failed++
		}
	}
	fmt.Println()
	return failed
}

func checkConfig() (*Config, []check) {
	path, err := configPath()
	if err != nil {
		return nil, []check{{checkFail, err.Error()}}
	}
	cfg, err := loadConfig()
	if err != nil {
		return nil, []check{{checkFail, fmt.Sprintf("%s: %v", path, err)}}
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return cfg, []check{{checkOK, "no config file yet, using the defaults"}}
	}
	return cfg, []check{{checkOK, path}}
}

// checkBrowsers fails for a missing browser only if something routes to it.
func checkBrowsers(cfg *Config) []check {
	used := map[string]bool{cfg.Default.Browser: true}
	for _, r := range cfg.Rules {
		used[r.Browser] = true
	}

	var checks []check
	for _, name := range cfg.browserNames() {
		exe := browserExe(name, cfg.Browsers[name])
		switch {
		case exeExists(exe):
			checks = append(checks, check{checkOK, name + ": " + exe})
		case used[name]:
			checks = append(checks, check{checkFail, fmt.Sprintf("%s: not found at %q", name, exe)})
		default:
			checks = append(checks, check{checkWarn, name + ": not installed (no rule uses it)"})
		}
	}
	return checks
}

func checkRules(cfg *Config) []check {
	target := func(label string, t BrowserTarget, details string, err error) check {
		if err != nil {
			return check{checkFail, fmt.Sprintf("%s: %v", label, err)}
		}
		text := t.text()
		if details != "" {
			text += " [" + details + "]"
		}
		return check{checkOK, label + " → " + text}
	}

	// These don't stop a link from opening.
	warning := func(label string, r Rule) (check, bool) {
		if unknownProfile(r.Browser, r.Profile) {
			return check{checkWarn, fmt.Sprintf("%s: %s has no profile named %q", label, r.Browser, r.Profile)}, true
		}
		if app, ok := findApp(r.App); ok {
			if err := app.problem(); err != nil {
				return check{checkWarn, fmt.Sprintf("%s: %v, so links open in %s", label, err, r.browserTarget(cfg).text())}, true
			}
		}
		return check{}, false
	}

	var checks []check
	add := func(label string, r Rule, err error) {
		c, warn := warning(label, r)
		if err != nil || !warn {
			c = target(label, r.target(), r.details(), err)
		}
		checks = append(checks, c)
	}
	for i, r := range cfg.Rules {
		label, err := fmt.Sprintf("#%d %s", i+1, r.Match), validateRule(r, cfg)
		if by := blockedBy(cfg.Rules, i); err == nil && by >= 0 {
			checks = append(checks, check{checkWarn, fmt.Sprintf("%s: never runs, because #%d %s comes first", label, by+1, cfg.Rules[by].Match)})
			continue
		}
		add(label, r, err)
	}
	add("everything else", Rule{Browser: cfg.Default.Browser, Profile: cfg.Default.Profile}, validateBrowser(cfg.Default.Browser, cfg))
	return checks
}

// checkTracking returns nothing if the config doesn't mention tracking.
func checkTracking(cfg *Config) []check {
	t := cfg.Tracking
	var checks []check
	for _, param := range t.Params {
		if err := validateParam(param); err != nil {
			checks = append(checks, check{checkFail, fmt.Sprintf("params: %v", err)})
		}
	}
	for _, pattern := range t.Except {
		if err := validatePattern(pattern); err != nil {
			checks = append(checks, check{checkFail, fmt.Sprintf("except: %v", err)})
		}
	}
	switch {
	case t.Remove:
		checks = append(checks, check{checkOK, "removed from links before opening"})
	case len(t.Params)+len(t.Except) > 0:
		checks = append(checks, check{checkWarn, "not removed, as remove is not true"})
	}
	return checks
}

func lastLogEntry() string {
	path, err := logPath()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	return lines[len(lines)-1]
}
