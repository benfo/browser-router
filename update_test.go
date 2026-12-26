//go:build !handler

package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		installed []string
		want      versionState
	}{
		{[]string{"v0.3.0"}, versionCurrent},
		{[]string{"v0.3.0+dirty"}, versionCurrent},
		{[]string{"v0.2.9"}, versionOlder},
		{[]string{"v0.10.0"}, versionNewer},
		{[]string{"v0.3.1-0.20261224120000-abcdefabcdef+dirty"}, versionNewer},
		{[]string{"v0.2.1-0.20261224120000-abcdefabcdef"}, versionOlder},
		{[]string{unknownVersion}, versionUnknown},
		{[]string{"v0.3.0", "v0.2.0"}, versionOlder},
		{[]string{"v0.3.0", missingVersion}, versionOlder},
		{[]string{"v0.4.0", "v0.2.0"}, versionNewer},
		{[]string{"v0.2.0", unknownVersion}, versionUnknown},
	}
	for _, tt := range tests {
		if got := compareVersions(tt.installed, "v0.3.0"); got != tt.want {
			t.Errorf("%v: got %d, want %d", tt.installed, got, tt.want)
		}
	}
}

// updateFixture is an installed copy and a server with release v0.3.0.
type updateFixture struct {
	updater
	out       *bytes.Buffer
	downloads int
	sums      func(archive []byte) string
}

func newUpdateFixture(t *testing.T, installed string) *updateFixture {
	t.Helper()
	archiveName := fmt.Sprintf("browser-router_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	pack := packTarGz
	if runtime.GOOS == "windows" {
		archiveName, pack = fmt.Sprintf("browser-router_windows_%s.zip", runtime.GOARCH), packZip
	}

	// Two programs on every system, so restoring both is always tested.
	dir := t.TempDir()
	programs := []program{{"cli", filepath.Join(dir, "cli")}, {"handler", filepath.Join(dir, "handler")}}
	contents := map[string]string{"README.md": "readme"}
	for _, p := range programs {
		writeFile(t, p.path, "old "+p.name)
		contents[p.name] = "new " + p.name
	}
	archive := pack(t, contents)

	f := &updateFixture{out: &bytes.Buffer{}}
	f.sums = func(archive []byte) string {
		return fmt.Sprintf("%x  other.zip\n%x  %s\n", sha256.Sum256(nil), sha256.Sum256(archive), archiveName)
	}
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		asset := func(name string) map[string]string {
			return map[string]string{"name": name, "browser_download_url": server.URL + "/" + name}
		}
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.3.0",
			"assets":   []any{asset(archiveName), asset("checksums.txt")},
		})
	})
	mux.HandleFunc("/"+archiveName, func(w http.ResponseWriter, r *http.Request) {
		f.downloads++
		w.Write(archive)
	})
	mux.HandleFunc("/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, f.sums(archive))
	})

	f.updater = updater{
		releaseURL: server.URL + "/latest",
		programs:   programs,
		versionOf:  func(string) string { return installed },
		rename:     os.Rename,
		out:        f.out,
	}
	return f
}

