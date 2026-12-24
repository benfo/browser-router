---
id: TASK-5
title: Match rules on the app a link was opened from
status: To Do
assignee: []
created_date: '2026-12-24T07:30:38Z'
labels: []
dependencies: []
priority: medium
type: feature
ordinal: 5000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Rules can only look at the address, so sending everything clicked in a work app to a work profile takes a separate rule for every site. The app a link came from often says more about where it belongs than the address does. The operating system does not tell the handler who opened a link; on Windows it may be found from the parent process, but some apps hand links over through another process, so it will not always be known. How reliable this is for common apps should be checked before settling the design. Windows comes first; other systems can follow separately.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The apps Windows can identify are checked and recorded in this task for at least Slack, Teams, Outlook, VS Code and Windows Terminal
- [ ] #2 A rule can require a source app, on its own or together with an address pattern
- [ ] #3 First match wins still applies, so a more specific rule placed above a source app rule takes priority
- [ ] #4 When the source app is unknown, or on a system where it is not supported, rules that require one do not match and the link still opens
- [ ] #5 The Activity tab shows the source app of each link when it is known
- [ ] #6 `rules add` can set the source app, and `rules test` can be given one to try
- [ ] #7 Existing configs behave as before
- [ ] #8 Tests cover matching with a known, unknown and different source app
- [ ] #9 The README explains the option and its limits
<!-- AC:END -->
