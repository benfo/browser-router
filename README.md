# browser-router

Set it as your default browser, and each link opens in the browser, profile or desktop app you choose by rule.

```
 https://github.com/myorg/repo/pull/7
         ━━━━━━━━━━━━━━━━

Now   edge, because of rule #2 github.com
Rule  github.com/myorg  goes in at #2, above github.com

Open in
  1  chrome / Personal
  2  chrome / Work
  3  edge   ← opens here now
▸ 4  firefox / dev

✓ github.com/myorg/website
✗ github.com/torvalds/linux  stays in edge
```

Detects Chrome, Edge, Brave, Vivaldi and Firefox. Works on Windows and Linux. On macOS you can manage rules, but it can't be the default browser yet.

## Install

Windows:

```powershell
irm https://raw.githubusercontent.com/benfo/browser-router/main/install.ps1 | iex
```

macOS and Linux, with Go 1.26 or later:

```sh
go install github.com/benfo/browser-router@latest
```

Or download an archive from [Releases](https://github.com/benfo/browser-router/releases).

Then set it up:

```sh
browser-router browsers detect --add all   # add installed browsers
browser-router register                    # on Windows, then choose it in Default Apps
browser-router doctor                      # check that everything works
```

To update a copy installed with the script or from an archive:

```sh
browser-router update           # install the latest release
browser-router update --check   # only say whether there is a newer one
```

A progress bar shows the download. It is checked against the release's checksums, and the current version is put back if anything fails. A build that is newer than the latest release, or whose version is unknown, is only replaced with `--force`. Copies installed with `go install` are updated by running that command again. Versions up to v0.3.0 don't have `update`, so install again once. Browser Router only looks for updates when you run this command, never when opening a link.

## Rules

Run `browser-router ui` and paste a link to see where it opens and why. To change that:

| Key | |
|---|---|
| `←` `→` | Match more or less of the link |
| `↑` `↓` or a number | Choose where it opens |
| `p` | Open in a private window, or not |
| `Enter` | Save |
| `e` | Type the pattern by hand (then `Ctrl+P` is private) |

New rules go above any broader rule that would catch the link first. The Activity tab lists links as they open, `Enter` turns one into a rule, and `o` opens one again, to try a rule you changed. Links aren't saved to disk.

Or use the command line:

```sh
browser-router rules add --match "*.google.com" --browser chrome --profile "Work"
browser-router rules list
browser-router rules test https://mail.google.com
browser-router rules remove 1
browser-router browsers set-default edge
```

`rules add` puts the rule last unless you give a `--position`. It warns if an earlier rule means the new one never runs, and `rules list` and `doctor` point out such rules too.

### Patterns

| Pattern | Matches |
|---|---|
| `example.com` | That host only |
| `*.example.com` | `example.com` and its subdomains |
| `example.com/team` | That path and everything below it |
| `localhost:3000` | That host and port |
| `regex:^https://.*\.dev/` | The full URL, as a [Go regular expression](https://pkg.go.dev/regexp/syntax) |

The first match wins, and anything else opens in the default browser. Paths are case-sensitive.

### Private windows and extra arguments

```sh
browser-router rules add --match "bank.com" --browser edge --private
browser-router rules add --match "calendar.google.com" --browser chrome --arg "--app={url}"
```

In the config these are `private: true` and `args: ["--app={url}"]`.

- `private` works in Chrome, Edge, Brave, Vivaldi and Firefox. If the browser can't open a private window, the link opens privately in another one, never in a normal window.
- `args` are added to the browser's own `args`. `{url}` is replaced by the link; without it, the link goes at the end. `--app={url}` opens an app window in browsers based on Chromium.

### Desktop apps

On Windows, meeting links can open straight in the app, without leaving a browser tab behind:

```sh
browser-router rules add --match "*.zoom.us" --app zoom
browser-router rules add --match "teams.microsoft.com" --app teams --browser edge --profile "Work"
```

In the config this is `app: zoom`. In the UI, press `Enter` on an app in the Browsers tab, or choose it in any rule.

| App | Links it opens |
|---|---|
| `zoom` | `zoom.us/j/...`, and webinar links `zoom.us/w/...` that include your `tk` token, on any `zoom.us` subdomain |
| `teams` | `/l/meetup-join/...` and `/meet/...` on `teams.microsoft.com` and `teams.cloud.microsoft` |

The meeting password and webinar token are passed on. Other links on these sites, such as account pages, open in the rule's `browser` and `profile`, or in the default browser if it has none. So does a meeting link if the app isn't installed or won't start, and `doctor` warns when an app is missing. `private` and `args` only apply to the browser.

Only these apps can be started, and only by a rule that names them. A meeting link inside a redirect link opens directly in the app, so Safe Links doesn't scan it. Meetings on `teams.live.com` open in a browser.

### Redirect links

Some apps wrap links in a redirect. For these, rules are checked against the address inside:

- Microsoft Safe Links, from Outlook and Teams
- `google.com/url`, from Gmail and Google Docs

If no rule matches the address inside, rules for the redirect link itself apply. Unless a desktop app opens it, the original link is what opens, so Safe Links still scans it. Short links such as `bit.ly` aren't followed, as that would need a network request.

### Tracking parameters

Links from newsletters and social apps often carry parameters such as `utm_source` and `fbclid` that say where a click came from. To remove them before a link opens, turn that on in the Settings tab of `browser-router ui`, or add this to the config:

```yaml
tracking:
  remove: true
  params: [ref, "campaign_*"]  # optional, more parameters to remove
  except: ["*.example.com"]    # optional, sites to leave alone
```

This removes `utm_*` and the click IDs added by Facebook, Instagram, Google, Microsoft, X, TikTok, Yandex, Mailchimp and HubSpot. The rest of the link stays exactly as it was. In `params`, a `*` at the end matches any ending, and case doesn't matter. `except` takes the same patterns as rules.

- Rules are checked against the original link, and the Activity tab shows the original too.
- Redirect links, such as Safe Links, open unchanged, so parameters inside them stay.
- Signed links can stop working if any parameter is removed. Add those sites to `except`.

`rules test` shows the link that will open if it differs. Nothing is sent over the network.

## Config

`browser-router config edit` opens the file.

```yaml
default:
  browser: chrome
  profile: Personal
rules:
  - match: github.com/myorg
    browser: firefox
    profile: dev
    description: Work repositories
browsers:
  firefox:
    windows: C:\Program Files\Mozilla Firefox\firefox.exe
    darwin: /Applications/Firefox.app/Contents/MacOS/firefox
    linux: firefox
    args: []
```

`profile` is the name shown in the browser or its folder name. Known browsers are found even if the path is wrong. Saving from the UI or command line removes comments.

If the config can't be read or a browser won't start, the link opens in the default browser or any installed one, and the reason goes in `browser-router.log` next to the config.

## Development

```sh
go run . ui      # uses your real config
go test ./...
```

On Windows, `.\build.ps1` builds into `dist\`, and `.\build.ps1 install` also updates the installed copy. There are two programs: `browser-router.exe` is the command, and `browser-router-open.exe` opens links without flashing a console window.

Pushing a version tag publishes a release:

```sh
git tag vX.Y.Z && git push origin vX.Y.Z
```

Keep backticks and other special characters out of file names, including Backlog task titles, which become file names. Go refuses to package them, which breaks `go install` for that release.

## Roadmap

- [ ] Popup to choose where a link opens
- [ ] Rules based on the app a link came from
- [ ] Keep comments when saving the config
- [ ] Config path override, for synced folders
- [ ] Default browser support on macOS
- [ ] Graphical UI
- [ ] System tray icon
