//go:build !handler

package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/mod/semver"
)

const (
	latestReleaseURL = "https://api.github.com/repos/benfo/browser-router/releases/latest"
	goInstallCommand = "go install github.com/benfo/browser-router@latest"
	maxDownloadSize  = 200 << 20
)

// program is an installed executable and its name in the release archive.
type program struct {
	name string
	path string
}

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

type updater struct {
	releaseURL  string
	programs    []program
	versionOf   func(path string) string
	goInstalled bool
	rename      func(from, to string) error
	out         io.Writer
	showBar     bool // draw a progress bar while downloading
}

func updateCmd() *cobra.Command {
	var checkOnly, force bool

	cmd := &cobra.Command{
		Use:   "update",
		Short: "Install the latest release",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true

			self, err := os.Executable()
			if err != nil {
				return err
			}
			if self, err = filepath.EvalSymlinks(self); err != nil {
				return err
			}
			u := updater{
				releaseURL:  latestReleaseURL,
				programs:    installedPrograms(self),
				versionOf:   fileVersion,
				goInstalled: isGoInstalled(self),
				rename:      renameFile,
				out:         cmd.OutOrStdout(),
				showBar:     canShowProgress(os.Stdout),
			}
			if u.goInstalled {
				u.programs = u.programs[:1] // go install doesn't build the handler
			}
			if err := u.run(checkOnly, force); err != nil {
				return err
			}
			if handler := otherHandler(u.programs); handler != "" {
				fmt.Fprintf(u.out, "\nLinks open with another copy, which this doesn't update: %s\n"+
					"To use this copy for links, run: browser-router register\n", handler)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&checkOnly, "check", false, "Only say whether a newer version exists")
	cmd.Flags().BoolVar(&force, "force", false, "Install the latest release even if this build is newer or its version is unknown")
	return cmd
}

// installedPrograms lists the programs to replace. The handler comes last, so
// that once links use the new version nothing is left that could fail.
func installedPrograms(self string) []program {
	if runtime.GOOS != "windows" {
		return []program{{"browser-router", self}}
	}
	const handler = "browser-router-open.exe"
	return []program{
		{"browser-router.exe", self},
		{handler, filepath.Join(filepath.Dir(self), handler)},
	}
}

// isGoInstalled reports whether Go manages this copy. Only builds of a
// downloaded module carry its checksum; the folder covers `go install .`.
func isGoInstalled(path string) bool {
	if info, err := buildinfo.ReadFile(path); err == nil && info.Main.Sum != "" {
		return true
	}
	dirs := []string{os.Getenv("GOBIN")}
	for _, gopath := range filepath.SplitList(os.Getenv("GOPATH")) {
		dirs = append(dirs, filepath.Join(gopath, "bin"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "go", "bin"))
	}
	own, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return false
	}
	for _, dir := range dirs {
		if info, err := os.Stat(dir); err == nil && os.SameFile(info, own) {
			return true
		}
	}
	return false
}

