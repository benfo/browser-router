//go:build !handler

package main

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

func main() {
	root := &cobra.Command{
		Use:     "browser-router",
		Short:   "Route URLs to different browsers based on configurable rules",
		Version: appVersion(),
	}

	root.AddCommand(
		openCmd(),
		registerCmd(),
		unregisterCmd(),
		rulesCmd(),
		browsersCmd(),
		configCmd(),
		uiCmd(),
		monitorCmd(),
		doctorCmd(),
		updateCmd(),
	)

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

// openCmd is called by the OS when a URL is opened.
// The registry entry sets the command to: browser-router.exe open "%1"
func openCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "open <url>",
		Short: "Open a URL using routing rules (called by the OS as default browser)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return openURL(args[0])
		},
	}
}

func registerCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "register",
		Short: "Register as the system default browser",
		RunE: func(cmd *cobra.Command, args []string) error {
			return register()
		},
	}
}

func unregisterCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "unregister",
		Short: "Remove browser-router as the system default browser",
		RunE: func(cmd *cobra.Command, args []string) error {
			return unregister()
		},
	}
}

// ── rules ─────────────────────────────────────────────────────────────────────

func rulesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rules",
		Short: "Manage routing rules",
	}
	cmd.AddCommand(rulesListCmd(), rulesAddCmd(), rulesRemoveCmd(), rulesTestCmd())
	return cmd
}

func rulesListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all routing rules",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			if len(cfg.Rules) == 0 {
				fmt.Println("No rules configured. All URLs go to the default browser.")
				return nil
			}
			row := func(number, match, browser, profile, options string) {
				line := fmt.Sprintf("%-4s  %-35s  %-12s  %-16s  %s", number, match, browser, profile, options)
				fmt.Println(strings.TrimRight(line, " "))
			}
			row("#", "MATCH", "BROWSER", "PROFILE", "OPTIONS")
			row("---", "-----", "-------", "-------", "-------")
			for i, r := range cfg.Rules {
				browser, profile := r.Browser, r.Profile
				if r.App != "" {
					browser, profile = r.target().text(), ""
				}
				notes := r.details()
				if by := blockedBy(cfg.Rules, i); by >= 0 {
					notes = strings.TrimSpace(fmt.Sprintf("never runs: see #%d  %s", by+1, notes))
				}
				row(strconv.Itoa(i+1), r.Match, browser, profile, notes)
			}
			fmt.Printf("\nDefault: %s", cfg.Default.Browser)
			if cfg.Default.Profile != "" {
				fmt.Printf(" (profile: %s)", cfg.Default.Profile)
			}
			fmt.Println()
			return nil
		},
	}
}

func rulesAddCmd() *cobra.Command {
	var match, app, browser, profile, description string
	var private bool
	var extraArgs []string
	var position int

	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a routing rule",
		Example: `  browser-router rules add --match "*.google.com" --browser chrome
  browser-router rules add --match "outlook.com" --browser chrome --profile "Work"
  browser-router rules add --match "localhost:3000" --browser edge
  browser-router rules add --match "regex:github\.com/myorg" --browser firefox
  browser-router rules add --match "bank.com" --browser edge --private
  browser-router rules add --match "calendar.google.com" --browser chrome --arg "--app={url}"
  browser-router rules add --match "*.zoom.us" --app zoom --browser edge`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if match == "" || browser == "" && app == "" {
				return fmt.Errorf("--match and either --browser or --app are required")
			}

			cfg, err := loadConfig()
			if err != nil {
				return err
			}

			rule := Rule{
				Description: description,
				Match:       match,
				App:         app,
				Browser:     browser,
				Profile:     profile,
				Private:     private,
				Args:        extraArgs,
			}
			if err := validateRule(rule, cfg); err != nil {
				return err
			}

			for _, r := range cfg.Rules {
				if r.Match == match && r.App == app && r.Browser == browser && r.Profile == profile &&
					r.Private == private && slices.Equal(r.Args, extraArgs) {
					fmt.Println("Rule already exists.")
					return nil
				}
			}

			idx := len(cfg.Rules)
			if position > 0 && position <= len(cfg.Rules) {
				idx = position - 1
			}
			cfg.Rules = slices.Insert(cfg.Rules, idx, rule)

			if err := saveConfig(cfg); err != nil {
				return err
			}

			fmt.Printf("Added: %s → %s", match, rule.target().text())
			if details := rule.details(); details != "" {
				fmt.Printf(" [%s]", details)
			}
			fmt.Println()
			warnBlockedRules(cfg.Rules, idx)
			if app, ok := findApp(rule.App); ok {
				if err := app.problem(); err != nil {
					fmt.Printf("Warning: %v, so links open in a browser\n", err)
				}
			}
			warnUnknownProfile(browser, profile)
			return nil
		},
	}

	cmd.Flags().StringVar(&match, "match", "", "URL pattern to match (required)")
	cmd.Flags().StringVar(&browser, "browser", "", "Browser name to use (required without --app)")
	cmd.Flags().StringVar(&app, "app", "", "Desktop app for meeting links: zoom or teams (other links open in the browser)")
	cmd.Flags().StringVar(&profile, "profile", "", "Browser profile name")
	cmd.Flags().BoolVar(&private, "private", false, "Open in a private window")
	cmd.Flags().StringArrayVar(&extraArgs, "arg", nil, "Extra browser argument, can be repeated ({url} is replaced by the link)")
	cmd.Flags().StringVar(&description, "desc", "", "Human-readable description")
	cmd.Flags().IntVar(&position, "position", 0, "Insert at position (1-based, default: append)")
	return cmd
}

