// Package ui implements the two-panel Bubble Tea interface of TwinGo.
package ui

import (
	"cmp"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/a-silaev/twingo/internal/editor"
	"github.com/a-silaev/twingo/internal/fs"
	"github.com/a-silaev/twingo/internal/i18n"
	"github.com/a-silaev/twingo/internal/term"
)

// Model is the root Bubble Tea model: two independent panels, modal dialogs
// and a status line. Keyboard and mouse control.
type Model struct {
	panels   [2]*panel
	active   int
	width    int
	height   int
	modal    *modalState
	status   string
	quitting bool

	menuOpen    bool          // F9 dropdown is open
	menuSection int           // index of the open dropdown section
	menuCursor  int           // index of the highlighted dropdown item
	editor      *editor.Model // non-nil while the built-in editor (F4) is open

	cmdline term.CommandLine // bottom command line, always focused
	tr      *i18n.Strings    // localized UI strings, fixed for the session
}

// execDoneMsg reports the result of a foreground process (Ctrl+O shell)
// started via tea.ExecProcess.
type execDoneMsg struct{ err error }

// NewModel creates the application model with both panels starting in dir.
// tr carries the localized UI strings; nil falls back to the default language.
func NewModel(dir string, tr *i18n.Strings) *Model {
	if tr == nil {
		tr = i18n.T(i18n.Ru)
	}
	m := &Model{width: 120, height: 30, cmdline: term.NewCommandLine(), tr: tr}
	m.cmdline.SetWidth(m.width - 2)
	// Keep the command line focused from the start so its cursor blinks and
	// printable keys land in it (Init re-issues the focus command for the
	// running program).
	m.cmdline.Focus()
	for i := range m.panels {
		p := &panel{
			fs:       fs.NewOSFileSystem(),
			dir:      dir,
			selected: map[string]bool{},
			active:   i == 0,
			listFull: true,
			tr:       tr,
		}
		if err := p.load(); err != nil {
			m.status = err.Error()
		}
		m.panels[i] = p
	}
	return m
}

// panel is one side of the file manager. It browses either a real OS
// directory or the inside of an archive (virtual filesystem).
type panel struct {
	fs          fs.FileSystem
	dir         string // OS directory path
	prevDir     string // directory to return to via "cd -"
	archivePath string // archive file being browsed ("" = plain OS directory)
	innerDir    string // path inside the archive ("" = archive root)
	parentDir   string // OS directory to return to when leaving the archive
	entries     []fs.FileEntry
	cursor      int               // index into rows() (0 may be "..")
	cursorMem   map[string]string // dir key -> entry name remembered on leave
	selected    map[string]bool
	filter      string
	showHidden  bool
	active      bool
	sortMode    int           // 0 natural, 1 extension, 2 size, 3 date
	listFull    bool          // show size/date info column in the list
	tr          *i18n.Strings // localized UI strings, shared with the model
}

// row is a displayable line: either the ".." navigation entry or a file entry.
type row struct {
	entry fs.FileEntry
	isUp  bool
}

func (m *Model) activePanel() *panel { return m.panels[m.active] }
func (m *Model) otherPanel() *panel  { return m.panels[1-m.active] }

func (p *panel) isArchive() bool { return p.archivePath != "" }

// currentDir returns the current directory in the terms of the active fs.
func (p *panel) currentDir() string {
	if p.isArchive() {
		return p.innerDir
	}
	return p.dir
}

// showUp reports whether the ".." row should be displayed.
func (p *panel) showUp() bool {
	if p.isArchive() {
		return true
	}
	return filepath.Dir(p.dir) != p.dir
}

// rows builds the visible row list including the ".." navigation entry.
func (p *panel) rows() []row {
	rows := make([]row, 0, len(p.entries)+1)
	if p.showUp() {
		rows = append(rows, row{isUp: true, entry: fs.FileEntry{Name: "..", IsDir: true}})
	}
	for _, e := range p.entries {
		rows = append(rows, row{entry: e})
	}
	return rows
}

