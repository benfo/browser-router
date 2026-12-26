package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const maxLogSize = 1 << 20

type launchFunc func(target BrowserTarget, options launchOptions, rawURL string, cfg *Config) error

// openURL routes a URL and launches the browser. A broken config or a browser
// that won't start must not swallow the link, so it falls back to the default
// browser and then to any installed one, logging what went wrong.
func openURL(rawURL string) error {
	cfg, err := loadConfig()
	if err != nil {
		logError(fmt.Errorf("load config: %w", err))
		cfg = nil
	}

	target, rule, err := openWithFallback(rawURL, cfg, launch, installedBrowsers)
	if err != nil {
		return err
	}
	address := ""
	if cfg != nil {
		if _, a := matchLink(rawURL, cfg); a != rawURL {
			address = a
		}
	}
	broadcastToMonitor(monitorEvent{
		Time:    time.Now(),
		URL:     rawURL,
		Address: address,
		App:     target.App,
		Browser: target.Browser,
		Profile: target.Profile,
		Rule:    rule,
	})
	return nil
}

// openWithFallback returns the target that was actually launched, and the rule
// that chose it (empty for a fallback). cfg is nil when it could not be loaded.
// A fallback keeps the link private if the rule asked for that, but drops the
// rule's arguments, as they were meant for another browser. If an app won't start,
// the rule's own browser is next.
func openWithFallback(rawURL string, cfg *Config, start launchFunc, installed func() []knownBrowser) (BrowserTarget, string, error) {
	var fallback launchOptions
	link := rawURL
	if cfg != nil {
		link = cfg.linkToOpen(rawURL)
		target, rule := route(rawURL, cfg)
		var options launchOptions
		if i := matchIndex(rawURL, cfg); i >= 0 {
			options = cfg.Rules[i].options()
			fallback.Private = options.Private
			if target.App != "" {
				err := start(target, options, rawURL, cfg)
				if err == nil {
					return target, rule, nil
				}
				logError(fmt.Errorf("launch %s: %w", target.text(), err))
				target = cfg.Rules[i].browserTarget(cfg)
			}
		}
		err := start(target, options, link, cfg)
		if err == nil {
			return target, rule, nil
		}
		logError(fmt.Errorf("launch %q: %w", target.Browser, err))

		if target != cfg.Default || len(options.Args) > 0 {
			err := start(cfg.Default, fallback, link, cfg)
			if err == nil {
				return cfg.Default, "", nil
			}
			logError(fmt.Errorf("launch default %q: %w", cfg.Default.Browser, err))
		}
	}

	for _, kb := range installed() {
		target := BrowserTarget{Browser: kb.ConfigKey}
		detected := &Config{Browsers: map[string]BrowserDef{kb.ConfigKey: kb.def()}}
		err := start(target, fallback, link, detected)
		if err == nil {
			return target, "", nil
		}
		logError(fmt.Errorf("launch fallback %q: %w", kb.ConfigKey, err))
	}

	err := errors.New("no browser could be started")
	logError(err)
	return BrowserTarget{}, "", err
}

func logPath() (string, error) {
	path, err := configPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "browser-router.log"), nil
}

// logError records a failure for later, since the windowsgui handler has no
// console. URLs are deliberately left out as they can contain tokens.
func logError(logged error) {
	path, err := logPath()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogSize {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %v\n", time.Now().Format(time.RFC3339), logged)
}
