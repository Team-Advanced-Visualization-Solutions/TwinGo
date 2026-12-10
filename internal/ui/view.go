package ui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/a-silaev/twingo/internal/config"
	"github.com/a-silaev/twingo/internal/fs"
	"github.com/a-silaev/twingo/internal/i18n"
)

// pal is the Norton Commander color palette shared by all UI styles.
var pal = config.DefaultPalette()

// Styles for the interface.
var (
	titleStyle        = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(pal.BorderActive))
	activeBorderSty   = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.BorderActive))
	inactiveBorderSty = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.BorderIdle))
	// Panel titles are strictly black on cyan for the active panel and light
	// blue on blue for the inactive one, so both read with high contrast.
	activeTitleSty   = lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("6"))
	inactiveTitleSty = lipgloss.NewStyle().Foreground(lipgloss.Color("14")).Background(lipgloss.Color("4"))
	panelBgSty       = lipgloss.NewStyle().Background(lipgloss.Color(pal.Background))
	// File-list entries are distinguished by color only, without bold.
	dirStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.DirColor))
	fileStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.FileColor))
	exeStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.ExeColor))
	archiveStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.ArchiveColor))
	selectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.SelectedText)).Background(lipgloss.Color(pal.SelectedBg))
	cursorTextSty = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.CursorText))
	// The cursor row of the inactive panel is muted: light blue text on the
	// panel background, without the bright cyan fill of the active panel.
	idleCursorTextSty = lipgloss.NewStyle().Foreground(lipgloss.Color("12"))
	errorStyle        = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(pal.ErrorColor))
	fnKeySty          = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.FnKeyFg)).Background(lipgloss.Color(pal.FnKeyBg))
	fnLabelSty        = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.FnLabelFg)).Background(lipgloss.Color(pal.FnLabelBg))
	cmdBarSty         = lipgloss.NewStyle().Background(lipgloss.Color(pal.FnKeyBg))
	promptSty         = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.FileColor))
	modalStyle        = lipgloss.NewStyle().
				Border(lipgloss.DoubleBorder()).
				BorderForeground(lipgloss.Color(pal.BorderActive)).
				BorderBackground(lipgloss.Color(pal.Background)).
				Background(lipgloss.Color(pal.Background)).
				Padding(0, 2)
)

// fnKey is one entry of the bottom function-key bar.
type fnKey struct{ key, label string }

// fnKeysFor builds the classic NC function-key bar content in the session
// language.
func fnKeysFor(tr *i18n.Strings) []fnKey {
	return []fnKey{
		{"1", tr.FnHelp}, {"2", tr.FnMenu}, {"3", tr.FnView}, {"4", tr.FnEdit},
		{"5", tr.FnCopy}, {"6", tr.FnRenMov}, {"7", tr.FnMkdir}, {"8", tr.FnDelete},
		{"10", tr.FnQuit},
	}
}

// Init implements tea.Model. The command line stays focused for the whole
// session so its cursor keeps blinking while the user types.
func (m *Model) Init() tea.Cmd { return m.cmdline.Focus() }

// panelWidth returns the outer width of one panel in terminal columns,
// including the two double-border columns. The minimum keeps both panels
// inside the terminal width even on narrow screens.
func (m *Model) panelWidth() int {
	w := m.width / 2
	if w < 12 {
		w = 12
	}
	return w
}

// listHeight returns the number of file rows visible per panel. The panel
// frame adds four extra lines (top border, separator, summary line, bottom
// border), so the two panels together occupy exactly m.height - 2 lines.
// The remaining two lines are the command line and the function-key bar:
// panels (H-2) + command line (1) + F-key bar (1) = H, never more.
func (m *Model) listHeight() int {
	h := m.height - 6
	if h < 1 {
		h = 1
	}
	return h
}

