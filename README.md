# gitscope

A fast, keyboard-driven terminal dashboard for inspecting Git repositories. Built with Go, [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles), and [Lip Gloss](https://github.com/charmbracelet/lipgloss).

Designed to sit comfortably in a tmux pane — works cleanly from 80×24 up to ultrawide terminals, with calm dark (`slate`) and light (`paper`) themes.

## Install

```bash
go install github.com/ziaulhasanhamim/gitscope/cmd/gitscope@latest
```

Or build from source:

```bash
git clone https://github.com/ziaulhasanhamim/gitscope.git
cd gitscope
go build ./cmd/gitscope
```

## Views

| Key | View | What it shows |
| --- | --- | --- |
| `1` | **Overview** | KPI cards (commits, contributors, tracked files, 30d churn, active streak), 30-day Unicode sparkline, day-of-week chart, top contributors, and working tree status. |
| `2` | **Commits** | Scrollable log with ref decorations, live fuzzy filter (`/`), and an async split preview pane with metadata, stat summary, and diff excerpt. Press `Enter` to open the full commit diff. |
| `3` | **Diff** | File list sidebar (`M`/`A`/`D`/`R`/`?` badges and line stats) paired with a scrollable unified diff viewport. Press `Tab` to switch panes, `s` to toggle staged vs unstaged, or `w` to return from a commit diff to the working tree. |
| `4` | **Hotspots** | Files ranked by `churn × commit frequency` with heat bars, last-touched age, and fuzzy filtering (`/`). |
| `5` | **Branches** | Local branches, remotes, ahead/behind counts relative to `HEAD`, latest commit metadata, and tags. |

Press `t` to switch between `slate` (dark) and `paper` (light), `r` to refresh, `?` for the keybinding modal, and `q` to quit.

## CLI Usage

```bash
gitscope                        # open interactive TUI in current repo
gitscope --repo ../my-project   # inspect another repository
gitscope --theme paper          # start in light mode
gitscope --limit 500            # analyze up to 500 commits (default: 200)
gitscope --summary              # print static dashboard summary and exit
gitscope --json                 # emit structured analytics JSON and exit
gitscope --version              # print version
```

### Sample `--summary` Output

Captured from running `gitscope --summary --repo .` against this repository:

```text
gitscope · gitscope  (branch: main)
────────────────────────────────────────────────────────────────────────

  Commits:       2          Contributors: 1
  Tracked Files: 18         Branches/Tags: 1 local, 0 remote, 0 tags
  Churn (30d):   +4,491 / -3 (2 commits)   Streak: 1d
  Working Tree:  clean

30-Day Activity
  ·····························█  (-30d → today)

Day of Week
  Mon  ··················  0
  Tue  ██████████████████  2
  Wed  ··················  0
  Thu  ··················  0
  Fri  ··················  0
  Sat  ··················  0
  Sun  ··················  0

Top Contributors
  Ziaul Hasan Hamim  ▓▓▓▓▓▓▓▓▓▓▓▓    2 ( 100%)  +4.5k/-3

Top Hotspots (churn × commits)
  internal/ui/views.go                score  2,318  (2 commits, 1,159 churn)
  internal/ui/model.go                score    846  (1 commit, 846 churn)
  internal/git/parsers.go             score    423  (1 commit, 423 churn)
  internal/analytics/analytics.go     score    409  (1 commit, 409 churn)
  internal/git/runner.go              score    309  (1 commit, 309 churn)
```

## Architecture

- `cmd/gitscope/` — CLI flag parsing, `--summary` / `--json` output, and TUI bootstrap.
- `internal/git/` — read-only `exec.CommandContext("git", ...)` runner (no shell invocation, safe separators, empty-repo and non-repo handling) plus structured parsers for status, log, numstat, diffs, branches, and tags.
- `internal/analytics/` — derived KPIs, 30-day sparklines, day-of-week distribution, contributor rollup, hotspot scoring, active streak calculation, and fuzzy matching.
- `internal/ui/` — Slate and Paper themes, keybindings, unified diff tinting, responsive Bubble Tea model with async diff loading, and static summary renderer.

## Development

```bash
go vet ./...
go test -race ./...
go build ./cmd/gitscope
```

## License

MIT — see [LICENSE](LICENSE).
