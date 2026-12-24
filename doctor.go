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
	target := func(label, browser, profile string, options launchOptions, err error) check {
		if err != nil {
			return check{checkFail, fmt.Sprintf("%s: %v", label, err)}
		}
		if unknownProfile(browser, profile) {
			return check{checkWarn, fmt.Sprintf("%s: %s has no profile named %q", label, browser, profile)}
		}
		if profile != "" {
			browser += " / " + profile
		}
		if text := options.String(); text != "" {
			browser += " [" + text + "]"
		}
		return check{checkOK, label + " → " + browser}
	}

	var checks []check
	for i, r := range cfg.Rules {
		checks = append(checks, target(fmt.Sprintf("#%d %s", i+1, r.Match), r.Browser, r.Profile, r.options(), validateRule(r, cfg)))
	}
	return append(checks, target("everything else", cfg.Default.Browser, cfg.Default.Profile, launchOptions{}, validateBrowser(cfg.Default.Browser, cfg)))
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