// View implements tea.Model.
func (m *Model) View() tea.View {
	if m.editor != nil {
		return m.editor.View()
	}
	var content string
	if m.modal != nil {
		content = m.renderModal()
	} else {
		content = m.renderMain()
	}
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

// renderMain renders the two-panel layout without an open modal.
func (m *Model) renderMain() string {
	w := m.panelWidth()
	left := m.renderPanel(m.panels[0], w)
	right := m.renderPanel(m.panels[1], w)

	body := lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	return m.fitScreen(strings.Join([]string{body, m.renderCommandLine(), m.renderHelpBar()}, "\n"))
}

// renderHelpBar draws the bottom function-key bar of the main screen.
func (m *Model) renderHelpBar() string {
	return fnBar(m.width, fnKeysFor(m.tr))
}

// fnBar lays out function-key hints across width columns in the Norton
// Commander style: keys in grey on black, labels in black on cyan, a plain
// space between every hint and a one-space indent from both edges. Each
// button's cyan background is extended with spaces on the right so the bar
// spans the whole width.
func fnBar(width int, keys []fnKey) string {
	if width <= 2 || len(keys) == 0 {
		return strings.Repeat(" ", max(width, 0))
	}
	inner := width - 2
	n := len(keys)
	avail := inner - (n - 1)
	var parts []string
	if avail >= n {
		seg := avail / n
		extra := avail % n
		for i, k := range keys {
			btn := fnKeySty.Render(k.key) + fnLabelSty.Render(k.label)
			target := seg
			if i == n-1 {
				target += extra
			}
			if w := lipgloss.Width(btn); w < target {
				btn += fnLabelSty.Render(strings.Repeat(" ", target-w))
			}
			parts = append(parts, btn)
		}
	} else {
		for _, k := range keys {
			parts = append(parts, fnKeySty.Render(k.key)+fnLabelSty.Render(k.label))
		}
	}
	return padDisplay(" "+strings.Join(parts, " "), width)
}

// viewerKeysFor builds the function-key bar shown at the bottom of the F3
// viewer in the session language. The wrap hint reflects the current soft-wrap
// state ("Wrap: on" / "Wrap: off") so the mode is always visible.
func viewerKeysFor(tr *i18n.Strings, wrap bool) []fnKey {
	wrapLabel := tr.VkWrapOff
	if wrap {
		wrapLabel = tr.VkWrapOn
	}
	return []fnKey{
		{"↑↓", tr.VkScroll},
		{"PgUp/PgDn", tr.VkPage},
		{"Home/End", tr.VkTopBottom},
		{"w", wrapLabel},
		{"Esc", tr.VkClose},
	}
}

// renderCommandLine draws the always-visible command line directly under the
// panels on a black background: the current path prompt of the active panel
// in light grey, then the input field with its blinking cursor. Any status
// message is appended after the input in red.
func (m *Model) renderCommandLine() string {
	m.cmdline.SetPrompt("")
	prompt := promptSty.Render(m.activePanel().currentDir() + ">")
	inputW := m.width - lipgloss.Width(prompt) - 2
	if inputW < 4 {
		inputW = 4
	}
	m.cmdline.SetWidth(inputW)

	line := prompt + " " + m.cmdline.View()
	if m.status != "" {
		avail := m.width - lipgloss.Width(line) - 1
		if avail > 0 {
			line += " " + errorStyle.Render(truncate(m.status, avail))
		}
	}
	return cmdBarSty.Render(padDisplay(line, max(m.width, 1)))
}

// renderPanel draws one panel: double border with the path title embedded in
// the top edge, file rows, a T-junction separator, the summary line and the
// bottom border. Total height: listHeight + 4 lines.
func (m *Model) renderPanel(p *panel, width int) string {
	innerW := width - 2
	border := inactiveBorderSty
	if p.active {
		border = activeBorderSty
	}

	lines := []string{m.panelLine(m.renderPanelTop(p, innerW, border))}
	rows := p.rows()
	start := 0
	if p.cursor >= m.listHeight() {
		start = p.cursor - m.listHeight() + 1
	}
	end := start + m.listHeight()
	if end > len(rows) {
		end = len(rows)
	}
	for i := start; i < end; i++ {
		lines = append(lines, m.renderRow(p, rows[i], i == p.cursor, innerW, border))
	}
	for len(lines) < m.listHeight()+1 {
		lines = append(lines, m.panelLine(border.Render("║"+strings.Repeat(" ", innerW)+"║")))
	}
	lines = append(lines,
		m.panelLine(border.Render("╟"+strings.Repeat("─", innerW)+"╢")),
		m.renderSummary(p, innerW, border),
		m.panelLine(border.Render("╚"+strings.Repeat("═", innerW)+"╝")),
	)
	return strings.Join(lines, "\n")
}

// panelLine paints a panel border line on the deep blue background so no
// terminal-black gaps remain between the border glyphs.
func (m *Model) panelLine(s string) string {
	return restoreBG(panelBgSty.Render(s), pal.Background)
}

// restoreBG re-applies the background color after every SGR reset inside a
// rendered line. Nested lipgloss Style.Render calls terminate with "\x1b[m",
// which clears ALL SGR state including the outer background — without this
// fix everything after the first inner reset falls back to the terminal's
// default black background (black-on-black text on the cursor row).
func restoreBG(line, bg string) string {
	if !strings.Contains(line, "\x1b[m") {
		return line
	}
	return strings.ReplaceAll(line, "\x1b[m", "\x1b["+bgCode(bg)+"m") + "\x1b[m"
}

// bgCode converts an ANSI color index (0-15) to its background SGR parameter:
// 0-7 -> 40-47, 8-15 -> 100-107. A bare index like "4" is NOT a background
// code (SGR 4 is blink), so the conversion is mandatory.
func bgCode(bg string) string {
	i, err := strconv.Atoi(bg)
	if err != nil || i < 0 || i > 15 {
		return "44"
	}
	if i < 8 {
		return strconv.Itoa(40 + i)
	}
	return strconv.Itoa(100 + i - 8)
}

// renderPanelTop draws the top border with the panel title embedded. The
// title of the active panel is inverted (black on cyan), as in NC.
func (m *Model) renderPanelTop(p *panel, innerW int, border lipgloss.Style) string {
	title := p.title()
	maxTitle := innerW - 4
	if maxTitle < 1 {
		maxTitle = 1
	}
	title = truncate(title, maxTitle)

	titleSty := inactiveTitleSty
	if p.active {
		titleSty = activeTitleSty
	}
	// The title and the spaces around it share the title background so the
	// title bar reads as one solid inverted segment.
	titleStr := titleSty.Render(" " + title + " ")

	fill := innerW - lipgloss.Width(titleStr)
	if fill < 0 {
		fill = 0
	}
	leftFill := fill / 2
	rightFill := fill - leftFill
	// Every border segment is wrapped in the border style separately: the
	// embedded title carries its own SGR state, so the fill after it must
	// re-apply the border foreground to keep all four sides the same color.
	return border.Render("╔"+strings.Repeat("═", leftFill)) + titleStr + border.Render(strings.Repeat("═", rightFill)+"╗")
}

// renderRow draws a single file row inside the panel borders.
func (m *Model) renderRow(p *panel, r row, isCursor bool, innerW int, border lipgloss.Style) string {
	content := m.renderRowContent(p, r, isCursor, innerW)
	// Only the active panel gets the bright cyan cursor fill, and it covers
	// the inner content only: the border columns keep the panel background
	// so the cursor never overlaps the frame. The inactive panel keeps the
	// plain panel background so the focus is unmistakable.
	if isCursor && p.active {
		inner := restoreBG(lipgloss.NewStyle().Background(lipgloss.Color(pal.CursorBg)).Render(content), pal.CursorBg)
		return restoreBG(panelBgSty.Render(border.Render("║")+inner+border.Render("║")), pal.Background)
	}
	return restoreBG(panelBgSty.Render(border.Render("║")+content+border.Render("║")), pal.Background)
}

// renderRowContent builds the visible content of one row, padded to innerW.
func (m *Model) renderRowContent(p *panel, r row, isCursor bool, innerW int) string {
	cursorSty := cursorTextSty
	if !p.active {
		cursorSty = idleCursorTextSty
	}
	// Entries without the leading directory slash (regular files and "..")
	// are indented by one space so every entry name starts in the same
	// column: directories spend that column on their "/" marker.
	indent := ""
	if r.isUp || !r.entry.IsDir {
		indent = " "
	}

	var name string
	if r.isUp {
		name = styledName("..", r.entry, isCursor, cursorSty)
	} else if !isCursor && p.selected[r.entry.Name] {
		name = selectedStyle.Render(r.entry.Name + " *")
	} else {
		name = styledName(r.entry.Name, r.entry, isCursor, cursorSty)
	}

	info := fmt.Sprintf("%8s  %16s", formatSize(r.entry.Size), r.entry.ModTime.Format("02.01.06 15:04"))
	infoSty := fileStyle
	if isCursor {
		infoSty = cursorSty
	}
	infoStr := infoSty.Render(info)

	gap := innerW - lipgloss.Width(indent) - lipgloss.Width(name) - lipgloss.Width(infoStr)
	if gap < 1 {
		gap = 1
	}
	line := indent + name + strings.Repeat(" ", gap) + infoStr
	return padDisplay(line, innerW)
}

// styledName renders the entry name with the palette color for its kind.
// cursorSty is the style used for the cursor row (black on the active
// panel, muted blue on the inactive one).
func styledName(name string, e fs.FileEntry, isCursor bool, cursorSty lipgloss.Style) string {
	if isCursor {
		return cursorSty.Render(displayName(name, e))
	}
	switch {
	case e.IsDir:
		return dirStyle.Render(displayName(name, e))
	case isArchiveFile(name):
		return archiveStyle.Render(name)
	case e.Mode&0o111 != 0:
		return exeStyle.Render(name)
	default:
		return fileStyle.Render(name)
	}
}

// displayName prefixes directory names with a leading slash, as in the
// classic NC file panels. The ".." parent entry keeps its plain form.
func displayName(name string, e fs.FileEntry) string {
	if e.IsDir && name != ".." && !strings.HasPrefix(name, "/") {
		return "/" + name
	}
	return name
}

// renderSummary draws the bottom summary line of a panel: the number of
// selected items, or the name, size and permissions of the cursor entry.
func (m *Model) renderSummary(p *panel, innerW int, border lipgloss.Style) string {
	text := ""
	if len(p.selected) > 0 {
		text = fmt.Sprintf(m.tr.SelectedCount, len(p.selected))
	} else if r, ok := p.currentRow(); ok {
		if r.isUp {
			text = ".."
		} else {
			text = fmt.Sprintf("%s  %s  %s", r.entry.Name, formatSize(r.entry.Size), r.entry.Mode.String())
		}
	}
	text = truncate(text, innerW)
	content := fileStyle.Render(text)
	content = padDisplay(content, innerW)
	return restoreBG(panelBgSty.Render(border.Render("║")+content+border.Render("║")), pal.Background)
}

// formatSize renders a human-readable file size.
func formatSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit && exp < 3; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(size)/float64(div), "KMGT"[exp])
}