// load refreshes the entry list applying hidden-file and filter rules.
func (p *panel) load() error {
	var entries []fs.FileEntry
	var err error
	if p.isArchive() {
		entries, err = p.fs.List(p.innerDir)
	} else {
		entries, err = p.fs.List(p.dir)
	}
	if err != nil {
		return err
	}
	filter := strings.ToLower(p.filter)
	kept := entries[:0]
	for _, e := range entries {
		if !p.showHidden && strings.HasPrefix(e.Name, ".") {
			continue
		}
		if filter != "" && !strings.Contains(strings.ToLower(e.Name), filter) {
			continue
		}
		kept = append(kept, e)
	}
	sortEntries(kept, p.sortMode)
	p.entries = kept
	rows := p.rows()
	if p.cursor >= len(rows) {
		p.cursor = len(rows) - 1
	}
	if p.cursor < 0 {
		p.cursor = 0
	}
	return nil
}

// sortEntries orders entries by the panel's sort mode: 0 keeps the natural
// order (directories first, then names, as fs.List returns them), 1 sorts by
// extension, 2 by size and 3 by modification date.
func sortEntries(entries []fs.FileEntry, mode int) {
	if mode == 0 {
		return
	}
	slices.SortStableFunc(entries, func(a, b fs.FileEntry) int {
		switch mode {
		case 1:
			return cmp.Compare(strings.ToLower(filepath.Ext(a.Name)), strings.ToLower(filepath.Ext(b.Name)))
		case 2:
			return cmp.Compare(a.Size, b.Size)
		case 3:
			return a.ModTime.Compare(b.ModTime)
		default:
			return 0
		}
	})
}

// clearNav resets cursor and selection after navigation.
func (p *panel) clearNav() {
	p.cursor = 0
	p.selected = map[string]bool{}
}

// navKey identifies the directory whose cursor position is remembered.
// Archive locations include the archive path so identical inner paths of
// different archives never share a remembered position.
func (p *panel) navKey() string {
	if p.isArchive() {
		return p.archivePath + "#" + p.innerDir
	}
	return p.dir
}

// rememberCursor stores the entry under the cursor for the current
// directory so the position can be restored when the user comes back.
func (p *panel) rememberCursor() {
	r, ok := p.currentRow()
	if !ok || r.isUp {
		return
	}
	if p.cursorMem == nil {
		p.cursorMem = map[string]string{}
	}
	p.cursorMem[p.navKey()] = r.entry.Name
}

// restoreCursor moves the cursor back to the entry remembered for the
// current directory, if it still exists; otherwise the cursor stays where
// navigation left it.
func (p *panel) restoreCursor() {
	name, ok := p.cursorMem[p.navKey()]
	if !ok {
		return
	}
	for i, r := range p.rows() {
		if !r.isUp && r.entry.Name == name {
			p.cursor = i
			return
		}
	}
}

// moveCursor moves the cursor by delta, clamped to the row list.
func (p *panel) moveCursor(delta int) {
	n := len(p.rows())
	if n == 0 {
		return
	}
	p.cursor += delta
	if p.cursor < 0 {
		p.cursor = 0
	}
	if p.cursor >= n {
		p.cursor = n - 1
	}
}

// currentRow returns the row under the cursor.
func (p *panel) currentRow() (row, bool) {
	rows := p.rows()
	if p.cursor < 0 || p.cursor >= len(rows) {
		return row{}, false
	}
	return rows[p.cursor], true
}

// toggleSelection toggles the multi-select flag of the current entry.
func (p *panel) toggleSelection() {
	r, ok := p.currentRow()
	if !ok || r.isUp {
		return
	}
	if p.selected[r.entry.Name] {
		delete(p.selected, r.entry.Name)
	} else {
		p.selected[r.entry.Name] = true
	}
}

// selectedNames returns sorted selected entry names.
func (p *panel) selectedNames() []string {
	names := make([]string, 0, len(p.selected))
	for name := range p.selected {
		names = append(names, name)
	}
	sortStrings(names)
	return names
}