func (u updater) run(checkOnly, force bool) error {
	client := &http.Client{Timeout: 5 * time.Minute}
	data, err := download(client, u.releaseURL, nil)
	if err != nil {
		return fmt.Errorf("could not look up the latest release: %w", err)
	}
	var latest release
	if err := json.Unmarshal(data, &latest); err != nil {
		return fmt.Errorf("could not read the latest release: %w", err)
	}
	if !semver.IsValid(latest.Tag) {
		return fmt.Errorf("the latest release has an unexpected version: %q", latest.Tag)
	}

	installed := make([]string, len(u.programs))
	for i, p := range u.programs {
		if _, err := os.Stat(p.path); errors.Is(err, fs.ErrNotExist) {
			installed[i] = missingVersion
		} else {
			installed[i] = u.versionOf(p.path)
		}
	}
	state := compareVersions(installed, latest.Tag)
	current := describeVersions(installed)

	switch state {
	case versionCurrent:
		fmt.Fprintf(u.out, "Already up to date (%s)\n", current)
	case versionOlder:
		fmt.Fprintf(u.out, "%s is available (installed: %s)\n", latest.Tag, current)
	case versionNewer:
		fmt.Fprintf(u.out, "This build (%s) is newer than the latest release (%s)\n", current, latest.Tag)
	case versionUnknown:
		fmt.Fprintf(u.out, "The latest release is %s, but the installed version can't be compared with it (%s)\n", latest.Tag, current)
	}

	switch {
	case checkOnly:
		return nil
	case u.goInstalled:
		if state != versionCurrent || force {
			fmt.Fprintf(u.out, "This copy was installed with Go. To install the latest release, run:\n  %s\n", goInstallCommand)
		}
		return nil
	case force || state == versionOlder:
	case state == versionCurrent:
		return nil
	default:
		fmt.Fprintln(u.out, "Nothing was changed. To install the release anyway, run: browser-router update --force")
		return nil
	}

	files, err := u.fetch(client, latest)
	if err != nil {
		return fmt.Errorf("%w\nNothing was changed", err)
	}
	if err := u.replace(files); err != nil {
		return err
	}
	fmt.Fprintf(u.out, "Installed %s\n", latest.Tag)
	return nil
}

// ── versions ──────────────────────────────────────────────────────────────────

const missingVersion = "missing"

type versionState int

const (
	versionCurrent versionState = iota
	versionOlder
	versionNewer
	versionUnknown
)

// compareVersions asks for care first: if any program is unknown or newer than
// the release, that decides, even if another one is older.
func compareVersions(installed []string, latest string) versionState {
	state := versionCurrent
	for _, version := range installed {
		found := versionCurrent
		switch {
		case version == missingVersion:
			found = versionOlder
		case !semver.IsValid(version):
			found = versionUnknown
		default:
			switch semver.Compare(version, latest) {
			case -1:
				found = versionOlder
			case 1:
				found = versionNewer
			}
		}
		state = max(state, found)
	}
	return state
}

func describeVersions(installed []string) string {
	if len(installed) == 2 && installed[0] != installed[1] {
		return installed[0] + ", link handler " + installed[1]
	}
	return installed[0]
}

// ── download ──────────────────────────────────────────────────────────────────

// fetch returns the new programs in the order of u.programs.
func (u updater) fetch(client *http.Client, r release) ([][]byte, error) {
	archiveName := fmt.Sprintf("browser-router_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		archiveName = fmt.Sprintf("browser-router_windows_%s.zip", runtime.GOARCH)
	}
	get := func(name string, bar *progressBar) ([]byte, error) {
		for _, asset := range r.Assets {
			if asset.Name == name {
				data, err := download(client, asset.URL, bar)
				if err != nil {
					return nil, fmt.Errorf("could not download %s: %w", name, err)
				}
				return data, nil
			}
		}
		return nil, fmt.Errorf("release %s has no %s", r.Tag, name)
	}

	sums, err := get("checksums.txt", nil)
	if err != nil {
		return nil, err
	}
	var bar *progressBar
	if u.showBar {
		bar = &progressBar{out: u.out, label: "Downloading " + r.Tag}
	}
	archive, err := get(archiveName, bar)
	if err != nil {
		return nil, err
	}
	if err := verifyChecksum(archiveName, archive, sums); err != nil {
		return nil, err
	}

	unpack := unpackTarGz
	if strings.HasSuffix(archiveName, ".zip") {
		unpack = unpackZip
	}
	unpacked, err := unpack(archive)
	if err != nil {
		return nil, fmt.Errorf("could not unpack %s: %w", archiveName, err)
	}
	files := make([][]byte, len(u.programs))
	for i, p := range u.programs {
		if files[i] = unpacked[p.name]; len(files[i]) == 0 {
			return nil, fmt.Errorf("%s has no %s", archiveName, p.name)
		}
	}
	return files, nil
}

