# Knapsack

A small, cross-platform command-line addon manager for World of Warcraft.

Knapsack installs, updates and removes addons for each of your game clients
(Retail, Classic, Classic Era, Anniversary, Forever) from GitHub releases,
CurseForge and Wago Addons. It aims for simplicity and refinement over
features: it checks that a release is really built for your client before
installing it, only ever deletes folders it installed, and rolls back an
install that fails halfway.

## Install

Download the archive for your system from the
[latest release](https://github.com/austinrr/knapsack/releases/latest),
extract it, and put `knapsack` (`knapsack.exe` on Windows) somewhere on your
`PATH`. Builds are for Linux, Windows and macOS, on amd64 and arm64.
`checksums.txt` has each archive's SHA-256.

With Go 1.26 or newer, you can build it instead:

```sh
go install github.com/austinrr/knapsack/cmd/knapsack@latest
```

Check it works with `knapsack version`.

### Updating Knapsack

`knapsack self-update` replaces Knapsack with the newest release, after
checking the download's SHA-256. Once a day, any command run in a terminal
checks for a newer release and says so on stderr; `knapsack version`
checks every time. Set `KNAPSACK_NO_UPDATE_NOTIFIER=1` to turn the check
off. If you installed with `go install`, run it again with `@latest`
instead.

## Getting started

Let Knapsack find the game and make a profile for each client it has
(`retail`, `forever`, …):

```sh
knapsack profiles create --auto
```

It looks where the game is usually installed: `Program Files (x86)` and the
like on every Windows drive, `/Applications` on macOS, and Wine, Lutris,
Faugus, Bottles and Steam prefixes on Linux. If it isn't found, pass the
`World of Warcraft` folder with `--path`, or make each profile yourself.

Or make a profile for each game client yourself, pointing at its client folder
(`_retail_`, `_forever_`, …) or the `Interface\AddOns` folder in it. The
flavor is worked out from the client folder, the profile is named after
it, and the first profile becomes the current one. Quote the path: it
usually has spaces in it.

```powershell
knapsack profiles create --path "C:\Program Files (x86)\World of Warcraft\_retail_"
knapsack profiles create --path "C:\Program Files (x86)\World of Warcraft\_forever_"
knapsack profiles use forever    # switch between them
```

On macOS the game is usually in `/Applications/World of Warcraft`; on
Linux, inside the Wine prefix your launcher made, such as
`"$HOME/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft"`.

A second profile for the same client, such as a test copy of the game,
needs its own name: `knapsack profiles create forever-test --path …`.

Then add addons by ref or GitHub URL:

```sh
knapsack add github:austinrr/baganator-mirror
knapsack add https://github.com/austinrr/syndicator-mirror -p retail
```

And keep them up to date:

```sh
knapsack list            # each addon, and whether it's up to date
knapsack check           # what update would do; exits 1 if anything is pending
knapsack update          # upgrade outdated addons, install missing ones
knapsack update -A       # every profile
```

If the AddOns folder already has addons, Knapsack leaves them alone:
`list` says how many folders it doesn't manage, and `list --unmanaged` shows
them. To have Knapsack take one over, `add` it with `--force`, which
replaces the folder with the release.

`update` makes a profile match its config, so on a new machine,
`profiles create` plus `update` reinstalls everything. Releases are
compared by checksum, not version number.

Or do all of this interactively with `knapsack tui` (see
[Interactive interface](#interactive-interface)).

## Commands

| Command | What it does |
|---|---|
| `add <ref\|url>...` | Add addons to the profile and install them |
| `remove <addon>...` (`rm`) | Uninstall addons, deleting only the folders Knapsack installed |
| `update [addon...]` | Upgrade outdated addons, and install any in config that aren't installed; `--prune` also removes addons no longer in config |
| `check [addon...]` | Show what `update` would do, without changing anything |
| `list` (`ls`) | List the profile's addons by title, with whether each is up to date and its source. `--no-check` skips the network; `--unmanaged` also lists folders Knapsack didn't install |
| `info <addon>` | Show one addon's version, folders, install time and TOC details |
| `profiles create [name] --path <AddOns>`, `--auto` | Create a profile, named after its flavor unless you name it, or one per client `--auto` finds |
| `profiles list`, `set`, `edit`, `use`, `current`, `delete` | List profiles, change one's folder or flavor (or its addons too, in your editor), and switch between them; `-p` and `-A` scope other commands to one profile or all, like kubectl namespaces |
| `config view`, `set`, `edit` | Print config.toml, API keys redacted; change a setting (`config set auto_check 1h` has the TUI check for updates hourly); or edit it in your editor |
| `sources list`, `set-api`, `set-key`, `unset-key` | List addon sources, choose whether each is read from its official API or website, and manage API keys, for every profile |
| `version` | Print Knapsack's version, and say if there's a newer one |
| `self-update` | Update Knapsack to the newest release |
| `tui` | Browse and manage addons, profiles and sources interactively, in the terminal |

An addon can be named by its ref (`github:austinrr/baganator-mirror`,
`curseforge:<id>`, `wago:<id>`), its GitHub, curseforge.com or
addons.wago.io link, or its short name (`baganator-mirror`) when only one addon matches.
`knapsack <command> --help` shows every flag.

### Common flags

| Flag | Meaning |
|---|---|
| `-p, --profile <name>` | Act on this profile instead of the current one (or `$KNAPSACK_PROFILE`) |
| `-A, --all-profiles` | Act on every profile (`update`, `check`, `list`) |
| `-o, --output <format>` | `json`, or `wide`: the full ref as the source in `list` and `check`, the full AddOns path in `profiles list` |
| `--force` | Replace folders in AddOns that no addon owns (`add`, `update`) |
| `-v, --verbose` | Show each step and the underlying cause of errors |
| `--config <file>` | Use another config file |

Exit codes: `0` success, `1` from `check` when changes are pending, `2` on
any error.

### Sources and API keys

`knapsack sources list` shows where addons come from and whether each is ready.
GitHub allows 60 anonymous API requests an hour. Knapsack uses a token
from `GITHUB_TOKEN`, `GH_TOKEN` or the [GitHub CLI](https://cli.github.com/)
(`gh auth login`) when there is one, which raises that to 5,000. It never
stores the token.

The token also reaches private repositories it can read: on a machine
logged in with `gh`, paste a private repo's link like any other.

```sh
knapsack add https://github.com/you/private-addon
```

CurseForge and Wago Addons are read through their official APIs, which
need an API key, shared by every profile. CurseForge's is on its
[developer console](https://console.curseforge.com), and Wago's on your
[account's API keys page](https://addons.wago.io/account/apikeys):

```sh
knapsack sources set-key wago                   # asks for it
pass show wago | knapsack sources set-key wago  # or pipe it in
knapsack add https://addons.wago.io/addons/plater
knapsack add https://www.curseforge.com/wow/addons/syndicator
```

Without a key, Knapsack can read the source's website instead, as a
browser does:

```sh
knapsack sources set-api wago website
knapsack sources set-api curseforge website
```

A CurseForge link or slug is looked up once, when it's added, on
[CFWidget](https://www.cfwidget.com), since CurseForge's own pages only
answer browsers; config then keeps the project's ID.

A website isn't an API, so it can change under Knapsack. When one answers
in a way Knapsack doesn't understand, the error ends with a `report:` link
that opens a GitHub issue with the details filled in; please send it.

`KNAPSACK_WAGO_API_KEY` and `KNAPSACK_CURSEFORGE_API_KEY` override the
stored keys. Wago publishes no checksums, so `check`, and `list` unless
`--no-check`, download each Wago addon to tell whether it changed.

## Interactive interface

`knapsack tui` opens an interactive interface over the same commands,
laid out like k9s: one table at a time, and single-key actions. It
opens on the current profile, or the one `-p` names, without making it
current, and with no profiles yet, it opens on the profiles view.

```sh
knapsack tui
knapsack tui -p retail
```

The table appears at once, then each addon is checked as `list` checks
it, row by row. Nothing is read in the background after that, so the
TUI never makes a `knapsack update` in another terminal, or a scheduled
one, fail on a profile in use; `c` checks again. Unlike the CLI, which
never prompts, the TUI asks before removing anything, and shows what
`U` will do before doing it.

| View | Keys |
|---|---|
| **Addons** (`1`) | `enter` describe · `u` update · `U` update all, with a plan first · `a` add, by ref or link · `ctrl+d` remove · `space` mark · `o` open the addon's page · `e` edit the profile · `c` check again · `/` filter |
| **Profiles** (`2`) | `enter` use · `n` new, by path · `s` set its path or flavor · `A` find the game · `e` edit · `ctrl+d` delete |
| **Sources** (`3`) | `enter` set the API key · `ctrl+d` remove it · `w` official API or website |

`tab` switches views, `?` shows every key, and `q` or `ctrl+c` quits.
Quitting while something is being installed or removed asks first, then
rolls it back. It needs a terminal; scripts use `list`, `check` and
`update`.

## Where files live

| | Linux | Windows | macOS |
|---|---|---|---|
| Config and state | `~/.config/knapsack` | `%AppData%\knapsack` | `~/Library/Application Support/knapsack` |
| Download cache | `~/.cache/knapsack` | `%LocalAppData%\knapsack` | `~/Library/Caches/knapsack` |

`config.toml` holds your profiles and their addons and is safe to edit by
hand. `state/` records what's installed in each profile. Set `KNAPSACK_HOME`
to keep everything under one folder instead.

## Contributing

See [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md) for branch names, PR titles,
versioning and releases, and [docs/DESIGN.md](docs/DESIGN.md) for the
architecture.

## License

[MIT](LICENSE)
