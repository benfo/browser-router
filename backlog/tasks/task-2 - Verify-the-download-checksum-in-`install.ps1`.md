---
id: TASK-2
title: Verify the download checksum in `install.ps1`
status: Done
assignee:
  - '@claude'
created_date: '2026-12-24T07:17:30Z'
updated_date: '2026-12-24T12:00:58Z'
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
- [x] #1 The script compares the zip with checksums.txt from the same release before unpacking it
- [x] #2 On a mismatch or a missing checksum it stops with a clear message and leaves any installed copy unchanged
- [x] #3 A normal install still works in both Windows PowerShell 5.1 and PowerShell 7
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. In install.ps1, find checksums.txt in the same release as the zip and stop if it is missing
2. Download both to TEMP, look up the zip's SHA-256 and compare it before touching the install folder
3. Always delete the downloads, also after a failure
4. Run normal, mismatch and missing checksum cases in PowerShell 5.1 and 7 against a throwaway install folder
5. Update the README roadmap
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Ran install.ps1 through iex in PowerShell 5.1 and 7 against the real v0.3.0 release, with a throwaway install folder and the PATH write stubbed. A normal install worked. A truncated zip, a checksums.txt without the zip, and a release without checksums.txt each stopped with a message, left the installed files unchanged and left no downloads behind. Added -UseBasicParsing so 5.1 does not depend on Internet Explorer to parse downloads.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
install.ps1 now compares the zip's SHA-256 with checksums.txt from the same release before unpacking it. On a mismatch or a missing checksum it stops and leaves the installed copy unchanged. Downloads are deleted either way. Verified with normal and failing installs in PowerShell 5.1 and 7. This catches damaged downloads, not a compromised GitHub account.
<!-- SECTION:FINAL_SUMMARY:END -->
