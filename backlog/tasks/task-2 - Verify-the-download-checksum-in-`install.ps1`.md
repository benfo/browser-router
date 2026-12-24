---
id: TASK-2
title: Verify the download checksum in `install.ps1`
status: To Do
assignee: []
created_date: '2026-12-24T07:17:30Z'
labels: []
dependencies: []
priority: medium
ordinal: 2000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The install script unpacks and installs whatever it downloads. A damaged or incomplete download would replace a working copy, and then links could stop opening. Releases already publish checksums.txt.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The script compares the zip with checksums.txt from the same release before unpacking it
- [ ] #2 On a mismatch or a missing checksum it stops with a clear message and leaves any installed copy unchanged
- [ ] #3 A normal install still works in both Windows PowerShell 5.1 and PowerShell 7
<!-- AC:END -->
