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
	// Panel titles are strictly black on light grey for the active panel and
	// light blue on blue for the inactive one, so both read with high contrast.
	activeTitleSty   = lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("7"))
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

	// Top menu bar (F9): teal background with white text; the open section
	// and the selected dropdown item are inverted (white on black).
	menuBarSty    = lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Background(lipgloss.Color("6"))
	menuBarActSty = lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Background(lipgloss.Color("0"))
	menuBoxSty    = lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Background(lipgloss.Color("6"))
	menuSelSty    = lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Background(lipgloss.Color("0"))
	menuAccelSty  = lipgloss.NewStyle().Foreground(lipgloss.Color("11")).Background(lipgloss.Color("6"))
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
// border), so the two panels together occupy exactly m.height - 3 lines.
// The remaining three lines are the top menu bar, the command line and the
// function-key bar: menu (1) + panels (H-3) + command line (1) + F-key bar
// (1) = H, never more.
func (m *Model) listHeight() int {
	h := m.height - 7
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
	// Mouse control: clicks select panel rows and menu sections, the wheel
	// scrolls lists and the viewer. Cell motion is enough for both.
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// renderMenuBar draws the top menu bar: the five sections across the full
// width on a teal background with white text; the open section is inverted.
func (m *Model) renderMenuBar() string {
	sections := m.menuSections()
	var parts []string
	for i, s := range sections {
		sty := menuBarSty
		if m.menuOpen && i == m.menuSection {
			sty = menuBarActSty
		}
		parts = append(parts, sty.Render(" "+s.title+" "))
	}
	line := strings.Join(parts, menuBarSty.Render(" "))
	if gap := m.width - lipgloss.Width(line); gap > 0 {
		line += menuBarSty.Render(strings.Repeat(" ", gap))
	}
	return line
}

// menuSectionX returns the column where a top-menu section starts.
func menuSectionX(names []string, idx int) int {
	x := 0
	for i := 0; i < idx && i < len(names); i++ {
		x += lipgloss.Width(" "+names[i]+" ") + 1
	}
	return x
}

// renderMain renders the top menu bar and the two-panel layout without an
// open modal. When the F9 dropdown is open it is overlaid on the panel area,
// keeping the screen dimensions intact.
func (m *Model) renderMain() string {
	w := m.panelWidth()
	left := m.renderPanel(m.panels[0], w)
	right := m.renderPanel(m.panels[1], w)

	body := lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	bodyLines := m.overlayDropdown(strings.Split(body, "\n"))
	lines := make([]string, 0, m.height)
	lines = append(lines, m.renderMenuBar())
	lines = append(lines, bodyLines...)
	lines = append(lines, m.renderCommandLine(), m.renderHelpBar())
	return m.fitScreen(strings.Join(lines, "\n"))
}

// renderDropdown draws the open dropdown: a single-line white frame on the
// teal background with separators, one row per item (the first letter of the
// label in yellow on teal, the hotkey right-aligned) and the selected item
// inverted white-on-black.
func (m *Model) renderDropdown(sec menuSection) []string {
	innerW := 0
	for _, it := range sec.items {
		w := lipgloss.Width(it.label)
		if it.hotkey != "" {
			w += 2 + lipgloss.Width(it.hotkey)
		}
		if w > innerW {
			innerW = w
		}
	}
	if innerW < 16 {
		innerW = 16
	}
	rows := []string{menuBoxSty.Render("┌" + strings.Repeat("─", innerW) + "┐")}
	for i, it := range sec.items {
		if it.sep {
			rows = append(rows, menuBoxSty.Render("├"+strings.Repeat("─", innerW)+"┤"))
			continue
		}
		if i == m.menuCursor {
			rows = append(rows, menuBoxSty.Render("│")+menuSelSty.Render(padDisplay(plainItemText(it, innerW), innerW))+menuBoxSty.Render("│"))
			continue
		}
		rows = append(rows, menuBoxSty.Render("│")+m.menuItemText(it, innerW)+menuBoxSty.Render("│"))
	}
	rows = append(rows, menuBoxSty.Render("└"+strings.Repeat("─", innerW)+"┘"))
	return rows
}

// plainItemText builds the plain text of one dropdown item: the label and,
// when present, the hotkey right-aligned before the frame border.
func plainItemText(it menuItem, innerW int) string {
	if it.hotkey == "" {
		return padDisplay(it.label, innerW)
	}
	gap := innerW - lipgloss.Width(it.label) - lipgloss.Width(it.hotkey)
	if gap < 1 {
		gap = 1
	}
	return it.label + strings.Repeat(" ", gap) + it.hotkey
}

// menuItemText builds one dropdown item content padded to innerW columns:
// the first letter of the label in yellow on teal, the rest white on teal.
func (m *Model) menuItemText(it menuItem, innerW int) string {
	if r, size := utf8.DecodeRuneInString(it.label); r != utf8.RuneError && size > 0 {
		label := menuAccelSty.Render(string(r)) + menuBarSty.Render(it.label[size:])
		if it.hotkey == "" {
			gap := innerW - lipgloss.Width(it.label)
			if gap < 0 {
				gap = 0
			}
			return label + menuBarSty.Render(strings.Repeat(" ", gap))
		}
		gap := innerW - lipgloss.Width(it.label) - lipgloss.Width(it.hotkey)
		if gap < 1 {
			gap = 1
		}
		return label + menuBarSty.Render(strings.Repeat(" ", gap)) + menuBarSty.Render(it.hotkey)
	}
	return padDisplay(it.label, innerW)
}

// dropdownGeometry computes the rows of the open F9 dropdown box and the
// column it is drawn at, trimmed to fit bodyH body lines. ok is false when no
// dropdown is open or the panel area is too small. The renderer and the mouse
// hit-testing share it so both always agree on the box geometry.
func (m *Model) dropdownGeometry(bodyH int) (box []string, x int, ok bool) {
	if !m.menuOpen || m.width <= 0 || m.height <= 0 {
		return nil, 0, false
	}
	sections := m.menuSections()
	if m.menuSection < 0 || m.menuSection >= len(sections) {
		return nil, 0, false
	}
	names := make([]string, len(sections))
	for i, s := range sections {
		names[i] = s.title
	}
	box = m.renderDropdown(sections[m.menuSection])
	boxW := lipgloss.Width(box[0])
	maxH := bodyH
	if maxH < 2 {
		return nil, 0, false
	}
	if len(box) > maxH {
		trimmed := make([]string, 0, maxH)
		trimmed = append(trimmed, box[0])
		middle := box[1 : len(box)-1]
		if len(middle) > maxH-2 {
			middle = middle[:maxH-2]
		}
		trimmed = append(trimmed, middle...)
		trimmed = append(trimmed, box[len(box)-1])
		box = trimmed
	}
	x = menuSectionX(names, m.menuSection)
	if x > m.width-boxW {
		x = m.width - boxW
	}
	if x < 0 {
		x = 0
	}
	return box, x, true
}

// overlayDropdown draws the open F9 dropdown over the panel lines, keeping
// the screen dimensions intact: the box replaces the covered cells and the
// remaining part of each line is preserved behind it.
func (m *Model) overlayDropdown(lines []string) []string {
	box, x, ok := m.dropdownGeometry(len(lines))
	if !ok {
		return lines
	}
	boxW := lipgloss.Width(box[0])
	for r, row := range box {
		y := r
		if y >= len(lines) {
			break
		}
		line := padDisplay(lines[y], m.width)
		lines[y] = clipANSI(line, x) + row + dropANSI(line, x+boxW)
	}
	return lines
}

// dropANSI drops the first n display columns from s, copying escape sequences
// verbatim. The SGR state active at the cut (foreground, background, bold) is
// re-emitted so the remainder keeps its colors instead of falling back to the
// terminal default.
func dropANSI(s string, n int) string {
	var b strings.Builder
	w := 0
	fg, bg := "", ""
	bold := false
	restored := false
	i := 0
	for i < len(s) {
		if s[i] == 0x1b {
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
			seq := s[i:j]
			if strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m") {
				fg, bg, bold = applySGR(seq[2:len(seq)-1], fg, bg, bold)
			}
			if w >= n && !restored {
				restored = true
				if p := sgrParams(fg, bg, bold); p != "" {
					b.WriteString("\x1b[" + p + "m")
				}
			}
			b.WriteString(seq)
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		rw := lipgloss.Width(string(r))
		if w >= n {
			if !restored {
				restored = true
				if p := sgrParams(fg, bg, bold); p != "" {
					b.WriteString("\x1b[" + p + "m")
				}
			}
			b.WriteString(s[i : i+size])
			w += rw
			i += size
			continue
		}
		w += rw
		i += size
	}
	return b.String()
}

// applySGR updates the tracked SGR state with the parameters of one SGR
// sequence: 0 resets everything, 1 turns bold on, 22 off, 39/49 reset fg/bg.
func applySGR(params string, fg, bg string, bold bool) (string, string, bool) {
	for _, p := range strings.Split(params, ";") {
		if p == "" {
			continue
		}
		switch {
		case p == "0":
			fg, bg, bold = "", "", false
		case p == "1":
			bold = true
		case p == "22":
			bold = false
		case p == "39":
			fg = ""
		case p == "49":
			bg = ""
		case (p >= "30" && p <= "37") || (p >= "90" && p <= "97"):
			fg = p
		case (p >= "40" && p <= "47") || (p >= "100" && p <= "107"):
			bg = p
		}
	}
	return fg, bg, bold
}

// sgrParams builds the SGR parameter list of the tracked state, empty when no
// state is active.
func sgrParams(fg, bg string, bold bool) string {
	p := fg
	if bg != "" {
		if p != "" {
			p += ";"
		}
		p += bg
	}
	if bold {
		if p != "" {
			p += ";"
		}
		p += "1"
	}
	return p
}

// renderHelpBar draws the bottom function-key bar of the main screen.
func (m *Model) renderHelpBar() string {
	return fnBar(m.width, fnKeysFor(m.tr))
}

// fnBtn is one rendered button of the function-key bar together with the
// screen columns it occupies, so mouse clicks can be hit-tested against it.
type fnBtn struct {
	text   string
	x0, x1 int // [x0, x1)
}

// fnBarButtons lays out function-key hints across width columns in the Norton
// Commander style: keys in grey on black, labels in black on cyan, a plain
// space between every hint and a one-space indent from both edges. Each
// button's cyan background is extended with spaces on the right so the bar
// spans the whole width. The returned column ranges match the rendered text
// exactly, which lets handleMouseClick run the clicked hint.
func fnBarButtons(width int, keys []fnKey) []fnBtn {
	if width <= 2 || len(keys) == 0 {
		return nil
	}
	inner := width - 2
	n := len(keys)
	avail := inner - (n - 1)
	btns := make([]fnBtn, 0, n)
	x := 1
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
			w := lipgloss.Width(btn)
			btns = append(btns, fnBtn{text: btn, x0: x, x1: x + w})
			x += w + 1
		}
	} else {
		for _, k := range keys {
			btn := fnKeySty.Render(k.key) + fnLabelSty.Render(k.label)
			w := lipgloss.Width(btn)
			btns = append(btns, fnBtn{text: btn, x0: x, x1: x + w})
			x += w + 1
		}
	}
	return btns
}

