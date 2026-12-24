---
id: TASK-7
title: Remove tracking parameters from links before opening
status: Done
assignee:
  - '@claude'
created_date: '2026-12-24T12:29:46Z'
updated_date: '2026-12-24T14:21:50Z'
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
- [x] #1 An opt-in setting removes known tracking parameters, including utm_*, fbclid and gclid, and is off by default
- [x] #2 Users can add parameters to remove and exclude sites in the config
- [x] #3 All other parts of the link stay exactly as they were, including parameter order, encoding and fragment
- [x] #4 Links with nothing to remove are opened byte for byte unchanged
- [x] #5 Safe Links and google.com/url redirect links are opened unchanged, including the address inside
- [x] #6 Rules are matched against the original link, so turning the setting on does not change which rule applies
- [x] #7 `rules test` shows the link that will be opened when it differs from the original
- [x] #8 Nothing is sent over the network
- [x] #9 Tests cover removal, exclusions, repeated and encoded parameters, and redirect links
- [x] #10 The README documents the setting and its limits
- [x] #11 The UI can turn removal on and off, and add, edit and delete extra parameters and excluded sites, rejecting invalid entries
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add an optional tracking section to the config: remove (bool, off by default), params (extra names, a trailing * matches a prefix) and except (sites, using the same patterns as rules). Omit it from the saved file when unused.
2. Add tracking.go, shared with the handler build. Edit the query as text instead of re-encoding it, so order, encoding, repeats and the fragment survive. Compare decoded names, ignoring case. Leave a parameter alone if its name can't be decoded or it contains a raw semicolon.
3. Built-in names: utm_*, fbclid, gclid, gclsrc, dclid, gbraid, wbraid, msclkid, twclid, ttclid, yclid, igshid, mc_cid, mc_eid, _hsenc, _hsmi. Leave out mkt_tok, as unsubscribe pages can need it.
4. Split the redirect link check out of unwrapRedirect, so Safe Links and google.com/url links are left unchanged even when the address inside can't be read.
5. In openWithFallback, choose the rule from the original link and pass the cleaned link to every browser start, including fallbacks. Links open unchanged when the config can't be loaded. The Activity tab keeps showing the original link.
6. Show an Opens line in rules test when the link differs.
7. Report invalid params and except entries in doctor. The handler ignores them.
8. Test removal, exclusions, repeated and encoded parameters, fragments, unchanged links, redirect links, rule choice, fallbacks, rules test output and config round trip.
9. Document the setting and its limits in the README, including that signed links may need an exception.
10. Run go vet and go test, with and without the handler tag.

11. Add a Settings tab to the UI (ui_settings.go) with one row for the switch and one per entry, so patterns containing commas or spaces stay intact. Save through the existing change() so edits made elsewhere aren't overwritten.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
go vet and go test pass with and without the handler tag on Windows. rules test and doctor were also run from a build against a temporary config. The new code only edits text and makes no network calls.

Added the Settings tab. UI tests cover switching, adding, pasting, editing, deleting, invalid and duplicate entries, and changes made elsewhere. go vet and go test pass with and without the handler tag.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added an opt-in tracking section to the config (remove, params, except) that cuts known tracking parameters from links before they open, including in fallback browsers. It can be edited on a new Settings tab in the UI. Rules and the Activity tab still use the original link. Redirect links are left unchanged. rules test shows the link that opens when it differs, and doctor reports invalid entries. Known limit, noted in the README: signed links can break if any parameter is removed, so those sites need an except entry.
<!-- SECTION:FINAL_SUMMARY:END -->
