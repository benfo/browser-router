---
id: TASK-8
title: Open links in desktop apps such as Zoom and Teams
status: Done
assignee:
  - '@claude'
created_date: '2026-12-24T12:29:53Z'
updated_date: '2026-12-26T07:43:59Z'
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
- [x] #1 The address formats for Zoom and Teams are checked against the installed Windows apps and recorded in this task
- [x] #2 A rule can send Zoom meeting links to the Zoom app and Teams meeting links to the Teams app without opening a browser tab
- [x] #3 Meeting passwords and other details needed to join are kept
- [x] #4 Links from the same sites that the app cannot open, such as Zoom account pages, open in a browser
- [x] #5 If the app is not installed or cannot be started, the link opens in a browser and the reason is logged without the link
- [x] #6 A link cannot start any app or address scheme that the user has not chosen in a rule
- [x] #7 Rules for desktop apps can be added with `rules add`, and `rules list`, `rules test` and the UI show them
- [x] #8 `doctor` reports a rule whose app is not installed
- [x] #9 Existing configs behave as before
- [x] #10 Tests cover link conversion, links the app cannot open, and the fallback to a browser
- [x] #11 The README documents the supported apps and how to set up a rule
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add an optional app field to rules (zoom or teams). browser and profile on the same rule stay optional and are used when the app cannot open the link; without them the default browser is used.
2. Add apps.go with a fixed list of apps. Each converts only its own meeting links, built from checked parts: zoommtg://<host>/join?action=join&confno=...&pwd=...&tk=... and msteams:/l/meetup-join/... or msteams:/meet/...
3. On Windows, check that the address scheme is registered, then start it through the shell. Report other systems as unsupported, so the link opens in a browser.
4. Try the app first in openWithFallback, log failures without the link, then use the existing browser fallbacks. Unwrap redirect links for apps.
5. Support apps in rules add/list/test, the UI, the monitor and doctor.
6. Add tests and README documentation, and check the formats against the installed apps.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Address formats, checked on Windows on 2026-12-26 against the installed apps and their launch pages:
- Zoom 7.2.1.48556 registers zoommtg and zoomus in HKLM, both as "Zoom.exe" "--url=%1". Its launch page script uses zoommtg on Windows, with action, confno, pwd, tk, uname and others. Opened zoommtg://zoom.us/join?action=join&confno=1234567890&pwd=abc.1: the app started and showed "Invalid meeting ID" for that ID, so it reads the format.
- Teams 26334.1708.5530.6563 (Store package) registers msteams, ms-teams and web+msteams. Its launch page script uses msteams: (or web+msteams:, by feature flag) followed by the path and query of the web link. Opened msteams:/meet/1234567890123?p=abcdef through launch(): the app showed its "Meeting join" screen with "Join now".
- Not opened live: msteams:/l/meetup-join/... (format from the launch page script), Zoom webinars, and any real meeting with a password.

Decisions:
- A rule has app, plus an optional browser and profile for links the app can't open (chosen by the user).
- The app list is fixed in apps.go. Addresses are built from checked parts and refused if they contain quotes, spaces or similar characters.
- Left to the browser: teams.live.com, Zoom personal links (/my/), webinar links without tk, and links with zak or jmak.
- The scheme registration is checked before starting, as Windows can offer the Store instead of failing.
- A redirect link is unwrapped for the app, so Safe Links does not scan it. The README says so.

Added a Desktop apps section to the Browsers tab after review: it shows whether each app is installed and which rules use it, and Enter starts or edits its rule.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Rules can now send Zoom and Teams meeting links to the desktop app on Windows with app: zoom or app: teams. Links the app can't open, and any failure to start it, go to the rule's browser or the default one, and failures are logged without the link. Supported in rules add, list and test, the UI, the monitor and doctor, and documented in the README. Existing configs keep their format and behaviour.

All tests pass in both builds, and vet passes for Windows, Linux and macOS. Both address formats were opened in the installed apps with made-up meeting IDs. No real meeting was joined.
<!-- SECTION:FINAL_SUMMARY:END -->