// fnBar lays out the function-key bar as a single line of width columns.
func fnBar(width int, keys []fnKey) string {
	btns := fnBarButtons(width, keys)
	if len(btns) == 0 {
		return strings.Repeat(" ", max(width, 0))
	}
	parts := make([]string, len(btns))
	for i, b := range btns {
		parts[i] = b.text
	}
	return padDisplay(" "+strings.Join(parts, " "), width)
}

// viewerKeysFor builds the function-key bar shown at the bottom of the F3
// viewer in the session language. The wrap hint reflects the current soft-wrap
// state ("Wrap: on" / "Wrap: off") so the mode is always visible. For
// Markdown files an extra "m" hint shows the markup mode state (rendered or
// raw text) so the toggle is discoverable in both directions.
func viewerKeysFor(tr *i18n.Strings, wrap, mdFile, mdOn bool) []fnKey {
	wrapLabel := tr.VkWrapOff
	if wrap {
		wrapLabel = tr.VkWrapOn
	}
	keys := []fnKey{
		{"↑↓", tr.VkScroll},
		{"PgUp/PgDn", tr.VkPage},
		{"Home/End", tr.VkTopBottom},
		{"w", wrapLabel},
	}
	if mdFile {
		label := tr.VkMdOff
		if mdOn {
			label = tr.VkMdOn
		}
		keys = append(keys, fnKey{"m", label})
	}
	return append(keys, fnKey{"Esc", tr.VkClose})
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
		lines = append(lines, m.panelLine(border.Render("│"+strings.Repeat(" ", innerW)+"│")))
	}
	lines = append(lines,
		m.panelLine(border.Render("├"+strings.Repeat("─", innerW)+"┤")),
		m.renderSummary(p, innerW, border),
		m.panelLine(border.Render("└"+strings.Repeat("─", innerW)+"┘")),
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
	maxTitle := innerW - 6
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

	fill := innerW - lipgloss.Width(titleStr) - 1
	if fill < 0 {
		fill = 0
	}
	// The top border runs straight from the corner into the title: ┌─ title ───┐;
	// every border segment is wrapped in the border style separately: the
	// embedded title carries its own SGR state, so the fill after it must
	// re-apply the border foreground to keep all four sides the same color.
	return border.Render("┌─") + titleStr + border.Render(strings.Repeat("─", fill)+"┐")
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
		return restoreBG(panelBgSty.Render(border.Render("│")+inner+border.Render("│")), pal.Background)
	}
	return restoreBG(panelBgSty.Render(border.Render("│")+content+border.Render("│")), pal.Background)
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
	indentW := lipgloss.Width(indent)

	info := fmt.Sprintf("%8s  %16s", formatSize(r.entry.Size), r.entry.ModTime.Format("02.01.06 15:04"))
	infoSty := fileStyle
	if isCursor {
		infoSty = cursorSty
	}
	infoStr := infoSty.Render(info)
	infoW := lipgloss.Width(infoStr)

	// The short list format hides the size/date info column entirely; the
	// full format is also dropped on very narrow panels where the info
	// column plus the mandatory space would leave nothing for the name.
	if !p.listFull || innerW-indentW-infoW < 2 {
		maxName := innerW - indentW
		if maxName < 1 {
			maxName = 1
		}
		return padDisplay(indent+m.styledRowName(p, r, isCursor, cursorSty, maxName), innerW)
	}

	// Leave at least one space between the name and the info column; long
	// names are clipped with an ellipsis so they never break the panel frame.
	maxName := innerW - indentW - 1 - infoW
	name := m.styledRowName(p, r, isCursor, cursorSty, maxName)
	gap := innerW - indentW - lipgloss.Width(name) - infoW
	if gap < 1 {
		gap = 1
	}
	line := indent + name + strings.Repeat(" ", gap) + infoStr
	return padDisplay(line, innerW)
}