// enter descends into the entry under the cursor: into a directory, into an
// archive (opening it as a virtual filesystem), or up on the ".." row.
func (p *panel) enter() error {
	r, ok := p.currentRow()
	if !ok {
		return nil
	}
	if r.isUp {
		return p.goUp()
	}
	// Archives are files, so the archive check must come before the
	// directory/plain-file distinction.
	if isArchiveFile(r.entry.Name) {
		if p.isArchive() {
			return fmt.Errorf("%s", p.tr.ErrNestedArchive)
		}
		archivePath := filepath.Join(p.dir, r.entry.Name)
		afs, err := fs.NewArchiveFileSystem(archivePath)
		if err != nil {
			return err
		}
		p.rememberCursor()
		p.fs = afs
		p.archivePath = archivePath
		p.parentDir = p.dir
		p.innerDir = ""
		p.clearNav()
		if err := p.load(); err != nil {
			return err
		}
		p.restoreCursor()
		return nil
	}
	if !r.entry.IsDir {
		// Launching regular files is a later stage; ignore for now.
		return nil
	}
	p.rememberCursor()
	if p.isArchive() {
		p.innerDir = path.Join(p.innerDir, r.entry.Name)
	} else {
		p.dir = filepath.Join(p.dir, r.entry.Name)
	}
	p.clearNav()
	if err := p.load(); err != nil {
		return err
	}
	p.restoreCursor()
	return nil
}

// goUp moves one level up, or leaves the archive when at its root.
func (p *panel) goUp() error {
	if p.isArchive() {
		p.rememberCursor()
		if p.innerDir == "" {
			p.fs = fs.NewOSFileSystem()
			p.dir = p.parentDir
			p.archivePath = ""
			p.innerDir = ""
			p.parentDir = ""
		} else {
			up := path.Dir(p.innerDir)
			if up == "." {
				up = ""
			}
			p.innerDir = up
		}
		p.clearNav()
		if err := p.load(); err != nil {
			return err
		}
		p.restoreCursor()
		return nil
	}
	if !p.showUp() {
		return nil
	}
	p.rememberCursor()
	p.dir = filepath.Dir(p.dir)
	p.clearNav()
	if err := p.load(); err != nil {
		return err
	}
	p.restoreCursor()
	return nil
}

// title returns the panel title shown in the header.
func (p *panel) title() string {
	if p.isArchive() {
		base := filepath.Base(p.archivePath)
		if p.innerDir == "" {
			return base + " (archive)"
		}
		return base + ":/" + p.innerDir
	}
	return p.dir
}

// isArchiveFile reports whether name looks like a supported archive.
func isArchiveFile(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".zip") ||
		strings.HasSuffix(lower, ".tar") ||
		strings.HasSuffix(lower, ".tar.gz") ||
		strings.HasSuffix(lower, ".tgz")
}

// sortStrings sorts names in place (kept separate to avoid importing sort here).
func sortStrings(names []string) {
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && strings.ToLower(names[j]) < strings.ToLower(names[j-1]); j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.editor != nil {
		return m.updateEditor(msg)
	}
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = size.Width, size.Height
		m.cmdline.SetWidth(m.width - 2)
		if m.modal != nil {
			if m.modal.kind == modalViewer {
				m.modal.resizeFullscreen(m.width, m.height)
				m.modal.applyViewerContent()
			} else {
				m.modal.resize(m.panelWidth(), m.listHeight())
			}
		}
		return m, nil
	}
	if done, ok := msg.(execDoneMsg); ok {
		if done.err != nil {
			m.status = done.err.Error()
		} else {
			m.status = ""
		}
		// The command may have created or removed files: reload both panels
		// before restoring the TUI.
		for _, p := range m.panels {
			if err := p.load(); err != nil {
				m.status = err.Error()
			}
		}
		return m, nil
	}
	if mouse, ok := msg.(tea.MouseMsg); ok {
		return m.handleMouse(mouse)
	}
	if m.modal != nil {
		return m.updateModal(msg)
	}
	keyPress, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	// The open F9 dropdown intercepts every key until it is closed.
	if m.menuOpen {
		return m.updateMenu(keyPress)
	}
	return m.handleKey(keyPress)
}

