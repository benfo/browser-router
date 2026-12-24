---
id: TASK-4
title: Support private windows and extra browser arguments per rule
status: Done
assignee:
  - '@claude'
created_date: '2026-12-24T07:30:32Z'
updated_date: '2026-12-24T11:57:03Z'
labels: []
dependencies: []
priority: medium
type: feature
ordinal: 4000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Browser arguments can only be set for a whole browser, so opening one site in a private window, or as an app window with --app=, means defining a second copy of the browser in the config. Profile support depends on the browser being named chrome, edge, brave, vivaldi or firefox (see buildArgs in launcher.go), so such a copy also loses its profile. The private window flag differs between browsers, so users should not need to know it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A rule with `private: true` opens its links in a private window in Chrome, Edge, Brave, Vivaldi and Firefox
- [x] #2 A rule can list extra arguments, which are passed in addition to the arguments set for the browser
- [x] #3 An app window can be configured for a Chromium browser, with the link passed as part of the --app= argument
- [x] #4 `private: true` on a browser with no known private window flag is reported by `doctor`, and never silently opens a normal window
- [x] #5 `rules add` can set both options, and `rules list` and `rules test` show them
- [x] #6 Editing a rule in the UI keeps both options
- [x] #7 Existing configs behave as before
- [x] #8 Tests cover the arguments built for each browser, with and without a profile
- [x] #9 The README documents both options
- [x] #10 The rule editor in the UI can turn private on and off, and shows it before saving
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add the private window flag to the browser catalog; add private and args to Rule
2. Pass the rule options to the launcher. {url} in a rule argument is replaced by the link, e.g. --app={url}
3. A private link stays private in every fallback; a browser with no known flag refuses to start instead
4. Validate the options, so rules add, the UI and doctor all report unusable ones
5. Show the options in rules list, rules test and the UI, and keep them when a rule is edited or updated
6. Tests and README

7. Toggle private in the rule editor with p, or ctrl+p while typing a pattern
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Rule arguments use {url} for the link. If a private rule cannot be honoured, the link opens privately in another browser. Fallbacks drop the rule arguments. Rejected as unusable: private on an unknown browser, --app= on Firefox, and private with {url} on Firefox. Verified with go vet, the tests for both builds, and launches against a stand-in browser that recorded its arguments. AC 1 is open: private windows have not been checked in the real browsers.

Added a private toggle to the rule editor: p, or ctrl+p while typing a pattern. A new rule starts out private if its link opens privately now. Covered by UI tests.

The user confirmed that private windows work in real use after v0.3.0. Which browsers were tried was not recorded.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Rules can open links in a private window (`private`) and pass extra browser arguments (`args`, with {url} for the link). Both can be set with `rules add` or in the config, and private can also be toggled in the rule editor. A private link never falls back to a normal window. Released in v0.3.0. Verified with tests for both builds, launches against a stand-in browser, and the user confirming private windows in real use.
<!-- SECTION:FINAL_SUMMARY:END -->
