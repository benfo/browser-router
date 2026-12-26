//go:build windows

package main

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// checkRegisteredScheme is needed before openScheme, as Windows offers to look
// for an app in the Store instead of failing.
func checkRegisteredScheme(scheme string) error {
	if defaultProgID(scheme) == "" {
		return errors.New("not installed")
	}
	return nil
}

// openScheme starts the app registered for the address.
func openScheme(address string) error {
	file, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return errors.New("the address is not valid")
	}
	return windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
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