// handleKey dispatches global keyboard commands.
func (m *Model) handleKey(keyMsg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := m.activePanel()
	switch keyMsg.String() {
	case "tab":
		m.active = 1 - m.active
		m.panels[0].active = m.active == 0
		m.panels[1].active = m.active == 1
	case "up", "k":
		p.moveCursor(-1)
	case "down", "j":
		p.moveCursor(1)
	case "enter":
		// A non-empty command line runs like in Midnight Commander: "cd" is
		// handled internally, any other command runs as a terminal task via
		// tea.ExecProcess with the real stdin/stdout/stderr attached. An
		// empty line opens the entry under the cursor.
		if line := strings.TrimSpace(m.cmdline.Value()); line != "" {
			m.cmdline.Record(line)
			m.cmdline.Clear()
			if arg, isCd := cdArgument(line); isCd {
				if err := p.changeDir(arg); err != nil {
					m.status = err.Error()
				} else {
					m.status = ""
				}
				return m, nil
			}
			cmd := term.ShellTask(p.dir, line)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
			return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
				return execDoneMsg{err: err}
			})
		}
		if err := p.enter(); err != nil {
			m.status = err.Error()
		} else {
			m.status = ""
		}
	case "backspace":
		// Backspace edits the command line when it is not empty, otherwise
		// it goes up one level like in NC.
		if m.cmdline.Value() != "" {
			updated, cmd := m.cmdline.Update(keyMsg)
			m.cmdline = updated
			return m, cmd
		}
		if err := p.goUp(); err != nil {
			m.status = err.Error()
		} else {
			m.status = ""
		}
	case " ", "space", "insert":
		// Space toggles the selection of the entry under the cursor only when
		// the command line is empty; while typing a command it is inserted as
		// a normal character.
		if m.cmdline.Value() == "" {
			p.toggleSelection()
			return m, nil
		}
	case "/":
		// "/" opens the quick filter only when the command line is empty;
		// while typing a command it is inserted as a normal character so that
		// paths like /tmp survive into the command line.
		if m.cmdline.Value() == "" {
			m.openFilterModal()
		}
	case "ctrl+h", "alt+.":
		p.showHidden = !p.showHidden
		if err := p.load(); err != nil {
			m.status = err.Error()
		}
	case "esc":
		p.selected = map[string]bool{}
		m.cmdline.Clear()
	case "f1":
		m.openHelpModal()
	case "f2":
		m.openMenuModal()
	case "f9":
		m.openTopMenu()
	case "f3":
		if err := m.openViewer(); err != nil {
			m.status = err.Error()
		}
	case "f4":
		if err := m.openEditor(); err != nil {
			m.status = err.Error()
		} else {
			m.status = ""
		}
	case "f5":
		m.openCopyModal()
	case "f6":
		m.openRenameModal()
	case "f7":
		m.openMkdirModal()
	case "f8":
		m.openDeleteModal()
	case "ctrl+o":
		// The shell always starts in the panel's real OS directory; inside an
		// archive p.dir still points at the directory containing the archive.
		cmd := term.Shell(p.dir)
		return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
			return execDoneMsg{err: err}
		})
	case "f10", "ctrl+c":
		m.quitting = true
		return m, tea.Quit
	}
	// Any other printable key types into the always-visible command line;
	// navigation keys (arrows, Tab, F1-F10) and bound actions never reach
	// the input because they are handled above.
	updated, cmd := m.cmdline.Update(keyMsg)
	m.cmdline = updated
	return m, cmd
}