// warnBlockedRules reports if the rule just added never runs, or stops others
// from running.
func warnBlockedRules(rules []Rule, added int) {
	if by := blockedBy(rules, added); by >= 0 {
		fmt.Printf("Warning: this rule never runs, because rule #%d %s comes first.\n", by+1, rules[by].Match)
		if samePattern(rules[by].Match, rules[added].Match) {
			fmt.Printf("To use the new rule instead, run: browser-router rules remove %d\n", by+1)
		} else {
			fmt.Printf("To fix that, run: browser-router rules remove %d\nThen add it again with: --position %d\n", added+1, by+1)
		}
	}
	for i := added + 1; i < len(rules); i++ {
		if blockedBy(rules, i) == added {
			fmt.Printf("Warning: rule #%d %s never runs now, because the new rule comes first.\n", i+1, rules[i].Match)
		}
	}
}

func rulesRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <index>",
		Short: "Remove a rule by its index number (see: rules list)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			idx, err := strconv.Atoi(args[0])
			if err != nil || idx < 1 {
				return fmt.Errorf("index must be a positive integer")
			}

			cfg, err := loadConfig()
			if err != nil {
				return err
			}

			if idx > len(cfg.Rules) {
				return fmt.Errorf("index %d out of range (have %d rules)", idx, len(cfg.Rules))
			}

			removed := cfg.Rules[idx-1]
			cfg.Rules = append(cfg.Rules[:idx-1], cfg.Rules[idx:]...)

			if err := saveConfig(cfg); err != nil {
				return err
			}

			fmt.Printf("Removed rule #%d: %s → %s\n", idx, removed.Match, removed.target().text())
			return nil
		},
	}
}

func rulesTestCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "test <url>",
		Short:   "Show which browser or app a URL would open in without actually opening it",
		Args:    cobra.ExactArgs(1),
		Example: `  browser-router rules test https://mail.google.com`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			testURL(args[0], cfg)
			return nil
		},
	}
}

// ── ui ───────────────────────────────────────────────────────────────────

func uiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ui",
		Short: "Manage rules and browsers interactively",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUI(tabRules)
		},
	}
}

func monitorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "monitor",
		Short: "Live view of URLs being opened (the Activity tab of ui)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUI(tabActivity)
		},
	}
}

// ── browsers ──────────────────────────────────────────────────────────────────

func browsersCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "browsers",
		Short: "Manage browser definitions",
	}
	cmd.AddCommand(browsersListCmd(), browsersSetDefaultCmd(), browsersProfilesCmd(), browsersDetectCmd())
	return cmd
}

func browsersListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List configured browsers",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			for _, name := range cfg.browserNames() {
				marker := ""
				if name == cfg.Default.Browser {
					marker = "  [default]"
				}
				fmt.Printf("%s%s\n", name, marker)
				exe := browserExe(name, cfg.Browsers[name])
				if !exeExists(exe) {
					exe += "  (not found)"
				}
				fmt.Printf("  %s\n", exe)
			}
			return nil
		},
	}
}

