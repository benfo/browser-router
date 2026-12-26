//go:build windows && !handler

package main

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"testing"
)

// TestWaitForInput is the running program in TestUpdateWhileRunning.
func TestWaitForInput(t *testing.T) {
	if os.Getenv("UPDATE_TEST_WAIT") == "" {
		t.Skip("only used as a helper")
	}
	os.Stdout.WriteString("running\n")
	io.Copy(io.Discard, os.Stdin)
}

func TestUpdateWhileRunning(t *testing.T) {
	f := newUpdateFixture(t, "v0.2.0")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	running := f.programs[0].path + ".exe"
	f.programs[0].path = running
	if err := os.Remove(running[:len(running)-len(".exe")]); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(running, data, 0755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(running, "-test.run=^TestWaitForInput$")
	cmd.Env = append(os.Environ(), "UPDATE_TEST_WAIT=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := func() {
		stdin.Close()
		io.Copy(io.Discard, stdout)
		cmd.Wait()
	}
	defer stop()
	if _, err := bufio.NewReader(stdout).ReadString('\n'); err != nil {
		t.Fatal(err)
	}

	if err := f.run(false, false); err != nil {
		t.Fatal(err)
	}
	for _, p := range f.programs {
		if data, _ := os.ReadFile(p.path); string(data) != "new "+p.name {
			t.Errorf("%s was not replaced", p.name)
		}
	}

	// The old copy could not be deleted while running, but can be now.
	stop()
	removeBackups(running)
	f.expect(t, "new")
}
