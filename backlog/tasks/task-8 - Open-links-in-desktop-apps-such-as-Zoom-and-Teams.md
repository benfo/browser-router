---
id: TASK-8
title: Open links in desktop apps such as Zoom and Teams
status: To Do
assignee: []
created_date: '2026-12-24T12:29:53Z'
labels: []
dependencies: []
priority: medium
type: feature
ordinal: 8000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Meeting links open a browser tab that only hands over to the desktop app, often after a prompt, and leaves the tab behind. A rule can only name a browser, and these apps generally expect their own address format (such as zoommtg:// or msteams:) instead of the web link, so adding the app as a custom browser is not enough. Velja offers this on macOS. The address formats belong to the app makers and can change, so they should be checked against the installed apps before settling the design. Windows comes first; other systems can follow separately.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The address formats for Zoom and Teams are checked against the installed Windows apps and recorded in this task
- [ ] #2 A rule can send Zoom meeting links to the Zoom app and Teams meeting links to the Teams app without opening a browser tab
- [ ] #3 Meeting passwords and other details needed to join are kept
- [ ] #4 Links from the same sites that the app cannot open, such as Zoom account pages, open in a browser
- [ ] #5 If the app is not installed or cannot be started, the link opens in a browser and the reason is logged without the link
- [ ] #6 A link cannot start any app or address scheme that the user has not chosen in a rule
- [ ] #7 Rules for desktop apps can be added with `rules add`, and `rules list`, `rules test` and the UI show them
- [ ] #8 `doctor` reports a rule whose app is not installed
- [ ] #9 Existing configs behave as before
- [ ] #10 Tests cover link conversion, links the app cannot open, and the fallback to a browser
- [ ] #11 The README documents the supported apps and how to set up a rule
<!-- AC:END -->
