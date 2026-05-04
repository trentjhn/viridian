```
                       )/_
             _.--..---"-,--c_
        \L..'           ._O__)_
,-.     _.+  _  \..--( /           a:f
  `\.-''__.-' \ (     \_
    `'''       `\__   /\
                ')
```
<sub><i>lizard art by Andreas Freise via <a href="https://www.asciiart.eu/animals/reptiles/lizards">asciiart.eu</a></i></sub>

# viridian

Session intelligence TUI for Claude Code. Watches your AI coding sessions in real time — tool calls, token spend, session memory, diffs.

Named after the *Abronia* alligator lizard. Emerald scales, amber eye, deep forest.

```
Claude Code hooks (PreToolUse / Stop / SessionStart)
        ↓
~/.local/share/viridian/session.db  (SQLite)
        ↓
vir watch  →  live panels in split pane
```

## What it does

- **Activity panel** — every tool call as it happens, color-coded by type
- **Stats panel** — tool counts, estimated tokens, cost
- **Memory panel** — what Claude remembered from your last session (injected at session start)
- **Diffs panel** — before/after for every Edit/Write call *(in progress)*
- **Embedded shell** — scrollable PTY pane inside the TUI

## Install

Requires Go 1.26+.

```bash
git clone https://github.com/trentjhn/viridian
cd viridian
go build -o vir .
./vir init          # registers hooks in ~/.claude/settings.json
```

`vir init` installs three hooks into Claude Code:

| Hook | Script | What it does |
|---|---|---|
| `PreToolUse` | `hooks/pre_tool_use.py` | Writes every tool call to SQLite |
| `Stop` | `hooks/stop.py` | Extracts session memory from transcript |
| `SessionStart` | `hooks/session_start.py` | Injects memory as context for the next session |

Hooks require Python 3 and the `sqlite3` stdlib module (included with CPython).

## Usage

```bash
vir watch      # open TUI (animation → main panels)
vir gain       # stats summary for recent sessions
vir session    # info about the current session
vir copy       # copy transcript to clipboard
```

Inside `vir watch`:

| Key | Action |
|---|---|
| `1` / `2` / `3` / `4` | Switch tabs (Activity / Stats / Memory / Diffs) |
| `↑` / `↓` or `j` / `k` | Scroll shell pane |
| `PageUp` / `PageDown` | Scroll shell pane fast |
| `q` / `ctrl+c` | Quit |

## Build phases

- **Phase 0** ✓ — hooks + SQLite pipeline
- **Phase 1** ✓ — animation + TUI shell
- **Phase 2** ✓ — live hook → TUI updates (fsnotify, sub-100ms)
- **Phase 3** — core panels (activity, stats, memory)
- **Phase 4** ✓ — session memory (Stop/SessionStart hooks, Memory panel, `vir init`)
- **Phase 5** — wrapper mode + Glamour formatting fix
- **Phase 6** — multi-tool support (Aider, Gemini CLI, Codex, Goose)

## Stack

Go · [BubbleTea](https://github.com/charmbracelet/bubbletea) · [Lipgloss](https://github.com/charmbracelet/lipgloss) · [Cobra](https://github.com/spf13/cobra) · [modernc sqlite](https://gitlab.com/cznic/sqlite) · Python 3 hooks

## Color palette

```
Background  #0d2a1e   deep forest
Panels      #112920   panel contrast
Primary     #95d5b2   sage mint — labels, active text
Emerald     #52b788   borders
Amber       #f4a261   lizard eye — costs, alerts, accents
Lavender    #c9b1e8   timestamps, secondary info
Text        #e0f2ea   soft mint-white
```