// clipANSI truncates s to width display columns, copying escape sequences
// verbatim so their control bytes are never counted as display width.
func clipANSI(s string, width int) string {
	var b strings.Builder
	w := 0
	i := 0
	for i < len(s) {
		if s[i] == 0x1b {
			// CSI: ESC '[' + parameter bytes (0x30-0x3F) + final byte
			// (0x40-0x7E); any other escape is two bytes. The whole
			// sequence is copied verbatim and never counted as width.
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

// truncate clips s to width display columns, marking the cut with an ellipsis.
func truncate(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	return clipANSI(s, width-1) + "…"
}

// padDisplay pads s with spaces up to width display columns.
func padDisplay(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

// renderModal draws the active modal dialog centered on screen. The viewer
// is the exception: it fills the whole terminal.
func (m *Model) renderModal() string {
	mod := m.modal
	if mod.kind == modalViewer {
		return m.renderViewer(mod)
	}
	var inner string
	switch mod.kind {
	case modalFilter:
		inner = fmt.Sprintf("%s\n%s", titleStyle.Render(mod.title), mod.input.View())
	case modalInput:
		inner = fmt.Sprintf("%s\n%s", titleStyle.Render(mod.title), mod.input.View())
	case modalConfirm:
		inner = fmt.Sprintf("%s\n%s\n(y/n)", titleStyle.Render(mod.title), mod.prompt)
	case modalHelp:
		inner = fmt.Sprintf("%s\n\n%s", titleStyle.Render(mod.title), mod.helpBody)
	case modalMenu:
		inner = fmt.Sprintf("%s\n%s", titleStyle.Render(mod.title), renderMenuItems(mod))
	case modalNone:
		inner = ""
	}
	return m.fitScreen(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modalStyle.Render(inner)))
}

// fitScreen enforces the exact terminal dimensions: content is clipped to
// m.height lines and m.width columns, then padded to fill the screen exactly,
// so View() never exceeds the size reported by tea.WindowSizeMsg.
func (m *Model) fitScreen(content string) string {
	if m.width <= 0 || m.height <= 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	if len(lines) > m.height {
		lines = lines[:m.height]
	}
	for i := range lines {
		lines[i] = clipLine(lines[i], m.width)
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Left, lipgloss.Top, strings.Join(lines, "\n"))
}

// clipLine cuts s to at most width display columns.
func clipLine(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	return clipANSI(s, width)
}

// renderViewer draws the F3 viewer full-screen without a frame: a green title
// line with the file name on top, the viewport on the blue background and the
// function-key bar at the bottom.
func (m *Model) renderViewer(mod *modalState) string {
	bgSty := lipgloss.NewStyle().Background(lipgloss.Color(pal.Background))
	titleSty := lipgloss.NewStyle().
		Foreground(lipgloss.Color(pal.FnLabelFg)).
		Background(lipgloss.Color(pal.FnLabelBg))
	w := max(m.width, 20)

	lines := []string{titleSty.Render(padDisplay(clipLine(" "+mod.title, w), w))}
	for _, line := range strings.Split(mod.viewport.View(), "\n") {
		lines = append(lines, bgSty.Render(padDisplay(line, w)))
	}
	lines = append(lines, bgSty.Render(padDisplay(fnBar(w, viewerKeysFor(m.tr, mod.viewport.SoftWrap)), w)))
	return m.fitScreen(strings.Join(lines, "\n"))
}

// renderMenuItems draws the F2 menu with the cursor entry inverted.
func renderMenuItems(mod *modalState) string {
	lines := make([]string, 0, len(mod.menuItems))
	for i, item := range mod.menuItems {
		if i == mod.menuCursor {
			lines = append(lines, "▶ "+lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(pal.CursorText)).Background(lipgloss.Color(pal.CursorBg)).Render(item.label))
		} else {
			lines = append(lines, "  "+item.label)
		}
	}
	return strings.Join(lines, "\n")
}
