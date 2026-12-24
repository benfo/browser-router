package main

import "testing"

// isolateConfig points the config and log at a temp dir on every OS.
func isolateConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, env := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(env, dir)
	}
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