func browsersSetDefaultCmd() *cobra.Command {
	var profile string

	cmd := &cobra.Command{
		Use:   "set-default <browser>",
		Short: "Set the fallback browser used when no rule matches",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			if err := validateBrowser(args[0], cfg); err != nil {
				return err
			}
			cfg.Default = BrowserTarget{Browser: args[0], Profile: profile}
			if err := saveConfig(cfg); err != nil {
				return err
			}
			fmt.Printf("Default set to %q\n", args[0])
			warnUnknownProfile(args[0], profile)
			return nil
		},
	}

	cmd.Flags().StringVar(&profile, "profile", "", "Default profile")
	return cmd
}

func browsersProfilesCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "profiles <browser>",
		Short:   "List detected profiles for a browser",
		Example: `  browser-router browsers profiles chrome`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kb, ok := findKnownBrowser(args[0])
			if !ok {
				return fmt.Errorf("unknown browser %q — supported: chrome, edge, brave, vivaldi, firefox", args[0])
			}

			profiles, err := kb.profiles()
			if err != nil {
				return fmt.Errorf("could not read profiles: %w", err)
			}

			fmt.Printf("%s profiles:\n", kb.Label)
			for _, p := range profiles {
				fmt.Printf("  %-20s → %s\n", p.DirName, p.DisplayName)
			}
			return nil
		},
	}
}

func browsersDetectCmd() *cobra.Command {
	var addNames []string

	cmd := &cobra.Command{
		Use:   "detect",
		Short: "Scan for installed browsers and their profiles",
		Example: `  browser-router browsers detect
  browser-router browsers detect --add chrome
  browser-router browsers detect --add chrome,edge
  browser-router browsers detect --add all`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}

			addSet := map[string]bool{}
			addAll := false
			for _, n := range addNames {
				if n == "all" {
					addAll = true
				} else {
					addSet[strings.ToLower(n)] = true
				}
			}

			anyFound := false
			changed := false

			for _, kb := range knownBrowsers {
				if !kb.isInstalled() {
					continue
				}
				anyFound = true

				_, inConfig := cfg.Browsers[kb.ConfigKey]
				status := ""
				if !inConfig {
					status = "  [not in config]"
				}
				fmt.Printf("%s%s\n", kb.Label, status)
				fmt.Printf("  exe: %s\n", kb.exe())

				profiles, err := kb.profiles()
				if err != nil {
					fmt.Printf("  profiles: (could not read — %v)\n", err)
				} else {
					fmt.Printf("  profiles:\n")
					for _, p := range profiles {
						fmt.Printf("    %-20s → %s\n", p.DirName, p.DisplayName)
						fmt.Printf("      add rule: browser-router rules add --match \"<pattern>\" --browser %s --profile \"%s\"\n",
							kb.ConfigKey, kb.profileArg(p))
					}
				}

				shouldAdd := !inConfig && (addAll || addSet[kb.ConfigKey])
				if shouldAdd {
					cfg.Browsers[kb.ConfigKey] = kb.def()
					fmt.Printf("  → added to config\n")
					changed = true
				}
				fmt.Println()
			}

			if !anyFound {
				fmt.Println("No known browsers detected.")
				return nil
			}

			if changed {
				if err := saveConfig(cfg); err != nil {
					return err
				}
				fmt.Println("Config saved.")
			} else if len(addNames) == 0 {
				fmt.Println("Tip: use --add <name> to add a browser, or --add all for all missing ones.")
			}
			return nil
		},
	}

	cmd.Flags().StringSliceVar(&addNames, "add", nil, "Browser(s) to add to config: a name, comma-separated names, or 'all'")
	return cmd
}

// ── config ────────────────────────────────────────────────────────────────────

func configCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Config file management",
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:   "show",
			Short: "Print the current config as YAML",
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, err := loadConfig()
				if err != nil {
					return err
				}
				data, _ := yaml.Marshal(cfg)
				fmt.Print(string(data))
				return nil
			},
		},
		&cobra.Command{
			Use:   "path",
			Short: "Print the config file location",
			RunE: func(cmd *cobra.Command, args []string) error {
				path, err := configPath()
				if err != nil {
					return err
				}
				fmt.Println(path)
				return nil
			},
		},
		&cobra.Command{
			Use:   "edit",
			Short: "Open the config file in your default editor",
			RunE: func(cmd *cobra.Command, args []string) error {
				path, err := configPath()
				if err != nil {
					return err
				}
				// Ensure the file exists before opening
				if _, err := os.Stat(path); os.IsNotExist(err) {
					cfg := defaultConfig()
					if err := saveConfig(cfg); err != nil {
						return err
					}
				}
				return openInEditor(path)
			},
		},
	)

	return cmd
}
