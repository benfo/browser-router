---
id: TASK-6
title: Ask where to open a link with a popup picker
status: To Do
assignee: []
created_date: '2026-12-24T12:29:39Z'
labels: []
dependencies: []
references:
  - https://github.com/aloneguid/bt
priority: medium
type: feature
ordinal: 6000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Rules cannot cover one-off exceptions, such as opening a single link in another profile, and links that match no rule always go to the default browser. Today the only way around this is to copy the link or change a rule. Similar tools (Browser Tamer, Choosy, Browserosaurus) show a small popup for these cases. The handler is a separate program without a console, so the terminal UI cannot simply be reused, and the popup sits in the path of a click, so it must appear quickly. Windows comes first; other systems can follow separately.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 On Windows, holding a documented modifier key while opening a link shows the picker, whatever the rules say
- [ ] #2 An opt-in setting shows the picker for links that match no rule
- [ ] #3 The picker shows the link and lists the configured browsers with their profiles
- [ ] #4 A choice can be made with the keyboard alone or with the mouse
- [ ] #5 The picker opens in front of other windows with keyboard focus, on the monitor in use
- [ ] #6 Cancelling the picker opens nothing
- [ ] #7 If the picker cannot be shown, the link opens as it would without it and the reason is logged
- [ ] #8 When a private rule matches the link, the picker preselects private and shows that it is on
- [ ] #9 Without the setting or the modifier key, links open as before with no noticeable delay
- [ ] #10 Tests cover when the picker is shown, cancelling, and the fallback when it fails
- [ ] #11 The README documents the picker, the modifier key and the setting
<!-- AC:END -->
