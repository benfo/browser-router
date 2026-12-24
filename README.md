# browser-router

Set it as your default browser, and each link opens in the browser and profile you choose by rule.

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

Windows (run again to update):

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

## Rules

Run `browser-router ui` and paste a link to see where it opens and why. To change that:

| Key | |
|---|---|
| `←` `→` | Match more or less of the link |
| `↑` `↓` or a number | Choose where it opens |
| `p` | Open in a private window, or not |
| `Enter` | Save |
| `e` | Type the pattern by hand (then `Ctrl+P` is private) |

New rules go above any broader rule that would catch the link first. The Activity tab lists links as they open, and `Enter` turns one into a rule. Links aren't saved to disk.

Or use the command line:

```sh
browser-router rules add --match "*.google.com" --browser chrome --profile "Work"
browser-router rules list
browser-router rules test https://mail.google.com
browser-router rules remove 1
browser-router browsers set-default edge
```

`rules add` puts the rule last unless you give a `--position`.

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

### Redirect links

Some apps wrap links in a redirect. For these, rules are checked against the address inside:

- Microsoft Safe Links, from Outlook and Teams
- `google.com/url`, from Gmail and Google Docs

If no rule matches the address inside, rules for the redirect link itself apply. The original link is what opens, so Safe Links still scans it. Short links such as `bit.ly` aren't followed, as that would need a network request.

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

## Roadmap

- [ ] `browser-router update`, and checksum checks in `install.ps1`
- [ ] Keep comments when saving the config
- [ ] Config path override, for synced folders
- [ ] Default browser support on macOS
- [ ] Graphical UI
- [ ] System tray icon
