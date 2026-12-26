//go:build !windows && !handler

package main

// otherHandler is only needed where links open with a separate program.
func otherHandler([]program) string { return "" }
