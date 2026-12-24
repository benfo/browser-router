# browser-router

Set it as your default browser and it opens each URL in the browser/profile you choose by rule.

## Install

Windows:

```powershell
irm https://raw.githubusercontent.com/benfo/browser-router/main/install.ps1 | iex
```

macOS / Linux:

```sh
go install github.com/benfo/browser-router@latest
```

Or grab an archive from [Releases](https://github.com/benfo/browser-router/releases).

## Setup

```sh
browser-router browsers detect --add all   # add installed browsers
browser-router register                    # make it the default browser
```

On Windows, then pick "Browser Router" in Settings > Default Apps.

## Rules

```sh
browser-router rules add --match "*.google.com" --browser chrome
browser-router rules add --match "outlook.com" --browser chrome --profile "Work"
browser-router rules add --match "github.com/myorg" --browser firefox
browser-router rules add --match "regex:github\.com/myorg" --browser firefox
browser-router rules list
browser-router rules test https://mail.google.com
```

`*.google.com` also covers `google.com`, and `github.com/myorg` covers everything below that path. `--profile` takes the profile's display name or its folder name (`browsers profiles <browser>` lists both).

Or run `browser-router ui` and paste a link. It shows where the link opens now and why. Use `←`/`→` to choose how much of the link to match, press a number to choose the browser, then Enter to save. New rules go where they will run, and nothing you open is saved to disk. The Activity tab shows links as they're opened, and Enter turns one into a rule.

Rules are checked top to bottom, and the first match wins. Anything that doesn't match opens in the default browser (`browsers set-default`).

`browser-router doctor` checks the registration, config, browsers and rules for problems, and whether links use the same version (`browser-router --version`). `browser-router config edit` opens the config file.

If the config can't be read or a browser won't start, the link opens in the default browser or any installed one, and the reason is written to `browser-router.log` next to the config file.

## Build

On Windows, `.\build.ps1` builds both binaries into `dist\`, and `.\build.ps1 install` also updates the installed copy: `browser-router.exe` is the CLI, `browser-router-open.exe` is what Windows runs when a link is clicked.

## Release

```sh
git tag v0.1.0 && git push origin v0.1.0
```

## Roadmap

- [ ] Config path override (`BROWSER_ROUTER_CONFIG` or `config path --set`) so the config can live in a synced folder.
- [ ] Graphical UI for rule management, for people who don't use a terminal.
- [ ] System tray icon.
