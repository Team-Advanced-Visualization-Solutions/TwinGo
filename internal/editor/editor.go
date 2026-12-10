// Package editor implements the built-in full-screen text editor of TwinGo
// (F4): a bubbles/textarea based editor with line numbers, a status bar,
// Ctrl+S save, Ctrl+F search, Shift+F4 external $EDITOR support and an
// exit confirmation for unsaved changes.
package editor

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/a-silaev/twingo/internal/config"
)

// mode distinguishes the editor states.
type mode int

const (
	modeEdit mode = iota
	modeSearch
	modeConfirmExit
)

// externalEditorDoneMsg reports that the external editor exited cleanly.
type externalEditorDoneMsg struct{}

// externalEditorErrMsg reports a failure while running the external editor.
type externalEditorErrMsg struct{ err error }

// Model is the editor model. It owns a textarea plus the save function
// provided by the caller (the UI wires it to the real file).
type Model struct {
	path     string
	original string // content as last saved / loaded
	save     func(string) error
	ta       textarea.Model
	search   textinput.Model
	width    int
	height   int
	status   string
	mode     mode
	closed   bool
}

// New creates an editor model for the given file. save is called on Ctrl+S
// with the full buffer content; it may be nil for read-only sessions.
func New(path, content string, save func(string) error) Model {
	ta := textarea.New()
	ta.SetValue(content)
	ta.ShowLineNumbers = true
	ta.Focus() // accept input from the moment the editor is opened

	m := Model{
		path:     path,
		original: content,
		save:     save,
		ta:       ta,
		width:    80,
		height:   24,
	}
	m.search = textinput.New()
	m.search.Prompt = "Search: "
	return m
}

// Init implements tea.Model: focuses the textarea on start.
func (m Model) Init() tea.Cmd { return m.ta.Focus() }

// SetSize applies terminal dimensions handed over by the host UI. The editor
// opens in the middle of a session, when no fresh WindowSizeMsg arrives, so
// the caller must pass the current size explicitly.
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
	m.resize()
}

// Closed reports whether the user has requested to leave the editor.
func (m Model) Closed() bool { return m.closed }

// Dirty reports whether the buffer differs from the saved content.
func (m Model) Dirty() bool { return m.ta.Value() != m.original }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		return m, nil
	case externalEditorDoneMsg:
		m.reloadAfterExternal()
		return m, nil
	case externalEditorErrMsg:
		m.status = "External editor: " + msg.err.Error()
		return m, nil
	}
	keyPress, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch m.mode {
	case modeSearch:
		return m.updateSearch(keyPress)
	case modeConfirmExit:
		return m.updateConfirmExit(keyPress)
	default:
		return m.updateEdit(keyPress)
	}
}

// updateEdit handles keys in the normal editing mode.
func (m Model) updateEdit(kp tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Keystroke() (not String()) is used so modifier combinations like
	// "ctrl+s" are matched even when the terminal supplies Text.
	switch kp.Keystroke() {
	case "ctrl+s":
		m.doSave()
		return m, nil
	case "ctrl+f":
		m.mode = modeSearch
		m.search.SetValue("")
		m.search.Focus()
		m.ta.Blur()
		m.status = ""
		return m, nil
	case "shift+f4":
		return m.openExternalEditor()
	case "esc", "f10":
		if m.Dirty() {
			m.mode = modeConfirmExit
			m.ta.Blur()
			return m, nil
		}
		m.closed = true
		return m, nil
	case "ctrl+c":
		m.closed = true
		return m, nil
	}
	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(kp)
	return m, cmd
}

// updateSearch handles keys while the search input is focused.
func (m Model) updateSearch(kp tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch kp.Keystroke() {
	case "esc":
		m.mode = modeEdit
		m.status = ""
		m.ta.Focus()
		return m, nil
	case "enter":
		query := m.search.Value()
		if query == "" {
			m.status = "Empty search query"
			return m, nil
		}
		if m.findNext(query) {
			m.mode = modeEdit
			m.status = fmt.Sprintf("Found %q at line %d", query, m.ta.Line()+1)
			m.ta.Focus()
			return m, nil
		}
		m.status = fmt.Sprintf("Not found: %s", query)
		return m, nil
	}
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(kp)
	return m, cmd
}

