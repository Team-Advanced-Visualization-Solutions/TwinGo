// Package editor implements the built-in full-screen text editor of TwinGo
// (F4): a frameless bubbles/textarea editor with a green title line, Ctrl+S
// save, Ctrl+F search, Shift+F4 external $EDITOR support and an exit
// confirmation for unsaved changes.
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
	"github.com/a-silaev/twingo/internal/i18n"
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
	tr       *i18n.Strings // localized UI strings, fixed for the session
}

// New creates an editor model for the given file. save is called on Ctrl+S
// with the full buffer content; it may be nil for read-only sessions. tr
// carries the localized UI strings; nil falls back to the default language.
func New(path, content string, save func(string) error, tr *i18n.Strings) Model {
	if tr == nil {
		tr = i18n.T(i18n.Ru)
	}
	ta := textarea.New()
	ta.SetValue(content)
	ta.ShowLineNumbers = false // no gutter; the title line carries Ln/Col
	ta.Prompt = ""             // drop the default ┃ prompt gutter
	ta.Focus()                 // accept input from the moment the editor is opened

	// Paint the textarea with the deep blue background so the editor matches
	// the viewer. Base is inherited by every computed segment style (text,
	// cursor line, end-of-buffer), so the whole buffer stays blue; without it
	// the default cursor-line style would render black.
	styles := ta.Styles()
	bg := lipgloss.Color(config.DefaultPalette().Background)
	for _, st := range []*textarea.StyleState{&styles.Focused, &styles.Blurred} {
		st.Base = st.Base.Copy().Background(bg)
		st.CursorLine = st.CursorLine.Copy().Background(bg)
	}
	ta.SetStyles(styles)

	m := Model{
		path:     path,
		original: content,
		save:     save,
		ta:       ta,
		width:    80,
		height:   24,
		tr:       tr,
	}
	m.search = textinput.New()
	m.search.Prompt = tr.EdSearchPrompt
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
		m.status = fmt.Sprintf(m.tr.EdExternalFailed, msg.err)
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
			m.status = m.tr.EdEmptyQuery
			return m, nil
		}
		if m.findNext(query) {
			m.mode = modeEdit
			m.status = fmt.Sprintf(m.tr.EdFound, query, m.ta.Line()+1)
			m.ta.Focus()
			return m, nil
		}
		m.status = fmt.Sprintf(m.tr.EdNotFound, query)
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
		m.status = m.tr.EdSaveUnavailable
		return
	}
	if err := m.save(m.ta.Value()); err != nil {
		m.status = fmt.Sprintf(m.tr.EdSaveFailed, err)
		return
	}
	m.original = m.ta.Value()
	m.status = m.tr.EdSaved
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
		m.status = m.tr.EdExternalNeedsPath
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
		m.status = m.tr.EdExternalFinished
		return
	}
	data, err := os.ReadFile(m.path)
	if err != nil {
		m.status = fmt.Sprintf(m.tr.EdReloadFailed, err)
		return
	}
	content := string(data)
	m.ta.SetValue(content)
	m.original = content
	m.status = m.tr.EdReloaded
}

// resize adapts the textarea to the current terminal size. The green title
// line and the function-key bar line consume two rows; there are no frame
// walls, so the buffer spans the full width.
func (m *Model) resize() {
	w := max(m.width, 20)
	h := max(m.height-2, 3)
	m.ta.SetWidth(w)
	m.ta.SetHeight(h)
	m.ta.MaxHeight = 0 // unlimited buffer height
}

// statusBar renders the title fragment: encoding and cursor position. The
// dirty marker and transient status messages live on the bottom bar.
func (m Model) statusBar() string {
	return fmt.Sprintf("UTF-8 | Ln %d, Col %d", m.ta.Line()+1, m.ta.Column()+1)
}

// statusFragment renders the bottom-bar status: the dirty marker takes
// precedence over the last status message, because once the buffer is
// modified a previous "saved" note is no longer accurate.
func (m Model) statusFragment() string {
	if m.Dirty() {
		return m.tr.EdDirtyMarker
	}
	return m.status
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
		{"Ctrl+S", m.tr.EdSave},
		{"Ctrl+F", m.tr.EdSearch},
		{"Shift+F4", m.tr.EdExternalEditor},
		{"Esc/F10", m.tr.EdExit},
	}
	// The screen is frameless, so the bar spans the full terminal width, with
	// the status fragment (dirty marker / last message) right-aligned.
	status := m.statusFragment()
	w := max(m.width, 1)
	total := w
	if status != "" {
		total = w - lipgloss.Width(status) - 1
	}
	n := len(keys)
	avail := total - (n - 1)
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
	line := padToWidth(strings.Join(parts, " "), total)
	if status != "" {
		line += " " + status
	}
	return line
}

// View implements tea.Model. The editor fills the whole terminal without a
// frame: a green title line with the file name and cursor position on top,
// the buffer on the blue background, and the key bar with the right-aligned
// status at the bottom.
func (m Model) View() tea.View {
	pal := config.DefaultPalette()
	bgSty := lipgloss.NewStyle().Background(lipgloss.Color(pal.Background))
	titleSty := lipgloss.NewStyle().
		Foreground(lipgloss.Color(pal.FnLabelFg)).
		Background(lipgloss.Color(pal.FnLabelBg))

	w := max(m.width, 1)
	name := m.path
	if name == "" {
		name = "[no name]"
	}

	body := m.ta.View()
	var extra string
	switch m.mode {
	case modeSearch:
		extra = m.search.View()
	case modeConfirmExit:
		extra = lipgloss.NewStyle().Bold(true).Render(m.tr.EdUnsaved)
	default:
		extra = m.keysBar()
	}

	// Enforce exact terminal bounds so the screen never exceeds the terminal.
	// The title line carries the file name plus the status fragment.
	title := " " + name + " | " + m.statusBar()
	lines := []string{titleSty.Render(padToWidth(title, w))}
	lines = append(lines, strings.Split(body, "\n")...)
	lines = append(lines, strings.Split(extra, "\n")...)
	if maxLines := max(m.height, 1); len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	for i := 1; i < len(lines); i++ {
		lines[i] = bgSty.Render(padToWidth(lines[i], w))
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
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
