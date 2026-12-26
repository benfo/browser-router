package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// isolateConfig points the config and log at a temp dir on every OS.
func isolateConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, env := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(env, dir)
	}
}

// captureStdout returns what run prints.
func captureStdout(t *testing.T, run func()) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = stdout }()
	run()
	f.Close()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLoadConfig(t *testing.T) {
	isolateConfig(t)
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}

	writeFile(t, path, "default:\n  browser: chrome\n")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Browsers == nil {
		t.Error("Browsers is nil, so adding a detected browser would panic")
	}

	writeFile(t, path, "rules: [\n")
	if _, err := loadConfig(); err == nil {
		t.Error("malformed config loaded without error")
	}
}

func TestSaveConfig(t *testing.T) {
	isolateConfig(t)
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	cfg := defaultConfig()
	cfg.Tracking = Tracking{Remove: true, Params: []string{"ref"}, Except: []string{"example.com"}}
	for _, match := range []string{"a.com", "b.com"} { // create, then replace
		cfg.Rules = append(cfg.Rules, Rule{Match: match, Browser: "chrome", Profile: "Work", Private: true, Args: []string{"--app={url}"}})
		if err := saveConfig(cfg); err != nil {
			t.Fatal(err)
		}
		got, err := loadConfig()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, cfg) {
			t.Errorf("got %+v, want %+v", got, cfg)
		}
	}
	files, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Errorf("temporary files left behind: %v", files)
	}
}
