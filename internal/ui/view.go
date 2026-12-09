package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Styles for the interface.
var (
	titleStyle       = lipgloss.NewStyle().Bold(true)
	activePanelSty   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86"))
	inactivePanelSty = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	cursorStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	dirStyle         = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	selectedStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	statusStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	errorStyle       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	helpStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	modalStyle       = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("39")).
				Padding(0, 2)
)

const helpLine = "1Help 2Menu 3View 4Edit 5Copy 6RenMov 7Mkdir 8Delete 10Quit"

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// panelWidth returns the width of one panel in terminal columns.
func (m *Model) panelWidth() int {
	w := m.width / 2
	if w < 20 {
		w = 20
	}
	return w
}

// listHeight returns the number of file rows visible per panel.
func (m *Model) listHeight() int {
	h := m.height - 5 // title + status + help + command line + 1 spare
	if h < 3 {
		h = 3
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

	status := m.status
	statusLine := statusStyle.Render(status)
	if m.status != "" {
		statusLine = errorStyle.Render(status)
	}
	help := helpStyle.Render(helpLine)
	return fmt.Sprintf("%s\n%s\n%s\n%s", body, statusLine, help, m.renderCommandLine())
}

// renderCommandLine draws the bottom command line: the input when active
// (Ctrl+A), otherwise the current path prompt like in mc.
func (m *Model) renderCommandLine() string {
	if m.cmdlineActive {
		return m.cmdline.View()
	}
	return statusStyle.Render(m.activePanel().currentDir() + "$")
}

// renderPanel draws one panel with its title and file rows.
func (m *Model) renderPanel(p *panel, width int) string {
	var title string
	if p.active {
		title = activePanelSty.Render(p.title())
	} else {
		title = inactivePanelSty.Render(p.title())
	}

	rows := p.rows()
	start := 0
	if p.cursor >= m.listHeight() {
		start = p.cursor - m.listHeight() + 1
	}
	end := start + m.listHeight()
	if end > len(rows) {
		end = len(rows)
	}

	var lines []string
	lines = append(lines, title)
	for i := start; i < end; i++ {
		lines = append(lines, m.renderRow(p, rows[i], i == p.cursor, width))
	}
	for len(lines) < m.listHeight()+1 {
		lines = append(lines, strings.Repeat(" ", width))
	}
	return strings.Join(lines, "\n")
}

// renderRow draws a single file row.
func (m *Model) renderRow(p *panel, r row, isCursor bool, width int) string {
	marker := "  "
	if isCursor {
		marker = cursorStyle.Render("▶ ")
	}
	if r.isUp {
		name := dirStyle.Render("..")
		return truncate(marker+name, width)
	}

	name := r.entry.Name
	if p.selected[name] {
		name = selectedStyle.Render(name + " *")
	} else if r.entry.IsDir {
		name = dirStyle.Render(name + "/")
	}

	info := formatSize(r.entry.Size)
	date := r.entry.ModTime.Format("02.01.06 15:04")
	right := fmt.Sprintf("%8s  %16s", info, date)
	gap := width - lipgloss.Width(marker) - lipgloss.Width(name) - len(right)
	if gap < 1 {
		gap = 1
	}
	return truncate(marker+name+strings.Repeat(" ", gap)+right, width)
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

// truncate clips s to width display columns.
func truncate(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > width-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String() + "…"
}

// renderModal draws the active modal dialog.
func (m *Model) renderModal() string {
	mod := m.modal
	var inner string
	switch mod.kind {
	case modalViewer:
		inner = fmt.Sprintf("%s\n\n%s", titleStyle.Render(mod.title), mod.viewport.View())
	case modalFilter:
		inner = fmt.Sprintf("%s\n%s", titleStyle.Render(mod.title), mod.input.View())
	case modalInput:
		inner = fmt.Sprintf("%s\n%s", titleStyle.Render(mod.title), mod.input.View())
	case modalConfirm:
		inner = fmt.Sprintf("%s\n%s\n(y/n)", titleStyle.Render(mod.title), mod.prompt)
	case modalNone:
		inner = ""
	}
	return modalStyle.Render(inner)
}