// download shows its progress if bar is not nil.
func download(client *http.Client, url string, bar *progressBar) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the server answered %s", resp.Status)
	}
	if bar == nil {
		return readLimited(resp.Body)
	}
	bar.start(resp.ContentLength)
	defer bar.finish()
	return readLimited(io.TeeReader(resp.Body, bar))
}

func readLimited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxDownloadSize+1))
	if err == nil && len(data) > maxDownloadSize {
		err = errors.New("the file is unexpectedly large")
	}
	return data, err
}

// verifyChecksum expects lines of "<sha256>  <file name>".
func verifyChecksum(name string, data, sums []byte) error {
	for line := range strings.Lines(string(sums)) {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] != name {
			continue
		}
		sum := sha256.Sum256(data)
		if !strings.EqualFold(fields[0], hex.EncodeToString(sum[:])) {
			return fmt.Errorf("%s doesn't match its checksum, so the download is probably damaged", name)
		}
		return nil
	}
	return fmt.Errorf("checksums.txt doesn't list %s, so the download can't be checked", name)
}

func unpackZip(data []byte) (map[string][]byte, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, f := range archive.File {
		if !f.Mode().IsRegular() {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		files[f.Name], err = readLimited(r)
		r.Close()
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

func unpackTarGz(data []byte) (map[string][]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for archive := tar.NewReader(gz); ; {
		header, err := archive.Next()
		if err == io.EOF {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		if files[header.Name], err = readLimited(archive); err != nil {
			return nil, err
		}
	}
}

// ── replace ───────────────────────────────────────────────────────────────────

// replace swaps in all programs or none. A running program can't be
// overwritten or deleted on Windows, but it can be renamed.
func (u updater) replace(files [][]byte) error {
	for _, p := range u.programs {
		removeBackups(p.path)
	}

	// Write everything first, so a full disk or missing permission shows up
	// before anything is touched.
	staged := make([]string, len(files))
	for i, p := range u.programs {
		path, err := writeTemp(p.path, ".new", files[i])
		if err != nil {
			return fmt.Errorf("could not write the new version: %w\nNothing was changed", err)
		}
		defer os.Remove(path) // no-op once renamed
		staged[i] = path
	}

	var undo []func() error
	fail := func(err error) error {
		var failed []error
		for i := len(undo) - 1; i >= 0; i-- {
			if undoErr := undo[i](); undoErr != nil {
				failed = append(failed, undoErr)
			}
		}
		if len(failed) > 0 {
			return fmt.Errorf("could not install the new version: %w\nThe previous version could not be fully restored, so install again: %w", err, errors.Join(failed...))
		}
		return fmt.Errorf("could not install the new version: %w\nThe previous version was restored", err)
	}

	for i, p := range u.programs {
		if _, err := os.Stat(p.path); err == nil {
			backup, err := writeTemp(p.path, ".old", nil)
			if err != nil {
				return fail(err)
			}
			if err := u.rename(p.path, backup); err != nil {
				os.Remove(backup)
				return fail(err)
			}
			undo = append(undo, func() error { return u.rename(backup, p.path) })
		} else {
			undo = append(undo, func() error {
				if err := os.Remove(p.path); !errors.Is(err, fs.ErrNotExist) {
					return err
				}
				return nil
			})
		}
		if err := u.rename(staged[i], p.path); err != nil {
			return fail(err)
		}
	}

	for _, p := range u.programs {
		removeBackups(p.path)
	}
	return nil
}

func writeTemp(path, suffix string, data []byte) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*"+suffix)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0755)
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// removeBackups leaves any that are still running for the next update.
func removeBackups(path string) {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), filepath.Base(path)+".") && strings.HasSuffix(e.Name(), ".old") {
			os.Remove(filepath.Join(filepath.Dir(path), e.Name()))
		}
	}
}