// updateModal routes key events to the active modal dialog.
func (m *Model) updateModal(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyPress, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	keyMsg := keyPress
	mod := m.modal
	switch mod.kind {
	case modalFilter:
		var cmd tea.Cmd
		mod.input, cmd = mod.input.Update(msg)
		p := m.activePanel()
		p.filter = mod.input.Value()
		if err := p.load(); err != nil {
			m.status = err.Error()
		}
		switch keyMsg.String() {
		case "enter":
			m.modal = nil
		case "esc":
			p.filter = ""
			if err := p.load(); err != nil {
				m.status = err.Error()
			}
			m.modal = nil
		}
		return m, cmd
	case modalInput:
		var cmd tea.Cmd
		mod.input, cmd = mod.input.Update(msg)
		switch keyMsg.String() {
		case "enter":
			m.modal = nil
			if err := mod.submit(mod.input.Value()); err != nil {
				m.status = err.Error()
			} else {
				m.status = ""
			}
			return m, nil
		case "esc":
			m.modal = nil
			return m, nil
		}
		return m, cmd
	case modalConfirm:
		switch keyMsg.String() {
		case "y", "Y", "enter":
			m.modal = nil
			if err := mod.action(); err != nil {
				m.status = err.Error()
			} else {
				m.status = mod.successMessage
			}
			return m, nil
		case "n", "N", "esc":
			m.modal = nil
		}
		return m, nil
	case modalViewer:
		switch keyMsg.String() {
		case "up", "k":
			mod.viewport.ScrollUp(1)
		case "down", "j":
			mod.viewport.ScrollDown(1)
		case "pgup":
			mod.viewport.PageUp()
		case "pgdown":
			mod.viewport.PageDown()
		case "home":
			mod.viewport.GotoTop()
		case "end":
			mod.viewport.GotoBottom()
		case "w":
			mod.viewport.SoftWrap = !mod.viewport.SoftWrap
		case "m":
			// Toggle between rendered Markdown and raw text for md files.
			if mod.isMarkdown {
				mod.mdMode = !mod.mdMode
				mod.applyViewerContent()
				mod.viewport.GotoTop()
			}
		case "esc", "q", "enter":
			m.modal = nil
		}
		return m, nil
	case modalHelp:
		switch keyMsg.String() {
		case "esc", "f1", "f10", "enter", "q":
			m.modal = nil
		}
		return m, nil
	case modalMenu:
		switch keyMsg.String() {
		case "up", "k":
			mod.menuCursor--
			if mod.menuCursor < 0 {
				mod.menuCursor = len(mod.menuItems) - 1
			}
		case "down", "j":
			mod.menuCursor++
			if mod.menuCursor >= len(mod.menuItems) {
				mod.menuCursor = 0
			}
		case "enter":
			item := mod.menuItems[mod.menuCursor]
			m.modal = nil
			return m, item.run()
		case "esc", "f2":
			m.modal = nil
		}
		return m, nil
	}
	return m, nil
}

// cdArgument reports whether line is a cd command and returns its argument
// ("" for a bare "cd").
func cdArgument(line string) (string, bool) {
	if line == "cd" {
		return "", true
	}
	rest, ok := strings.CutPrefix(line, "cd ")
	if !ok {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// resolveCD resolves the cd argument to an absolute path: "" and "~" mean
// the home directory, "-" the panel's previous directory, anything else is
// resolved relative to the panel's current directory.
func (p *panel) resolveCD(arg string) (string, error) {
	switch arg {
	case "", "~":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("cd: cannot resolve home directory: %w", err)
		}
		return home, nil
	case "-":
		if p.prevDir == "" {
			return "", fmt.Errorf("cd: no previous directory")
		}
		return p.prevDir, nil
	}
	if filepath.IsAbs(arg) {
		return filepath.Clean(arg), nil
	}
	return filepath.Clean(filepath.Join(p.dir, arg)), nil
}

// changeDir implements the built-in cd command: it verifies the target is an
// existing directory, switches the panel to it and remembers the previous
// directory for "cd -".
func (p *panel) changeDir(arg string) error {
	if p.isArchive() {
		return fmt.Errorf("cd: not available inside an archive")
	}
	target, err := p.resolveCD(arg)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return fmt.Errorf("cd: %s", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("cd: %s: not a directory", target)
	}
	p.rememberCursor()
	p.prevDir = p.dir
	p.dir = target
	p.clearNav()
	if err := p.load(); err != nil {
		return err
	}
	p.restoreCursor()
	return nil
}