// updateConfirmExit handles the unsaved-changes confirmation dialog.
func (m Model) updateConfirmExit(kp tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch kp.Keystroke() {
	case "y", "enter":
		m.closed = true
		return m, nil
	case "n", "esc":
		m.mode = modeEdit
		m.ta.Focus()
		return m, nil
	}
	return m, nil
}

// doSave persists the buffer through the injected save function.
func (m *Model) doSave() {
	if m.save == nil {
		m.status = "Save is not available for this file"
		return
	}
	if err := m.save(m.ta.Value()); err != nil {
		m.status = "Save failed: " + err.Error()
		return
	}
	m.original = m.ta.Value()
	m.status = "Saved " + m.path
}

// findNext searches for query starting at the current cursor position,
// wrapping around to the beginning, and moves the cursor onto the match.
func (m *Model) findNext(query string) bool {
	value := m.ta.Value()
	offset := m.cursorOffset()
	idx := strings.Index(value[offset:], query)
	if idx < 0 {
		idx = strings.Index(value, query)
	}
	if idx < 0 {
		return false
	}
	line := strings.Count(value[:idx], "\n")
	col := idx
	if nl := strings.LastIndexByte(value[:idx], '\n'); nl >= 0 {
		col = idx - nl - 1
	}
	// Move the cursor to the match using the public textarea API. The delta is
	// computed once because CursorUp/CursorDown mutate the cursor row.
	delta := line - m.ta.Line()
	for i := 0; i < delta; i++ {
		m.ta.CursorDown()
	}
	for i := 0; i < -delta; i++ {
		m.ta.CursorUp()
	}
	m.ta.SetCursorColumn(col)
	return true
}

// cursorOffset returns the byte offset of the cursor in the buffer.
func (m *Model) cursorOffset() int {
	value := m.ta.Value()
	lines := strings.Split(value, "\n")
	row := m.ta.Line()
	if row > len(lines)-1 {
		row = len(lines) - 1
	}
	offset := 0
	for i := 0; i < row; i++ {
		offset += len(lines[i]) + 1
	}
	return offset + m.ta.Column()
}

// openExternalEditor launches $EDITOR on the file and suspends the TUI.
func (m Model) openExternalEditor() (tea.Model, tea.Cmd) {
	if m.path == "" {
		m.status = "External editor requires a real file path"
		return m, nil
	}
	bin := os.Getenv("EDITOR")
	if bin == "" {
		bin = "vi"
	}
	parts := strings.Fields(bin)
	cmd := exec.Command(parts[0], append(parts[1:], m.path)...)
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return externalEditorErrMsg{err: err}
		}
		return externalEditorDoneMsg{}
	})
}

// reloadAfterExternal re-reads the file from disk after the external editor
// exited, so external changes are reflected in the buffer.
func (m *Model) reloadAfterExternal() {
	if m.path == "" {
		m.status = "External editor finished"
		return
	}
	data, err := os.ReadFile(m.path)
	if err != nil {
		m.status = "Reload failed: " + err.Error()
		return
	}
	content := string(data)
	m.ta.SetValue(content)
	m.original = content
	m.status = "Reloaded after external editor"
}

// resize adapts the textarea to the current terminal size. The double-line
// frame consumes two columns on the sides, one top border line, the status
// bar line, the function-key bar line and the bottom border line.
func (m *Model) resize() {
	w := max(m.width-2, 20)
	h := max(m.height-4, 3)
	m.ta.SetWidth(w)
	m.ta.SetHeight(h)
	m.ta.MaxHeight = 0 // unlimited buffer height
}

// statusBar renders the bottom status line: file, encoding, cursor position,
// dirty marker and the last status message.
func (m Model) statusBar() string {
	name := m.path
	if name == "" {
		name = "[no name]"
	}
	dirty := ""
	if m.Dirty() {
		dirty = " [Изменён]"
	}
	line := fmt.Sprintf("%s | UTF-8 | Ln %d, Col %d%s",
		name, m.ta.Line()+1, m.ta.Column()+1, dirty)
	if m.status != "" {
		line += " | " + m.status
	}
	pal := config.DefaultPalette()
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(pal.CursorText)).
		Background(lipgloss.Color(pal.CursorBg)).
		Render(line)
}

