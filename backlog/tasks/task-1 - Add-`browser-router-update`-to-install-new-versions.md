---
id: TASK-1
title: Add `browser-router update` to install new versions
status: To Do
assignee: []
created_date: '2026-12-24T07:17:24Z'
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
- [ ] #1 `browser-router update` installs the latest GitHub release when it is newer than the running version, and says so when there is nothing to do
- [ ] #2 `browser-router update --check` reports whether a newer version exists without changing anything
- [ ] #3 A download that does not match checksums.txt is rejected and the installed copy is left unchanged
- [ ] #4 On Windows both browser-router.exe and browser-router-open.exe are replaced together, including while browser-router.exe is running
- [ ] #5 If replacing either file fails, the previous versions are restored and links still open
- [ ] #6 A build newer than the latest release is not replaced unless --force is given
- [ ] #7 A copy installed with `go install` is not replaced, and the command to update it is shown instead
- [ ] #8 The link handler makes no network requests
- [ ] #9 Tests cover version comparison, checksum mismatch and restoring after a failure, without using the network
- [ ] #10 The README explains how to update
<!-- AC:END -->
