package main

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strings"
)

// urlPlaceholder in a rule's arguments is replaced by the link, which is then
// not added at the end.
const urlPlaceholder = "{url}"

// launchOptions are the parts of a rule that change how the browser is started.
type launchOptions struct {
	Private bool
	Args    []string
}

func (o launchOptions) String() string {
	parts := slices.Clone(o.Args)
	if o.Private {
		parts = append([]string{"private"}, parts...)
	}
	return strings.Join(parts, " ")
}

func (o launchOptions) placesURL() bool {
	return slices.ContainsFunc(o.Args, func(arg string) bool { return strings.Contains(arg, urlPlaceholder) })
}

// check reports options the browser can't honour. A private link must never end
// up in a normal window, so these stop the browser from being started.
func (o launchOptions) check(browser string) error {
	kb, known := findKnownBrowser(browser)
	if o.Private && !known {
		return fmt.Errorf("don't know how to open a private window in %q, only in chrome, edge, brave, vivaldi and firefox", browser)
	}
	if kb.ProfileType == "firefox" {
		if o.Private && o.placesURL() {
			return errors.New("firefox can't combine private with {url} in args")
		}
		if slices.ContainsFunc(o.Args, func(arg string) bool { return strings.HasPrefix(arg, "--app=") }) {
			return errors.New("firefox has no app windows, so --app= can't be used")
		}
	}
	return nil
}

func launch(target BrowserTarget, options launchOptions, rawURL string, cfg *Config) error {
	if target.App != "" {
		return launchApp(target.App, rawURL)
	}

	def, ok := cfg.Browsers[target.Browser]
	if !ok {
		return fmt.Errorf("unknown browser %q — add it with: browser-router browsers detect --add all", target.Browser)
	}

	if err := options.check(target.Browser); err != nil {
		return err
	}

	exe := browserExe(target.Browser, def)
	if exe == "" {
		return fmt.Errorf("no executable configured for browser %q on %s", target.Browser, runtime.GOOS)
	}

	target.Profile = resolveProfile(target.Browser, target.Profile)
	args := buildArgs(target, options, rawURL, def)
	cmd := exec.Command(exe, args...)
	return cmd.Start()
}

func buildArgs(target BrowserTarget, options launchOptions, rawURL string, def BrowserDef) []string {
	args := append([]string{}, def.Args...)

	if target.Profile != "" {
		switch target.Browser {
		case "chrome", "edge", "brave", "vivaldi":
			args = append(args, "--profile-directory="+target.Profile)
		case "firefox":
			args = append(args, "-P", target.Profile)
		}
	}

	for _, arg := range options.Args {
		args = append(args, strings.ReplaceAll(arg, urlPlaceholder, rawURL))
	}
	// Last, as Firefox's flag takes the link as its value.
	if options.Private {
		if kb, ok := findKnownBrowser(target.Browser); ok {
			args = append(args, kb.PrivateFlag)
		}
	}
	if !options.placesURL() {
		args = append(args, rawURL)
	}
	return args
}
