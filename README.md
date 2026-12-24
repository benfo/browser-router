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

Works with Chrome, Edge, Brave, Vivaldi and Firefox, including per-user and Microsoft Store installs on Windows. Other browsers can be added in the config file.

| | Manage rules | Use as default browser |
|---|---|---|
| Windows | Yes | Yes |
| Linux | Yes | Yes, through `xdg-mime` |
| macOS | Yes | Not yet |

## Install

Windows:

```powershell
irm https://raw.githubusercontent.com/benfo/browser-router/main/install.ps1 | iex
```

This installs to `%LOCALAPPDATA%\Programs\browser-router` and adds it to your PATH. Run it again to update.

macOS and Linux, with Go 1.26 or later:

```sh
go install github.com/benfo/browser-router@latest
```

Or download an archive from [Releases](https://github.com/benfo/browser-router/releases).

## Set up

```sh
browser-router browsers detect --add all   # add installed browsers
browser-router register                    # register as a browser
browser-router doctor                      # check that everything works
```

On Windows, `register` opens Settings > Default Apps. Choose "Browser Router" there.

## Add and change rules

Run `browser-router ui` and paste a link. You see where it opens now, and why.

| Key | |
|---|---|
| `←` `→` | Match more or less of the link |
| `↑` `↓` or a number | Choose where it opens |
| `Enter` | Save |
| `e` | Type the pattern by hand |
| `Esc` | Close without saving |

New rules are placed where they will run, above any broader rule that would catch the link first. You are warned if a rule would never run.

- **Rules** lists your rules. `a` adds one, `e` edits, `d` deletes, and `J`/`K` move a rule down or up. The last row is the default browser.
- **Activity** shows links as they are opened while the UI is running. `Enter` turns one into a rule. Links are not saved to disk. `browser-router monitor` opens this tab directly.
- **Browsers** shows installed browsers and their profiles. `Enter` sets the default, or adds a browser that isn't in the config.

### From the command line

```sh
browser-router rules add --match "*.google.com" --browser chrome --profile "Work"
browser-router rules add --match "github.com/myorg" --browser firefox --position 1
browser-router rules list
browser-router rules test https://mail.google.com
browser-router rules remove 1
browser-router browsers set-default edge
```

`rules add` puts the rule last unless you give a `--position`.

## Patterns

| Pattern | Matches |
|---|---|
| `example.com` | That host only |
| `*.example.com` | `example.com` and all its subdomains |
| `example.com/team` | That path and everything below it, but not `/team2` |
| `localhost:3000` | That host and port |
| `regex:^https://.*\.dev/` | The full URL, as a [Go regular expression](https://pkg.go.dev/regexp/syntax) |

Rules are checked from top to bottom, and the first match wins. Anything else opens in the default browser. Hosts ignore case, paths don't.

## Config

`browser-router config edit` opens the config file, and `config path` prints where it is.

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

- `profile` is the name shown in the browser, or the profile's folder name. `browser-router browsers profiles <browser>` lists both.
- If a known browser isn't at the configured path, its installed location is used instead.
- Saving from the UI or the command line removes comments from the file.

## Troubleshooting

`browser-router doctor` checks the registration, config, browsers, rules and profiles. On Windows it also checks that links are opened by the same version you are running (`browser-router --version`).

If the config can't be read or a browser won't start, the link opens in the default browser, or any installed one. The reason is written to `browser-router.log` next to the config file, without the link.

`browser-router unregister` removes the registration.

## Development

```sh
go run . ui      # run without installing (uses your real config)
go test ./...
```

On Windows there are two programs, built from the same code:

- `browser-router.exe` is the command you type.
- `browser-router-open.exe` is what Windows runs when a link is clicked. It is separate so that no console window flashes up.

```powershell
.\build.ps1           # build both into dist\
.\build.ps1 install   # build, then update the installed copy
```

To release, push a version tag. GitHub Actions builds and publishes it, and the tag becomes the version number.

```sh
git tag vX.Y.Z && git push origin vX.Y.Z
```

## Roadmap

- [ ] `browser-router update` to install new versions, and checksum checks in `install.ps1`.
- [ ] Keep comments when saving the config file.
- [ ] Config path override, so the config can live in a synced folder.
- [ ] Use as the default browser on macOS.
- [ ] Graphical UI for people who don't use a terminal.
- [ ] System tray icon.
