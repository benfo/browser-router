//go:build linux && !handler

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

func checkRegistration() []check {
	var checks []check
	for _, scheme := range []string{"http", "https"} {
		out, err := exec.Command("xdg-mime", "query", "default", "x-scheme-handler/"+scheme).Output()
		app := strings.TrimSpace(string(out))
		switch {
		case err != nil:
			checks = append(checks, check{checkWarn, fmt.Sprintf("could not check %s links: %v", scheme, err)})
		case app == "browser-router.desktop":
			checks = append(checks, check{checkOK, scheme + " links open with Browser Router"})
		default:
			checks = append(checks, check{checkFail, fmt.Sprintf("%s links open with %q — run: browser-router register", scheme, app)})
		}
	}
	return checks
}
