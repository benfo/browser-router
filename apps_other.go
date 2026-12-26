//go:build !windows

package main

import "errors"

var errAppsUnsupported = errors.New("desktop apps are only supported on Windows")

func checkRegisteredScheme(string) error { return errAppsUnsupported }

func openScheme(string) error { return errAppsUnsupported }
