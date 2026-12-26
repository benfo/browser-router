package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Default  BrowserTarget         `yaml:"default"`
	Rules    []Rule                `yaml:"rules"`
	Browsers map[string]BrowserDef `yaml:"browsers"`
	Tracking Tracking              `yaml:"tracking,omitempty"`
}

type Rule struct {
	Description string   `yaml:"description,omitempty"`
	Match       string   `yaml:"match"`
	App         string   `yaml:"app,omitempty"` // desktop app for the links it can open
	Browser     string   `yaml:"browser,omitempty"`
	Profile     string   `yaml:"profile,omitempty"`
	Private     bool     `yaml:"private,omitempty"`
	Args        []string `yaml:"args,omitempty"` // {url} is replaced by the link
}

func (r Rule) options() launchOptions { return launchOptions{Private: r.Private, Args: r.Args} }

// target is what the rule was made for: its app, or else its browser.
func (r Rule) target() BrowserTarget {
	if r.App != "" {
		return BrowserTarget{App: r.App}
	}
	return BrowserTarget{Browser: r.Browser, Profile: r.Profile}
}

// browserTarget is where links open that the rule's app can't. Only a rule with
// an app can leave out the browser, which then is the default one.
func (r Rule) browserTarget(cfg *Config) BrowserTarget {
	if r.App != "" && r.Browser == "" {
		return cfg.Default
	}
	return BrowserTarget{Browser: r.Browser, Profile: r.Profile}
}

// details describes the rest of the rule after its target.
func (r Rule) details() string {
	var parts []string
	if r.App != "" && r.Browser != "" {
		parts = append(parts, "else "+BrowserTarget{Browser: r.Browser, Profile: r.Profile}.text())
	}
	if options := r.options().String(); options != "" {
		parts = append(parts, options)
	}
	return strings.Join(parts, ", ")
}

type BrowserTarget struct {
	App     string `yaml:"-"` // set instead of the browser when a desktop app opens the link
	Browser string `yaml:"browser"`
	Profile string `yaml:"profile,omitempty"`
}

func (t BrowserTarget) text() string {
	switch {
	case t.App != "":
		return t.App + " app"
	case t.Profile != "":
		return t.Browser + " / " + t.Profile
	}
	return t.Browser
}

type BrowserDef struct {
	Windows string   `yaml:"windows"`
	Darwin  string   `yaml:"darwin"`
	Linux   string   `yaml:"linux"`
	Args    []string `yaml:"args,omitempty"`
}

func (b BrowserDef) Executable() string {
	switch runtime.GOOS {
	case "windows":
		return b.Windows
	case "darwin":
		return b.Darwin
	default:
		return b.Linux
	}
}

func (c *Config) browserNames() []string {
	names := make([]string, 0, len(c.Browsers))
	for name := range c.Browsers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "browser-router", "config.yaml"), nil
}

func loadConfig() (*Config, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return defaultConfig(), nil
	}
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	if cfg.Browsers == nil {
		cfg.Browsers = map[string]BrowserDef{}
	}
	return &cfg, nil
}

func saveConfig(cfg *Config) error {
	path, err := configPath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	return replaceFile(path, data)
}

// replaceFile swaps the file in one step, so a link opened during a save never
// reads a half-written config.
func replaceFile(path string, data []byte) error {
	// Keep a symlinked config (e.g. in a synced folder) a symlink.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op once renamed
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}

	return renameFile(tmp.Name(), path)
}

// renameFile retries for a moment, as Windows refuses the rename while another
// process is reading the file.
func renameFile(from, to string) error {
	for attempt := 0; ; attempt++ {
		err := os.Rename(from, to)
		if err == nil || attempt == 20 {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func defaultConfig() *Config {
	return &Config{
		Default: BrowserTarget{Browser: "chrome"},
		Rules:   []Rule{},
		Browsers: map[string]BrowserDef{
			"chrome": {
				Windows: `C:\Program Files\Google\Chrome\Application\chrome.exe`,
				Darwin:  `/Applications/Google Chrome.app/Contents/MacOS/Google Chrome`,
				Linux:   `google-chrome`,
			},
			"edge": {
				Windows: `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
				Darwin:  `/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge`,
				Linux:   `microsoft-edge`,
			},
			"firefox": {
				Windows: `C:\Program Files\Mozilla Firefox\firefox.exe`,
				Darwin:  `/Applications/Firefox.app/Contents/MacOS/firefox`,
				Linux:   `firefox`,
			},
		},
	}
}
