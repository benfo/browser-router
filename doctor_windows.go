//go:build windows && !handler

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func checkRegistration() []check {
	handler, err := registeredHandler()
	if errors.Is(err, registry.ErrNotExist) {
		return []check{{checkFail, "not registered — run: browser-router register"}}
	}
	if err != nil {
		return []check{{checkFail, "registration is incomplete — run: browser-router register"}}
	}

	var checks []check
	for _, scheme := range []string{"http", "https"} {
		if progID := defaultProgID(scheme); progID == "BrowserRouter" {
			checks = append(checks, check{checkOK, scheme + " links open with Browser Router"})
		} else {
			checks = append(checks, check{checkFail, fmt.Sprintf("%s links open with %q — choose Browser Router in Settings > Default Apps", scheme, progID)})
		}
	}

	if _, err := os.Stat(handler); err != nil {
		return append(checks, check{checkFail, fmt.Sprintf("registered handler is missing: %s — run: browser-router register", handler)})
	}
	return append(checks,
		check{checkOK, "handler: " + handler},
		checkHandlerVersion(appVersion(), fileVersion(handler)))
}

// registeredHandler is the program Windows starts for links.
func registeredHandler() (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Classes\BrowserRouter\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	command, _, err := k.GetStringValue("")
	if err != nil {
		// Not wrapped, as ErrNotExist means there is no registration at all.
		return "", fmt.Errorf("read the registered command: %v", err)
	}
	return handlerPath(command), nil
}

// handlerPath extracts the executable from a command like: "C:\path\open.exe" "%1"
func handlerPath(command string) string {
	if quoted, ok := strings.CutPrefix(command, `"`); ok {
		path, _, _ := strings.Cut(quoted, `"`)
		return path
	}
	path, _, _ := strings.Cut(command, " ")
	return path
}

// defaultProgID asks the shell, since where Windows stores the user's choice
// differs between versions.
func defaultProgID(scheme string) string {
	const (
		assocfIsProtocol = 0x1000
		assocstrProgID   = 20
	)
	name, err := windows.UTF16PtrFromString(scheme)
	if err != nil {
		return ""
	}
	buf := make([]uint16, 256)
	size := uint32(len(buf))
	hr, _, _ := windows.NewLazySystemDLL("shlwapi.dll").NewProc("AssocQueryStringW").Call(
		assocfIsProtocol, assocstrProgID,
		uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if hr != 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}
