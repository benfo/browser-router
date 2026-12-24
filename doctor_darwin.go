//go:build darwin && !handler

package main

func checkRegistration() []check {
	return []check{{checkWarn, "registration can't be checked on macOS yet (see: browser-router register)"}}
}
