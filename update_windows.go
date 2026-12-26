//go:build windows && !handler

package main

import "os"

// otherHandler returns the program links open with if it isn't one of programs,
// in which case updating them doesn't change how links open.
func otherHandler(programs []program) string {
	handler, err := registeredHandler()
	if err != nil {
		return ""
	}
	registered, err := os.Stat(handler)
	if err != nil {
		return "" // doctor reports a missing handler
	}
	for _, p := range programs {
		if info, err := os.Stat(p.path); err == nil && os.SameFile(info, registered) {
			return ""
		}
	}
	return handler
}
