<div align="center">
  <img src="docs/assets/logo/bbrew-logo-rounded.png" alt="Bold Brew Logo" width="180" height="180">
  <h1>Bold Brew</h1>
  <p><strong>A modern Terminal UI for Homebrew, Flatpak, and Mac App Store</strong></p>

  ![GitHub release](https://img.shields.io/github/v/release/Valkyrie00/bold-brew)
  ![License](https://img.shields.io/github/license/Valkyrie00/bold-brew)
  ![Build](https://img.shields.io/github/actions/workflow/status/Valkyrie00/bold-brew/release.yml)
  ![Quality](https://github.com/Valkyrie00/bold-brew/workflows/Quality/badge.svg)
  ![Security](https://github.com/Valkyrie00/bold-brew/workflows/Security/badge.svg)
  ![Downloads](https://img.shields.io/github/downloads/Valkyrie00/bold-brew/total)
  ![Homebrew Installs](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fformulae.brew.sh%2Fapi%2Fformula%2Fbbrew.json&query=%24.analytics.install.30d.bbrew&label=homebrew%20installs%20%2830d%29&logo=homebrew&color=FBB040)

  [Website](https://bold-brew.com/) · [Changelog](https://github.com/Valkyrie00/bold-brew/releases) · [Report Bug](https://github.com/Valkyrie00/bold-brew/issues/new?labels=bug) · [Request Feature](https://github.com/Valkyrie00/bold-brew/issues/new?labels=enhancement)

</div>

---

<div align="center">
  <img src="docs/assets/demo.gif" alt="Bold Brew Demo" width="800">
  <p><em>Browse, search, filter, and manage thousands of packages without leaving the terminal</em></p>
</div>

---

## Why Bold Brew?

Homebrew is powerful, but managing hundreds of packages from the command line is tedious. Bold Brew gives you a **visual interface** to browse, search, and manage everything — formulae, casks, Flatpak apps, and Mac App Store apps — from a single keyboard-driven TUI.

- **See everything at a glance** — installed status, outdated packages, download popularity
- **Curate with Brewfiles** — load local or remote Brewfiles for themed package collections
- **Stay secure** — scan packages for CVEs with one keystroke
- **Works with Homebrew 4, 5, and 6** — leverages the latest features automatically

---

<div align="center">

### Official Homebrew TUI for Project Bluefin

Bold Brew is the **official Terminal UI** for managing Homebrew in [**Project Bluefin**](https://projectbluefin.io/) and [**Aurora**](https://getaurora.dev), next-generation Linux desktops serving tens of thousands of users worldwide.

*"This application features full package management for homebrew in a nice nerdy interface"*
— [Bluefin Documentation](https://docs.projectbluefin.io/command-line/)

[![Project Bluefin](https://img.shields.io/badge/Featured_in-Project_Bluefin-0091e2?style=for-the-badge&logo=linux)](https://projectbluefin.io/)
[![Aurora](https://img.shields.io/badge/Featured_in-Aurora-9b59b6?style=for-the-badge&logo=linux)](https://getaurora.dev)
[![Universal Blue](https://img.shields.io/badge/Part_of-Universal_Blue-5865f2?style=for-the-badge)](https://universal-blue.org/)

</div>

---

## Features

### Package Management
Manage **Homebrew formulae**, **casks**, **Flatpak**, and **Mac App Store** apps from one interface. Select packages with `Space` or the select menu (`v`) to act on many at once. The actions menu (`a`) installs, updates, removes, reinstalls, fetches, pins, links, and starts or stops services, with confirmation dialogs and output streamed to the Log panel.

### Discovery and Filtering
Fast search across 15,000+ packages. The filter picker (`f`) stacks installed, outdated, leaves, new (packages added to Homebrew in the last 7 days or since you last opened bbrew, whichever is longer; tagged `[NEW]`; once you open one with `gh`, `gs` or `gf` it shows as `[SEEN]` under the New filter, until a newer version arrives; once you have looked through them, `aw` marks you caught up, so New shows only what arrives later and the panel title says "New ... since 8 Dec", and `aW` forgets the mark), deprecated/disabled, and other OS (packages that only install on another operating system; they are hidden unless installed while `hide_other_os` is on), so outdated + leaves shows just the outdated packages you installed yourself; add formulae or casks on top, and the panel title follows along ("Outdated Cask Leaves"). Jump to a package's dependencies (`gd`) or to what depends on it (`gu`). Sort by name, download popularity, rank, or disk size. See type indicators `[F]` `[C]` `[M]` at a glance.

### Details at a Glance
The Details panel shows much of what `brew info` does, without running it: caveats, license, tap, pinned and keg-only status, install date, runtime, build and optional dependencies, installed packages that require it, conflicts, and aliases. The go menu (`g`) opens a package's homepage, source, or GitHub definition, or shows `brew info`, `log`, `livecheck`, or `cat` in the Log.

### Disk Usage
Disk usage is measured in the background: the Size column shows what each installed package takes, and the Details panel breaks it down into installed files (with old formula versions that `brew cleanup` would free), download cache, and for casks the app data their zap stanza would remove. It needs no extra permissions and never causes a privacy prompt: other apps' containers are always skipped (macOS asks about them even with Full Disk Access), Documents, Safari and other protected folders are read only when the terminal has Full Disk Access, and anything unreadable is reported as partial. Flatpak apps show the size Flatpak reports, their data in
`~/.var/app`, and the runtime they share with other apps; runtimes count once
in the totals.

### Fits Your Terminal
Columns size themselves to the available width. When space runs short, Bold Brew drops the outer borders and trims padding, shortens headings, hides the Details panel (press `Enter` for a popup, or `D` to toggle it), and lets you scroll the Version, Description, Downloads, Rank, and Size columns with `h`/`l` while Type and Name stay put. Background work shows dimmed at the bottom right while it runs, e.g.
`disk 120/458 · lookups 3`: `brew update`, the reload of installed state
(`reload`, or `package lists` during a refresh), Brewfile tap lookups, the
disk usage scan, release date lookups and the check for a newer bbrew.
Status messages appear at the bottom, each for at least three seconds; when several queue up, each shows its place, like `[2/3]`, until the last has had its three seconds. Press `b` to turn the borders off yourself (the choice is saved); the Log
then keeps a line with its title across the top.

### Respects NO_COLOR
Set `NO_COLOR=1` to turn colours off (see [no-color.org](https://no-color.org/)). Installed packages then show in bold, outdated versions underlined, and menu keys as `(g)`. The variable is passed on to `brew`, which also drops its colours.

### Brewfile Workflows
Load Brewfiles from local paths or remote URLs. Batch install/remove entire collections. Export your installed packages to a `~/Brewfile` with one keystroke. Supports `brew`, `cask`, `tap`, `mas`, and `flatpak` entries.

### Security and Health
On-demand **vulnerability scanning** of formulae via `brew vulns` (press `a` then `v`). Deprecated and disabled package warnings with replacement suggestions. Full Homebrew 6.0 compatibility including tap trust and ask mode.

### Release Age
Very new versions get a moment before you install them. For outdated
packages and the selected one, bbrew looks up when the version was published:
for formulae, the time the bottle was published on GHCR; for casks, the
`Last-Modified` date of the download (not every server sends one). A version
younger than `recent_hours` (24 by default) shows in yellow, and one younger
than `fresh_hours` (1) in red. The details panel shows the date, and the download size (the bottle
for your platform, or the cask's `Content-Length`) when it is known. Installing or
updating such a version always asks first, with a warning, and Update all
lists them (or holds them back with `hold_in_update_all`). This gives
vulnerability scanners and reports time to catch up with a release. See
[Settings](#settings).

---

## Installation

### Quick Install (Recommended)

Install Homebrew + Bold Brew with a single command:

```sh
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Valkyrie00/bold-brew/main/install.sh)"
```

### Via Homebrew

```sh
brew install bbrew
```

### Manual Download

Grab the latest binary from the [releases page](https://github.com/Valkyrie00/bold-brew/releases).

---

## Quick Start

```sh
# Browse all packages
bbrew

# Load a Brewfile (local or remote)
bbrew -f ~/Brewfile
bbrew -f https://raw.githubusercontent.com/user/repo/main/Brewfile
```

See the `examples/` directory for ready-to-use Brewfiles (dev tools, AI tools, K8s, etc.).

Inside the TUI, press `?` for every shortcut, `a` for package actions, `g` for the go menu, and `f` for filters.

---

<details>
<summary><strong>Keyboard Shortcuts</strong></summary>

### Navigation

| Key | Action |
|-----|--------|
| `/` | Search packages |
| `Up/Down`, `j/k`, `Ctrl+N/P` | Move down/up |
| `gg`/`G`, `Home/End`, `Alt+<`/`Alt+>` | Go to top/bottom |
| `Left/Right`, `h/l` | Scroll columns when they do not all fit (Type and Name stay) |
| `Ctrl+D/U` | Half page down/up |
| `Ctrl+F/B`, `PgDn/PgUp`, `Ctrl+V`/`Alt+V` | Page down/up |
| `Tab` / `Shift+Tab` | Switch active panel (table, details, log) |
| `Enter` | Show details (as a popup when the panel is hidden) |
| `Space` | Select or unselect the row (marked with a triangle at each end) and move down |
| `Esc` | Back to table; clear the selection, then a `gd`/`gu` filter; quit from the table |
| `?` | Help screen |
| `q` | Quit |
| `Q`, `Ctrl+C` | Quit from anywhere. If a command is still running, press again to stop it; its log is printed after the screen is restored |

### Go Menu (`g`)

| Key | Action |
|-----|--------|
| `gg` | Go to top |
| `gh` | Open the homepage (`brew home`) |
| `gf` | Open the package page on formulae.brew.sh |
| `gs` | Open the source repository (`brew source`, formulae; only offered on Homebrew 7+) |

`gh`, `gf` and `gs` open every selected package when there is a selection
(one `brew home` or `brew source` for all of them), and mark the new ones
seen: under the New filter they show `[SEEN]` (in grey) instead of `[NEW]`,
until a newer version arrives. Marks are forgotten once a package is no
longer new.

| `gI` | Open the formula or cask definition on GitHub (`brew info --github`) |
| `gi` | Show `brew info` in the Log |
| `gd` | Filter to the dependencies, recursively (like `brew deps`); `Esc` clears |
| `gu` | Filter to the packages that depend on it (like `brew uses`); `Esc` clears |
| `gl` | Show `brew log` in the Log |
| `gL` | Show `brew livecheck` in the Log |
| `gC` | Show `brew cat` (the formula or cask source) in the Log |

### Select Menu (`v`)

Selections apply to the packages shown, so filter or search first to narrow
them. The panel title shows how many are selected.

| Key | Action |
|-----|--------|
| `Space` | Select or unselect the row and move down |
| `va` | Select all shown |
| `vn` | Select none (`Esc` also clears) |
| `vi` | Invert the selection of those shown |
| `vo` | Select outdated shown |
| `vl` | Select leaves shown (installed on request) |
| `vr` | Select recent versions shown |

### Filters and Sorting

| Key | Action |
|-----|--------|
| `f` | Filter picker: combine Installed/Outdated/Leaves/New/Deprecated/Other OS with Formulae/Casks |
| `s` | Cycle sort (Name, Downloads, Rank, Size; plus Brewfile order in Brewfile mode) |

### Actions Menu (`a`)

With packages selected (`Space`, `v`), the actions above the separator work
on the selection, and the menu title shows how many; those below it ignore
the selection. Install, update, remove,
reinstall and fetch run one `brew` command for the formulae and one for the
casks; services and vulnerability scans go one package at a time. Packages
an action does not apply to (casks for pin or link, packages that are not
installed for remove) are listed, with the offer to unselect them and go on.
The selection is cleared when the action succeeds. Actions that do not
apply are dimmed, with the reason: Install when the package is installed,
Update when it is up to date, Pin when it is pinned, Update all when nothing
is outdated, and so on. With a selection, an action is dimmed only when it
applies to none of the selected packages. Choosing a dimmed action shows
the reason and runs nothing. One brew command runs at
a time: while one is running, the others say so and wait for you to try
again. While Homebrew downloads, the status line shows how much has arrived,
e.g. "Fetching 0-ad... 405M".

| Key | Action |
|-----|--------|
| `ai` | Install selected |
| `au` | Update selected |
| `ar` | Remove (uninstall) selected; the dialog's Uninstall button is red |
| `aI` | Reinstall selected |
| `aF` | Fetch (download without installing), after confirming with the download size when it is known |
| `ap` / `aP` | Pin / unpin a formula (pinned formulae are skipped by Update all) |
| `al` / `aL` | Link / unlink a formula |
| `as` / `aS` / `aT` | Start / stop / restart a formula's service (`brew services`) |
| `av` | Vulnerability scan |
| `ac` | Clean up: `brew cleanup --prune=all` for the selected packages, which removes all their downloads (the current version's too) and old versions of installed formulae; the confirmation says how much that frees |
| `ae` | Export to a Brewfile (`~/Brewfile`, see Settings): the selected installed packages, or all installed |
| `aU` | Update all outdated |
| `aC` | Clean up all: choose `brew cleanup` (old versions, and downloads that are out of date or older than `HOMEBREW_CLEANUP_MAX_AGE_DAYS`, 120 by default) or Every download (`brew cleanup --prune=all`) |
| `af` | Refresh now: `brew update` and the package lists (see `refresh` in Settings) |
| `aw` | Caught up on New: from now on, New shows only packages that arrive later (asks first) |
| `aW` | Forget the caught-up mark: New goes back to `window_days` and `since_last_visit` |

### Brewfile Mode

| Key | Action |
|-----|--------|
| `Ctrl+A` | Install all from Brewfile |
| `Ctrl+R` | Remove all from Brewfile |

### View

| Key | Action |
|-----|--------|
| `b` | Toggle borders and save the choice (also hidden automatically on narrow terminals) |
| `D` | Toggle the details panel (also hidden automatically on narrow terminals) |
| `L` | Toggle the Log panel (it reappears when a command writes to it) |
| `Alt+Up` / `Alt+Down` | Grow / shrink the Log |
| `o` | Options: j/k move, h/l change, Enter edits text and numbers, Ctrl+S saves, Esc cancels |

</details>

## Settings

Settings live in `$XDG_CONFIG_HOME/bbrew/config.toml`, or
`~/.config/bbrew/config.toml` when `XDG_CONFIG_HOME` is unset (on macOS too).
Press `o` to edit them in bbrew, or edit the file directly. Missing keys use
the defaults below, and invalid values are replaced when the file is loaded.
With `remember_filter` on, the filter you pick with `f` is saved as `filter`
and `kind`, so bbrew starts with it next time.

```toml
[view]                       # how the main screen starts
sort = "name"                # name | downloads | rank | size
filter = "none"              # none, or installed|outdated|leaves|new|deprecated|other-os joined with +
kind = "all"                 # all | formulae | casks
remember_filter = false      # save filter and kind when the f picker changes them
hide_other_os = true         # hide packages only for another OS (macOS-only casks on Linux)
borders = true               # b toggles them and saves the choice
details = true
log = true
log_height = 5

[startup]
refresh = "homebrew"         # brew update + package lists: homebrew | hours | off
refresh_hours = 24           # with refresh = "hours"; 0 refreshes at every start
check_bbrew_update = true    # look for a newer bbrew
disk_scan = true             # measure disk usage (Size column, details)

[release_age]
mode = "selected"            # look up release dates: selected | outdated | off
casks = true                 # casks: Last-Modified of the download URL
recent_hours = 24            # flag younger versions, warn before upgrading
fresh_hours = 1              # flag younger versions as very fresh
hold_in_update_all = false   # leave recent versions out of Update all

[actions]
confirm = true               # ask before install, update, remove, reinstall
greedy = false               # Update all also upgrades self-updating casks
export_path = "~/Brewfile"   # where `ae` writes the Brewfile

[vulns]
min_severity = "any"         # any | low | medium | high | critical

[new]                        # what the New filter shows
window_days = 7              # packages first seen within this many days
since_last_visit = true      # also everything since bbrew last started, if longer
```

With `refresh = "homebrew"`, bbrew refreshes as often as Homebrew updates
itself: every `HOMEBREW_AUTO_UPDATE_SECS` seconds (24 hours by default), and
never automatically when `HOMEBREW_NO_AUTO_UPDATE` is set. With `"hours"`,
`refresh_hours` sets the interval yourself (`0` refreshes at every start),
and `"off"` refreshes only when you press `af`. Installed packages are read again at every start whatever the
setting. Until a refresh runs, versions of packages you have not installed
can be out of date; the status line says how old the lists are. Downloads
that have not changed on formulae.brew.sh are skipped.

`aw` overrides both `[new]` settings until `aW` clears it. The mark is kept
with the New record in `new-packages.json`, not in `config.toml`.

---

## Screenshots

<div align="center">
  <img src="docs/assets/screenshots/bbrew-search-screenshot.png" alt="Search" width="800">
  <p><em>Fast search across all packages</em></p>

  <img src="docs/assets/screenshots/bbrew-brewfile-screenshot.png" alt="Brewfile Mode" width="800">
  <p><em>Brewfile mode with curated package selection</em></p>
</div>

---

## Compatibility

| Homebrew | Support | Highlights |
|----------|---------|------------|
| 4.x – 5.x | Full | JSON v1 API, standard operations |
| **6.0+** | Full + Enhanced | JSON v2, tap trust, ask mode, `brew vulns` |

| Platform | Support |
|----------|---------|
| macOS (Apple Silicon + Intel) | Full |
| Linux (x86_64 + ARM64) | Full |

---

## Security

- **`brew vulns`** — On-demand CVE scanning for installed packages (press `a` then `v` in the TUI)
- **govulncheck** — Go dependency vulnerability scanning in CI
- **gosec** — Static security analysis in CI
- **Gated releases** — Tests + lint must pass before any release is published

Found a vulnerability? Report it via [GitHub Security Advisories](https://github.com/Valkyrie00/bold-brew/security/advisories).

---

## Contributing

We welcome contributions! See [CONTRIBUTING.md](CONTRIBUTING.md) for setup instructions, project structure, and guidelines.

Quick start:

```sh
git clone https://github.com/Valkyrie00/bold-brew.git && cd bold-brew
make build-local && make test quality-local
```

## Contributors

<a href="https://github.com/Valkyrie00/bold-brew/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=Valkyrie00/bold-brew" />
</a>

## License

MIT — see [LICENSE](LICENSE) for details.

---

<div align="center">
  <sub>Built with care for the Homebrew community</sub>
  <br><br>

  [![GitHub stars](https://img.shields.io/github/stars/Valkyrie00/bold-brew?style=social)](https://github.com/Valkyrie00/bold-brew/stargazers)
  [![GitHub forks](https://img.shields.io/github/forks/Valkyrie00/bold-brew?style=social)](https://github.com/Valkyrie00/bold-brew/network/members)

</div>