// keysBar renders the bottom function-key hints in the Norton Commander
// style of the main screen: keys in grey on black, labels in black on cyan,
// spread evenly across the terminal width.
func (m Model) keysBar() string {
	pal := config.DefaultPalette()
	keySty := lipgloss.NewStyle().
		Foreground(lipgloss.Color(pal.FnKeyFg)).
		Background(lipgloss.Color(pal.FnKeyBg))
	labelSty := lipgloss.NewStyle().
		Foreground(lipgloss.Color(pal.FnLabelFg)).
		Background(lipgloss.Color(pal.FnLabelBg))
	keys := []struct{ key, label string }{
		{"Ctrl+S", "Save"},
		{"Ctrl+F", "Search"},
		{"Shift+F4", "External editor"},
		{"Esc/F10", "Exit"},
	}
	// The bar sits inside the frame walls, so it spans width-2 columns.
	w := max(m.width-2, 1)
	n := len(keys)
	avail := w - (n - 1)
	var parts []string
	if avail >= n {
		seg := avail / n
		extra := avail % n
		for i, k := range keys {
			btn := keySty.Render(k.key) + labelSty.Render(k.label)
			target := seg
			if i == n-1 {
				target += extra
			}
			if bw := lipgloss.Width(btn); bw < target {
				btn += labelSty.Render(strings.Repeat(" ", target-bw))
			}
			parts = append(parts, btn)
		}
	} else {
		for _, k := range keys {
			parts = append(parts, keySty.Render(k.key)+labelSty.Render(k.label))
		}
	}
	return strings.Join(parts, " ")
}

// View implements tea.Model. The editor is framed with a Norton Commander
// style double border on the deep blue background.
func (m Model) View() tea.View {
	body := m.ta.View()
	var extra string
	switch m.mode {
	case modeSearch:
		extra = m.search.View()
	case modeConfirmExit:
		extra = lipgloss.NewStyle().Bold(true).Render(
			"Unsaved changes. Exit without saving? (y/n)")
	default:
		extra = m.statusBar() + "\n" + m.keysBar()
	}
	// Enforce exact terminal bounds so the frame never exceeds the screen.
	framed := strings.Split(m.frame(body+"\n"+extra), "\n")
	if maxLines := max(m.height, 1); len(framed) > maxLines {
		framed = framed[:maxLines]
	}
	for i := range framed {
		framed[i] = padToWidth(framed[i], max(m.width, 1))
	}
	v := tea.NewView(strings.Join(framed, "\n"))
	v.AltScreen = true
	return v
}

// frame wraps content in a single-line border: top edge, side walls with the
// deep blue background and the bottom edge.
func (m Model) frame(inner string) string {
	pal := config.DefaultPalette()
	frameSty := lipgloss.NewStyle().
		Foreground(lipgloss.Color(pal.BorderActive)).
		Background(lipgloss.Color(pal.Background))

	w := max(m.width, 20)
	innerW := w - 2
	var sb strings.Builder
	sb.WriteString(frameSty.Render("╭"+strings.Repeat("─", innerW)+"╮") + "\n")
	for _, line := range strings.Split(inner, "\n") {
		sb.WriteString(frameSty.Render("║"+padToWidth(line, innerW)+"║") + "\n")
	}
	sb.WriteString(frameSty.Render("╰" + strings.Repeat("─", innerW) + "╯"))
	return sb.String()
}

// padToWidth pads or clips s to width display columns.
func padToWidth(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s + strings.Repeat(" ", width-lipgloss.Width(s))
	}
	var b strings.Builder
	w := 0
	i := 0
	for i < len(s) {
		if s[i] == 0x1b {
			// Copy a whole escape sequence verbatim: it has zero display
			// width, so its bytes must not be counted as columns. A CSI
			// sequence is ESC '[' followed by parameter bytes (0x30-0x3F)
			// and a final byte in 0x40-0x7E; anything else is a two-byte
			// escape.
			j := i + 1
			if j < len(s) && s[j] == '[' {
				j++
				for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
					j++
				}
			}
			if j < len(s) {
				j++
			}
			b.WriteString(s[i:j])
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		rw := lipgloss.Width(string(r))
		if w+rw > width {
			break
		}
		b.WriteString(s[i : i+size])
		w += rw
		i += size
	}
	return b.String()
}

var _ tea.Model = Model{}
