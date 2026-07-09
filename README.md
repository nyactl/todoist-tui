# todoist-tui

A lazygit-style terminal UI for [Todoist](https://todoist.com). Three-pane layout,
vim-style navigation, optimistic mutations with an undo window, and a local
SQLite cache shared with [todoist-cli](https://github.com/nyactl/todoist-cli).

> **Unofficial tool** — not affiliated with or endorsed by [Doist](https://doist.com).

## Install

**Via Homebrew:**

```sh
brew install nyactl/tap/todoist-tui
```

**Via Linux package (`.deb` / `.rpm`):**

Download the package for your architecture from the [releases page](https://github.com/nyactl/todoist-tui/releases) and install:

```sh
# Debian / Ubuntu
sudo dpkg -i todoist-tui_0.1.0_linux_amd64.deb

# Fedora / RHEL
sudo rpm -i todoist-tui_0.1.0_linux_amd64.rpm
```

**Via `go install`:**

```sh
go install github.com/nyactl/todoist-tui/cmd/todoist-tui@latest
```

**Verify a release (optional):**

All releases are signed with [cosign](https://github.com/sigstore/cosign) via keyless Sigstore signing. See [RELEASING.md](RELEASING.md#verifying-release-signatures) for the full verification workflow.

## Auth

Authentication is shared with [todoist-cli](https://github.com/nyactl/todoist-cli):

```sh
todoist-cli auth login
```

Get your token from **Todoist → Settings → Integrations → Developer → API token**.

Tokens are stored in the system keychain — never written to disk:

| Platform | Storage |
|----------|---------|
| macOS | Keychain |
| Linux | Secret Service (GNOME Keyring / KWallet) |
| Windows | Credential Manager |

**Headless / WSL / CI** — set `TODOIST_TOKEN` in your environment instead:

```sh
export TODOIST_TOKEN=your_token_here
```

todoist-cli is not required — with `TODOIST_TOKEN` set, the TUI works standalone.
Start it and press `r` to sync.

## Keys

| Key | Action |
|-----|--------|
| `1` / `2` / `3` | Views (Inbox, Today, Overdue) / Projects / Labels |
| `4` | Detail pane |
| `j` / `k` | Move down / up |
| `l` / `enter` | Open task list |
| `h` / `esc` | Back |
| `/` | Filter the active nav section |
| `x` / `space` | Complete task (5s undo window) |
| `d` | Delete task (5s undo window) |
| `u` | Undo |
| `a` | Add task |
| `e` | Edit task content |
| `p` | Cycle priority |
| `t` | Set due date (natural language, empty clears) |
| `r` | Sync |
| `q` | Quit |

Completing and deleting are optimistic: the task disappears immediately, and the
API call fires after a 5-second undo window. Press `u` to take it back — the
action is cancelled before anything leaves your machine. Pending actions are
flushed on quit, so nothing is lost.

## Data

All data is stored in `~/.local/share/todoist-cli/` (XDG-compliant, override with `$XDG_DATA_HOME`):

- `todoist-cli.db` — SQLite cache (tasks, projects, labels, sections)

The cache is shared with todoist-cli: sync from either tool and both see the
same data. The database is a read-through cache — deleting it and pressing `r`
is always safe, nothing is lost.

## Support

[![GitHub Sponsors](https://img.shields.io/github/sponsors/nyactl?style=flat&logo=github&label=Sponsor)](https://github.com/sponsors/nyactl)

If this tool saves you time, consider sponsoring — it helps keep the project maintained.
