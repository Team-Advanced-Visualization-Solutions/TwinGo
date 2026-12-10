# TwinGo

TwinGo (`twg`) is a two-panel terminal file manager written in Go, inspired by
classic Norton Commander and Midnight Commander, built on the Charmbracelet
stack (Bubble Tea v2, Bubbles v2, Lipgloss v2).

<img width="943" height="439" alt="image" src="https://github.com/user-attachments/assets/654519da-8616-45ae-a8ad-2155b53fa809" />

## Features

- **Two independent panels** with cursor, multi-select, and active-panel
  highlighting; directories are always listed above files, with a `..` entry
  for going up one level.
- **Archive VFS** — `.zip`, `.tar`, `.tar.gz`, and `.tgz` archives open as
  ordinary directories (`Enter`); files inside can be viewed (`F3`) and copied
  out to the other panel (`F5`) with automatic extraction.
- **Built-in viewer** (`F3`) with scrolling, a soft-wrap toggle (`w`), and
  Markdown rendering for `.md`/`.markdown` files with a toggle between
  rendered markup and raw text (`m`).
- **Built-in editor** (`F4`) with line numbers, dirty/saved status, in-editor
  text search (`Ctrl+F`), saving (`Ctrl+S`), and launching the external
  `$EDITOR` (`Shift+F4`).
- **Command line** under the panels: type any shell command and press `Enter`
  to run it in the active panel's directory (`cd` is handled internally);
  `Ctrl+O` drops into a full-screen interactive shell (`$SHELL`).
- **File operations** with modal confirmation dialogs: copy (`F5`),
  rename/move (`F6`), create directory (`F7`), delete (`F8`).
- **Quick filter** (`/`), **hidden-files toggle** (`Ctrl+H` or `Alt+.`),
  four sort modes (name, extension, size, date), directory tree modal, and
  panel swapping.
- **Menus**: an `F2` action menu and an `F9` dropdown menu over the panels
  with a drop shadow; `F1` shows the help screen.
- **Mouse support**: click panels to move the cursor, click menu-bar sections,
  dropdown items, and the function-key bar hints; the wheel scrolls panels.
- **Norton Commander color palette** rendered with forced TrueColor, and a
  Russian / English interface (`-lang` flag).

## Requirements

- Go 1.27 or newer.
- A terminal with TrueColor support (the palette is forced to TrueColor so it
  renders identically over SSH).

## Build

```sh
go build -o twg ./cmd/twg
```

## Usage

```sh
./twg            # Russian interface (default)
./twg -lang en   # English interface
```

TwinGo opens in the current working directory and runs in the terminal's
alternate screen; it restores the screen on exit.

## Key bindings

### Main screen

| Key                | Action                                  |
| ------------------ | --------------------------------------- |
| `Tab`              | Switch active panel                     |
| `Up` / `Down`, `j` / `k` | Move panel cursor                 |
| `Enter`            | Open entry (folder / archive) or run the command line |
| `Backspace`        | Go up one level (edits the command line when it is not empty) |
| `Space` / `Insert` | Toggle multi-select on the entry        |
| `/`                | Quick filter (when the command line is empty) |
| `Ctrl+H` / `Alt+.` | Toggle hidden files                     |
| `Ctrl+O`           | Full-screen interactive shell           |
| `F1`               | Help                                    |
| `F2`               | Action menu (hidden files, filter, exit)|
| `F3`               | View file                               |
| `F4`               | Edit file                               |
| `F5`               | Copy                                    |
| `F6`               | Rename / move                           |
| `F7`               | Create directory                        |
| `F8`               | Delete (with confirmation)              |
| `F9`               | Dropdown menu over the panels           |
| `F10` / `Ctrl+C`   | Quit                                    |

Printable keys type into the always-visible command line; `Enter` runs the
typed command (a bare `cd` changes the panel directory, anything else runs as
a terminal task with the real stdin/stdout/stderr attached).

### Viewer (`F3`)

| Key                | Action                                  |
| ------------------ | --------------------------------------- |
| `Up` / `Down`, `j` / `k`, `PgUp` / `PgDn`, `Home` / `End` | Scroll |
| `w`                | Toggle soft-wrap for long lines         |
| `m`                | Toggle Markdown markup / raw text (Markdown files only) |
| `Esc` / `q` / `Enter` | Close viewer                          |

### Editor (`F4`)

| Key                | Action                                  |
| ------------------ | --------------------------------------- |
| `Ctrl+S`           | Save file                               |
| `Ctrl+F`           | Search within the file                  |
| `Shift+F4`         | Open the file in the external `$EDITOR` |
| `Esc` / `F10`      | Exit (asks for confirmation when there are unsaved changes) |
| `Ctrl+C`           | Exit without saving                     |

## Project structure

```
cmd/twg/          # entry point: flags, language, program startup
internal/ui/      # Bubble Tea model: panels, modals, viewer, menus, mouse, Markdown rendering
internal/fs/      # FileSystem abstraction: OSFileSystem and ArchiveFileSystem (zip/tar/tar.gz)
internal/editor/  # built-in text editor (textarea-based) with line numbers and search
internal/term/    # command-line model, shell command building, interactive shell
internal/config/  # Norton Commander color palette
internal/i18n/    # Russian / English UI strings
```

## Development

```sh
go mod tidy
go test ./...
go build -o twg ./cmd/twg
```

## License

Released under the MIT License — see [LICENSE](LICENSE).
