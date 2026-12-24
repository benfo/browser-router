---
id: TASK-3
title: Match rules against the real address inside redirect links
status: Done
assignee:
  - '@claude'
created_date: '2026-12-24T07:30:27Z'
updated_date: '2026-12-24T07:37:23Z'
labels: []
dependencies: []
priority: high
type: feature
ordinal: 3000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Links from Outlook, Teams and Google often arrive wrapped, for example https://REGION.safelinks.protection.outlook.com/?url=... A rule for github.com/myorg never sees the real address, so the link goes to the default browser and the rule looks broken. Agreed limits: the inner address is used only to choose the browser, and the original link is what opens, so Safe Links scanning still happens. Only wrappers that carry the address in the link itself are in scope; short links such as bit.ly would need a network request, which the link handler must not make.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A Microsoft Safe Links or Google redirect (google.com/url) link is routed by the rules that match its inner address
- [x] #2 The browser is given the original link, unchanged
- [x] #3 A wrapper with a missing, malformed or non-http(s) inner address is routed by its own address, as today
- [x] #4 Other links that happen to have a url parameter are routed by their own address
- [x] #5 `rules test` and the UI show the inner address when it was used to choose the browser
- [x] #6 The link handler makes no network requests
- [x] #7 Tests cover each supported wrapper, nested wrappers and malformed inner addresses
- [x] #8 The README explains which redirect links are recognised
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. router.go: recognise Safe Links (Outlook, US government, Teams) and google.com/url by host, and list the addresses in a link from innermost to outermost, with a nesting limit
2. Match rules on the inner address first. If none matches, try the wrapper itself, so existing rules for the wrapper keep working
3. Report the address used in `rules test` and in the Activity event
4. UI: slide along the inner address, but check where the link goes using the original
5. Tests and README
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
If no rule matches the inner address, rules for the wrapper itself still apply, so existing rules such as *.outlook.com keep working. US government and Teams Safe Links are recognised too. At most 5 nested redirects are followed.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Rules now match the address inside Safe Links and google.com/url links, while the original link is what opens. `rules test` shows the inner address, and the Activity tab and rule editor use it. Verified with go vet and the tests for both builds, and by running `rules test` on wrapped and ordinary links.
<!-- SECTION:FINAL_SUMMARY:END -->
