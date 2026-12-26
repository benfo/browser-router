package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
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
	Browser     string   `yaml:"browser"`
	Profile     string   `yaml:"profile,omitempty"`
	Private     bool     `yaml:"private,omitempty"`
	Args        []string `yaml:"args,omitempty"` // {url} is replaced by the link
}

func (r Rule) options() launchOptions { return launchOptions{Private: r.Private, Args: r.Args} }

type BrowserTarget struct {
	Browser string `yaml:"browser"`
	Profile string `yaml:"profile,omitempty"`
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