// expect checks both programs and that no temporary files are left.
func (f *updateFixture) expect(t *testing.T, prefix string) {
	t.Helper()
	for _, p := range f.programs {
		if data, err := os.ReadFile(p.path); err != nil || string(data) != prefix+" "+p.name {
			t.Errorf("%s: got %q (%v), want %s version", p.name, data, err, prefix)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(f.programs[0].path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(f.programs) {
		t.Errorf("unexpected files left: %v", entries)
	}
}

func packZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, content := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(content))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func packTarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	w := tar.NewWriter(gz)
	for name, content := range files {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(content))
	}
	if err := errors.Join(w.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUnpack(t *testing.T) {
	want := map[string]string{"a": "one", "b": "two"}
	for name, unpack := range map[string]func() (map[string][]byte, error){
		"zip":    func() (map[string][]byte, error) { return unpackZip(packZip(t, want)) },
		"tar.gz": func() (map[string][]byte, error) { return unpackTarGz(packTarGz(t, want)) },
	} {
		got, err := unpack()
		if err != nil || len(got) != 2 || string(got["a"]) != "one" || string(got["b"]) != "two" {
			t.Errorf("%s: got %q (%v)", name, got, err)
		}
	}
}

func TestUpdate(t *testing.T) {
	tests := []struct {
		name             string
		installed        string
		checkOnly, force bool
		goInstalled      bool
		want, output     string
	}{
		{name: "older", installed: "v0.2.0", want: "new", output: "Installed v0.3.0"},
		{name: "current", installed: "v0.3.0", want: "old", output: "Already up to date"},
		{name: "newer", installed: "v0.4.0", want: "old", output: "--force"},
		{name: "newer, forced", installed: "v0.4.0", force: true, want: "new", output: "Installed v0.3.0"},
		{name: "unknown", installed: unknownVersion, want: "old", output: "--force"},
		{name: "unknown, forced", installed: unknownVersion, force: true, want: "new", output: "Installed v0.3.0"},
		{name: "check, older", installed: "v0.2.0", checkOnly: true, want: "old", output: "v0.3.0 is available"},
		{name: "check, forced", installed: "v0.2.0", checkOnly: true, force: true, want: "old", output: "v0.3.0 is available"},
		{name: "check, current", installed: "v0.3.0", checkOnly: true, want: "old", output: "Already up to date"},
		{name: "go install", installed: "v0.2.0", goInstalled: true, want: "old", output: goInstallCommand},
		{name: "go install, forced", installed: "v0.2.0", goInstalled: true, force: true, want: "old", output: goInstallCommand},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newUpdateFixture(t, tt.installed)
			f.goInstalled = tt.goInstalled
			if err := f.run(tt.checkOnly, tt.force); err != nil {
				t.Fatal(err)
			}
			f.expect(t, tt.want)
			if !strings.Contains(f.out.String(), tt.output) {
				t.Errorf("output %q doesn't mention %q", f.out, tt.output)
			}
			if tt.want == "old" && f.downloads > 0 {
				t.Error("downloaded the release without installing it")
			}
		})
	}
}

func TestUpdateRejectsBadDownloads(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(*updateFixture)
		want   string
	}{
		"wrong checksum": {func(f *updateFixture) {
			sums := f.sums
			f.sums = func([]byte) string { return sums([]byte("something else")) }
		}, "doesn't match its checksum"},
		"no checksum": {func(f *updateFixture) {
			f.sums = func([]byte) string { return "" }
		}, "doesn't list"},
		"missing program": {func(f *updateFixture) {
			f.programs[1].name = "absent"
		}, "has no absent"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newUpdateFixture(t, "v0.2.0")
			tt.change(f)
			err := f.run(false, false)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %v, want %q", err, tt.want)
			}
			f.programs[1].name = "handler"
			f.expect(t, "old")
		})
	}
}

func TestUpdateRestoresAfterFailure(t *testing.T) {
	// Each program is renamed away and then replaced.
	for failAt := 1; failAt <= 4; failAt++ {
		t.Run(fmt.Sprintf("rename %d", failAt), func(t *testing.T) {
			f := newUpdateFixture(t, "v0.2.0")
			calls := 0
			f.rename = func(from, to string) error {
				if calls++; calls == failAt {
					return errors.New("in use")
				}
				return os.Rename(from, to)
			}
			err := f.run(false, false)
			if err == nil || !strings.Contains(err.Error(), "previous version was restored") {
				t.Errorf("got error %v", err)
			}
			f.expect(t, "old")
		})
	}
}

func TestUpdateAddsMissingProgram(t *testing.T) {
	f := newUpdateFixture(t, "v0.3.0")
	if err := os.Remove(f.programs[1].path); err != nil {
		t.Fatal(err)
	}
	if err := f.run(false, false); err != nil {
		t.Fatal(err)
	}
	f.expect(t, "new")
}

func TestIsGoInstalled(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOBIN", filepath.Join(dir, "gobin"))
	t.Setenv("GOPATH", filepath.Join(dir, "gopath"))
	for path, want := range map[string]bool{
		filepath.Join(dir, "gobin", "br"):         true,
		filepath.Join(dir, "gopath", "bin", "br"): true,
		filepath.Join(dir, "programs", "br"):      false,
	} {
		writeFile(t, path, "")
		if got := isGoInstalled(path); got != want {
			t.Errorf("%s: got %v, want %v", path, got, want)
		}
	}
}

// The link handler must never go online.
func TestHandlerHasNoHTTP(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "-tags", "handler", ".")
	cmd.Env = append(os.Environ(), "GOOS=windows")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if pkg == "net/http" || pkg == "crypto/tls" {
			t.Errorf("the handler includes %s", pkg)
		}
	}
}