// styledRowName renders the entry name of one row clipped to maxW display
// columns with a trailing ellipsis, so long file or directory names never
// overflow the panel. Styling is applied after the clip: the ellipsis and
// the name share the kind color of the entry.
func (m *Model) styledRowName(p *panel, r row, isCursor bool, cursorSty lipgloss.Style, maxW int) string {
	e := r.entry
	if r.isUp {
		name := ".."
		if lipgloss.Width(name) > maxW {
			name = truncate(name, maxW)
		}
		return styledName(name, e, isCursor, cursorSty)
	}
	if !isCursor && p.selected[e.Name] {
		name := e.Name + " *"
		if lipgloss.Width(name) > maxW {
			name = truncate(name, maxW)
		}
		return selectedStyle.Render(name)
	}
	// Directories spend one column on the leading "/" marker: reserve it
	// before clipping so the styled result never exceeds maxW columns.
	prefix := ""
	if e.IsDir && e.Name != ".." {
		prefix = "/"
	}
	avail := maxW - lipgloss.Width(prefix)
	if avail < 1 {
		avail = 1
	}
	name := e.Name
	if lipgloss.Width(name) > avail {
		name = truncate(name, avail)
	}
	return styledName(prefix+name, e, isCursor, cursorSty)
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
	return restoreBG(panelBgSty.Render(border.Render("│")+content+border.Render("│")), pal.Background)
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
	// restoreBG keeps the blue canvas alive after every markup style reset,
	// so rendered Markdown spans do not punch black holes into the line.
	for _, line := range strings.Split(mod.viewport.View(), "\n") {
		lines = append(lines, bgSty.Render(padDisplay(restoreBG(line, pal.Background), w)))
	}
	lines = append(lines, bgSty.Render(padDisplay(fnBar(w, viewerKeysFor(m.tr, mod.viewport.SoftWrap, mod.isMarkdown, mod.mdMode)), w)))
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
