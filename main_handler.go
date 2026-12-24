//go:build handler

package main

import "os"

// main is the entry point for browser-router-open.exe — the windowsgui binary
// registered with Windows as the default browser handler.
// The registry command is: "browser-router-open.exe" "%1"
// It receives the URL as the sole argument, routes it, and exits silently.
// Failures are written to the log file (see logPath).
func main() {
	if len(os.Args) < 2 {
		os.Exit(1)
	}
	if err := openURL(os.Args[1]); err != nil {
		os.Exit(1)
	}
}
