---
id: TASK-1
title: Add browser-router update to install new versions
status: Done
assignee:
  - '@claude'
created_date: '2026-12-24T07:17:24Z'
updated_date: '2026-12-26T07:10:44Z'
labels: []
dependencies: []
priority: high
ordinal: 1000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Updating means running the install script again, and nothing says when a copy is old. This was noticed when links kept using an outdated build after newer ones existed. Every build already carries its version (see version.go), and GitHub releases already include checksums.txt. Agreed limits: it only goes online when the user runs it, never from the link handler; and the checksum catches damaged downloads, not a compromised GitHub account, which would need code signing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 `browser-router update` installs the latest GitHub release when it is newer than the running version, and says so when there is nothing to do
- [x] #2 `browser-router update --check` reports whether a newer version exists without changing anything
- [x] #3 A download that does not match checksums.txt is rejected and the installed copy is left unchanged
- [x] #4 On Windows both browser-router.exe and browser-router-open.exe are replaced together, including while browser-router.exe is running
- [x] #5 If replacing either file fails, the previous versions are restored and links still open
- [x] #6 A build newer than the latest release is not replaced unless --force is given
- [x] #7 A copy installed with `go install` is not replaced, and the command to update it is shown instead
- [x] #8 The link handler makes no network requests
- [x] #9 Tests cover version comparison, checksum mismatch and restoring after a failure, without using the network
- [x] #10 The README explains how to update
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add `update.go` (`//go:build !handler`) with the `update` command and its `--check` and `--force` flags, and register it in main.go. Nothing in it is compiled into the handler.
2. Look up the latest release through the GitHub API, using a base URL that tests can point at a local server.
3. Compare versions with `golang.org/x/mod/semver` (new dependency). It orders the versions Go stamps on local builds correctly. An unknown version is not replaced without --force. On Windows, also compare browser-router-open.exe, so an outdated handler next to a current CLI is still updated.
4. Detect `go install` copies by the module checksum in the build info, or by being in GOBIN or GOPATH/bin. Show the `go install ...@latest` command instead of replacing them, even with --force.
5. Download the archive for this OS and architecture and checksums.txt. Check the SHA-256 before unpacking or touching the installed copy. Read zip on Windows and tar.gz elsewhere, taking only the expected program files.
6. Write the new files next to the installed ones, then rename each current file to `.old` and the new one into place. Windows allows renaming a running program. If any step fails, undo every rename. Leftover `.old` files are removed on the next update, since a running one can't be deleted.
7. On Windows, warn if links are registered to a handler in another folder, since updating this copy would not change them.
8. Tests, using a local test server and temp folders: version comparison, checksum mismatch, missing files in the archive, restoring after a failure on either file, go install detection, and --check changing nothing. Add a test that the handler build does not include net/http. Add a Windows test that replaces a running program.
9. Update the README install section and remove the roadmap item.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added in update.go, following the plan. The handler is replaced last, so nothing can fail after links start using the new version.

Checked with throwaway copies against the real v0.3.0 release: --check and a plain update left a newer build alone, and --force replaced both programs while browser-router.exe was running. The normal older-to-newer path is covered by tests with a local server, not with a real release, as none is newer than this build.

Open (criterion 7): go install copies are detected and shown the command, but that command fails for v0.2.0, v0.2.1 and v0.3.0. Go rejects the backticks in the file names of TASK-1 and TASK-2. It needs those files renamed and a new release.

Correction: go install also fails for v0.1.1, with the same error. v0.1.0 was not tried.

Resolved: TASK-1 and TASK-2 were renamed and v0.4.0 released. go install @latest and @v0.4.0 both work. The go install copy was recognised by its module checksum and left unchanged, even with --force. A real update to v0.4.0 from an older build also replaced both programs.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added `browser-router update`, with --check and --force. It checks the release against checksums.txt, replaces both programs together and restores them if anything fails. go install copies are left alone and shown the command to run. The link handler contains no HTTP code, which a test enforces.

Released in v0.4.0. Tests pass on Windows and Linux in CI; the macOS job was still waiting for a runner. Checked against the real release with throwaway copies.

go install was broken by backticks in two task file names, so keep them out of task titles.
<!-- SECTION:FINAL_SUMMARY:END -->
