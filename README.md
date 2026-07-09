# todoist-tui

lazygit-style terminal UI for [Todoist](https://todoist.com). Three-pane layout,
vim-style navigation, optimistic mutations with an undo window, and a local
SQLite cache shared with [todoist-cli](https://github.com/nyactl/todoist-cli).

## Install

```sh
brew install nyactl/tap/todoist-tui
```

Or with Go:

```sh
go install github.com/nyactl/todoist-tui/cmd/todoist-tui@latest
```

## Setup

Authentication is shared with todoist-cli:

```sh
todoist-cli auth login
```

Or set `TODOIST_TOKEN` in your environment. Then start the TUI and press `r`
to sync.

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

## License

MIT
