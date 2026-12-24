---
id: TASK-7
title: Remove tracking parameters from links before opening
status: To Do
assignee: []
created_date: '2026-12-24T12:29:46Z'
labels: []
dependencies: []
references:
  - https://sindresorhus.com/velja
priority: medium
type: feature
ordinal: 7000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Links from newsletters and social apps carry parameters such as utm_source and fbclid that identify where a click came from and clutter copied addresses. Every link already passes through browser-router, so it can remove them in one place for all browsers. Velja does this for macOS. So far browser-router has always opened the original link unchanged, so this has to be opt-in, and removing the wrong parameter can break signed or redirect links.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 An opt-in setting removes known tracking parameters, including utm_*, fbclid and gclid, and is off by default
- [ ] #2 Users can add parameters to remove and exclude sites in the config
- [ ] #3 All other parts of the link stay exactly as they were, including parameter order, encoding and fragment
- [ ] #4 Links with nothing to remove are opened byte for byte unchanged
- [ ] #5 Safe Links and google.com/url redirect links are opened unchanged, including the address inside
- [ ] #6 Rules are matched against the original link, so turning the setting on does not change which rule applies
- [ ] #7 `rules test` shows the link that will be opened when it differs from the original
- [ ] #8 Nothing is sent over the network
- [ ] #9 Tests cover removal, exclusions, repeated and encoded parameters, and redirect links
- [ ] #10 The README documents the setting and its limits
<!-- AC:END -->
