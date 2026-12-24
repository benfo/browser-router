//go:build windows && !handler

package main

import "testing"

func TestHandlerPath(t *testing.T) {
	for command, want := range map[string]string{
		`"C:\Program Files\br\open.exe" "%1"`: `C:\Program Files\br\open.exe`,
		`C:\br\open.exe "%1"`:                 `C:\br\open.exe`,
	} {
		if got := handlerPath(command); got != want {
			t.Errorf("handlerPath(%s) = %q, want %q", command, got, want)
		}
	}
}
