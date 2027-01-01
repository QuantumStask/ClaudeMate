# ClaudeMate

A terminal tool for [Claude Code](https://code.claude.com) on macOS, Linux, and Windows. It does two things:

- **Cleanup:** moves old session records to a trash folder, by hand or on a schedule, and lets you restore them.
- **Status line:** builds the status line of Claude Code from presets or from parts you choose.

## Install

macOS and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/QuantumStask/ClaudeMate/main/install.sh | sh
```

Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/QuantumStask/ClaudeMate/main/install.ps1 | iex
```

The script downloads the latest release, compares its checksum, and puts the program in `~/.local/bin`, or in `%LOCALAPPDATA%\Programs\ClaudeMate` on Windows. Set `CLAUDEMATE_INSTALL_DIR` to use another folder. Run it again to update.

### Install by hand

Download the archive for your system from the [latest release](https://github.com/QuantumStask/ClaudeMate/releases/latest):

| System | Archive |
|---|---|
| macOS, Apple silicon | `claudemate_macos_arm64.tar.gz` |
| macOS, Intel | `claudemate_macos_amd64.tar.gz` |
| Linux | `claudemate_linux_amd64.tar.gz` or `claudemate_linux_arm64.tar.gz` |
| Windows | `claudemate_windows_amd64.zip` or `claudemate_windows_arm64.zip` |

Unpack it and put `claudemate` in a permanent folder that is on your `PATH`, for example `~/.local/bin`. The schedule and the status line store the full path of the program. If you move it later, open ClaudeMate and press `s` on the Cleanup and Status line screens.

With Go installed, you can build it instead:

```sh
go install github.com/QuantumStask/ClaudeMate/cmd/claudemate@latest
```

The programs are not signed, so the system may warn you the first time. Compare the archive with `checksums.txt` from the same release before you allow it.

- **macOS:** `xattr -d com.apple.quarantine claudemate`, or allow it in System Settings, Privacy & Security.
- **Windows:** choose **More info**, then **Run anyway**.

## Use

| Command | What it does |
|---|---|
| `claudemate` | Opens the interface. Use the keys or click. Press `?` on any screen to see its keys. Most terminals select text while you hold `Shift` or `Option`. |
| `claudemate clean` | Cleans now with the saved rules. The schedule runs this. Add `--dry-run` to only list what would move. |
| `claudemate statusline` | Prints the status line. Claude Code runs this. |

### Cleanup rules

| Rule | Default | Matches |
|---|---|---|
| Older than | on, 14 days | Sessions without changes for that long |
| Empty sessions | on | Sessions in which nobody wrote anything |
| Missing projects | off | Sessions whose project folder no longer exists. A disconnected drive looks the same. |
| Debug and snapshot files | on | Files in `debug`, `shell-snapshots`, and `paste-cache` older than the number of days above |

The schedule is off until you turn it on. It then runs daily at 12:00, and you can change the time or choose a weekday. It uses launchd on macOS, a systemd user timer or cron on Linux, and Task Scheduler on Windows.

ClaudeMate never cleans:

- sessions that are open, or that changed in the last 24 hours;
- project memory, settings, plugins, or anything else that is not listed above.

If it cannot tell which sessions are open, it stops and cleans nothing.

Claude Code also deletes sessions by itself, after 30 days by default. That is separate from ClaudeMate, does not use its trash, and is controlled by `cleanupPeriodDays` in the settings of Claude Code.

### Restore a session

Cleaned sessions stay in the trash for 7 days by default (**Keep in trash** on the Cleanup screen), then the next cleanup deletes them for good. Open **Trash**, select an entry, and press `enter` to put it back. You cannot resume a session while it is in the trash. A restored session is left alone for 24 hours, and its age counts from the restore. After that, the rules for empty sessions and missing projects can match it again.

### Status line

Choose a preset (Minimal, Developer, Usage, or Full), or turn parts on and off, reorder them, and change their color and line. Press `b` to show a percentage as a bar or as text, and `i` to switch the icons: plain symbols, [Nerd Font](https://www.nerdfonts.com) icons for terminals with such a font, or none. Press `s` to apply.

```text
◆ Opus │ ⎇ main │ ◔ ctx ████░░░░░░ 42% │ $1.25
◷ 5h ██████░░░░ 62% 2h10m │ ▦ 7d ██░░░░░░░░ 18% 4d
```

The limits show how much is used and the time until the reset. With the color `auto`, a percentage is green, yellow from 50%, and red from 80%. Claude Code reports limits only for paid plans, after the first answer of a session.

ClaudeMate changes only `statusLine` in your Claude Code `settings.json`, and remembers the old value. Press `u` to bring it back.

## Files

ClaudeMate keeps its settings, trash, and backup of your status line in `~/.claudemate`. Set `CLAUDEMATE_HOME` to use another folder. Older versions may refuse settings saved by a newer one. It reads Claude Code data from `~/.claude`, or from `CLAUDE_CONFIG_DIR` when that is set.

## Uninstall

1. On the **Cleanup** screen, turn the schedule off and press `s`.
2. On the **Status line** screen, press `u`.
3. Restore what you still need from the trash, then delete `~/.claudemate` and the program.

## License

[MIT](LICENSE)
