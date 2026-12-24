//go:build !handler

package main

import (
	"debug/buildinfo"
	"runtime/debug"
)

const unknownVersion = "unknown"

// appVersion is the version Go stamps into every build: the tag for a release,
// or the commit (with +dirty for uncommitted changes) for a local build.
func appVersion() string {
	info, ok := debug.ReadBuildInfo()
	return versionOf(info, ok)
}

// fileVersion reads the version of another build without running it.
func fileVersion(path string) string {
	info, err := buildinfo.ReadFile(path)
	return versionOf(info, err == nil)
}

func versionOf(info *debug.BuildInfo, ok bool) string {
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return unknownVersion
	}
	return info.Main.Version
}

// checkHandlerVersion compares this build with the one links are opened with.
func checkHandlerVersion(own, handler string) check {
	switch {
	case own == unknownVersion || handler == unknownVersion:
		return check{checkWarn, "can't tell whether links use this version (this is " + own + ", links use " + handler + ")"}
	case own != handler:
		return check{checkWarn, "links use " + handler + ", but this is " + own + ", so the installed copy may need updating"}
	}
	return check{checkOK, "version: " + own}
}
