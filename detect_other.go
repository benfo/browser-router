//go:build !windows

package main

func lookupRegisteredExe(string) string { return "" }
