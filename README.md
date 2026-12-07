# portsight

<div align="center"><img src="assets/icon_256.png" width="128" alt="portsight icon"></div>

English | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md)

A cross-platform tool for viewing port occupancy and terminating processes: a single binary, no installation, in both CLI and GUI forms. Reads and kills within its own privileges with zero prompts; only when privileges are insufficient does it ask via the system authorization dialog, elevating on demand. Terminating is graceful first, then forced.

## Features

- **Occupancy view**: `list` shows listening occupancy (port, protocol, process name, PID, user, listen address); `-v` adds path and command line in a wide table; `--connections` includes active connections; `--all` shows every socket state; `--json` outputs structured results.
- **Process drill-down**: `info <port>` shows full process details: path, command line, start time, and parent process, with multiple listen addresses merged per process.
- **Termination**: `kill <port>` first sends a graceful signal (Unix `SIGTERM` / Windows `WM_CLOSE`); after about 3 seconds it force-kills automatically (`SIGKILL` / `taskkill /F /T`), then rechecks the port and reports whether it was released.
- **On-demand elevation**: viewing or killing other users'/system processes prompts the system authorization dialog only when needed (authorized once, reused throughout) — the tool never demands to run as administrator all the time.
- **GUI**: occupancy table + search filter + refresh interval + detail panel + kill confirmation; native look on all three platforms, following system light/dark mode.
- **Multilingual**: Simplified Chinese / Traditional Chinese / English, following the system language automatically.

## Download & Install

Download the single-file executable for your platform (Windows / Linux / macOS, amd64 and arm64) from the **Releases** page of this repository and put it on your `PATH` — no runtime required.

### Build from Source

Requires Go 1.27+ (no cgo, no MinGW/clang needed):

```bash
go build -o portsight .
```

## Usage

### GUI

```bash
portsight          # opens the window with no arguments
portsight gui      # same as above
```

Inside the window: filter by port / process name / PID in the search box; switch occupancy scope (listening / listening+connections / all) and the auto-refresh interval from the dropdowns; click a row to inspect the process; "Kill Process" asks for confirmation first. When entries marked "needs elevation" appear in the list, use "Elevate to View All" to relaunch the whole GUI with administrator privileges.

### CLI — Query

```bash
$ portsight list
PORT   PROTO  PROCESS        PID    USER         LISTEN ADDR
8080   tcp    java.exe       22152  me           0.0.0.0
5432   tcp    postgres       200    SYSTEM       127.0.0.1

$ portsight list 8080          # only the given port(s)
$ portsight list --connections # include active connections (ESTABLISHED, etc.)
$ portsight list --all         # every socket state
$ portsight list -v            # wide table: path and command line included
$ portsight list --json        # structured output for jq

$ portsight info 8080          # drill down: path, command line, start time, parent
```

### CLI — Kill

```bash
$ portsight kill 8080          # interactive mode: lists targets, kills after confirmation
The following processes will be terminated:
  PID 22152  java.exe
Confirm termination? [y/N] y
PID 22152 (java.exe) terminated [graceful]
port 8080 released

$ portsight kill 8080 --dry-run   # preview targets only, no action
$ portsight kill 8080 --yes       # skip confirmation (required in script mode)
```

In script mode (stdin is not a terminal), `kill` without `--yes` refuses immediately and exits non-zero — it never hangs waiting for input.

## Elevation

portsight works with its current privileges and only elevates when it hits processes it cannot read or kill. Authorization happens once and is reused:

| Platform | Authorization | GUI strategy |
| --- | --- | --- |
| Windows | UAC consent prompt | Relaunches itself with administrator privileges; after the relaunch the list, details, and kills are all done locally |
| Linux | `sudo -n` first, otherwise `pkexec` (graphical prompt) | Same as above |
| macOS | System password dialog (osascript) | Same as above |

On the CLI side, the first elevation starts a resident elevated agent (via the system authorization dialog); subsequent views/kills reuse that authorization over local IPC without repeated prompts. The agent dies automatically when its parent exits or after 10 minutes idle. Elevated kills only terminate targets the user confirmed — "this PID, still occupying this port right now"; anything whose occupancy has changed is skipped. Ports are never killed blindly.

## Languages

The UI and CLI output follow the system language automatically. Three locales are supported:

- Simplified Chinese (source language)
- Traditional Chinese (Taiwan terminology)
- English

Detection order: the `PORTSIGHT_LANG` environment variable → system language (Windows reads the user UI language; Unix reads `LANGUAGE`/`LC_ALL`/`LC_MESSAGES`/`LANG`) → English. The language is decided once per process; set `PORTSIGHT_LANG=en` (or `zh-CN` / `zh-TW`) to force one.

## Platform Notes

- **Windows**: release builds target the GUI subsystem (no console window); running CLI subcommands from PowerShell/cmd attaches back to the console automatically.
- **macOS**: GUI is available on Apple Silicon (arm64) only; Intel Macs are CLI-only.
- **Linux arm64** (Raspberry Pi and other SBCs): falls back to CPU software rendering without GL 3.3; override with `GOGUI_RENDERER`.

## Security Design

- System processes (PID ≤ 1 and 4) and portsight's own process are hard-refused for termination; the frontend cannot bypass this.
- Elevation passwords are entered only in the system authentication dialog (UAC / pkexec / osascript), never through the app itself.
- Script mode forbids interactive prompts: no confirmation, no action.
- Entries whose identity is unknown (PID unresolvable) must be identified via elevation and confirmed before they can become targets; "kill PID 0" never appears anywhere.

## More Documentation

- Architecture decisions: `docs/adr/` (tech stack, elevation strategy, termination strategy, GUI framework, platform appearance, multilingual)
- Requirements spec: `docs/specs/` (user stories)
- Glossary: `CONTEXT.md`
