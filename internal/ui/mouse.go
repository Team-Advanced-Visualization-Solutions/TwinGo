package ui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// mouseStep is how many rows the panel cursor moves per wheel notch.
const mouseStep = 1

// handleMouse routes mouse events on the main screen: clicks on the menu bar
// open dropdown sections, clicks inside the open dropdown run items, clicks
// on panel rows move the cursor (a second click on the cursor row opens the
// entry) and wheel events scroll the panel or viewer under the pointer.
func (m *Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	mu := msg.Mouse()
	// Modals own the screen: only the viewer reacts, to wheel scrolling.
	if m.modal != nil {
		if m.modal.kind == modalViewer {
			if _, ok := msg.(tea.MouseWheelMsg); ok {
				m.modal.viewport, _ = m.modal.viewport.Update(msg)
			}
		}
		return m, nil
	}
	switch msg.(type) {
	case tea.MouseWheelMsg:
		return m.handleMouseWheel(mu)
	case tea.MouseClickMsg:
		if mu.Button != tea.MouseLeft {
			return m, nil
		}
		return m.handleMouseClick(mu)
	}
	return m, nil
}

// handleMouseWheel scrolls the open dropdown (when it is open) or the panel
// under the pointer. Wheel events over the menu bar, command line and help bar
// are ignored.
func (m *Model) handleMouseWheel(mu tea.Mouse) (tea.Model, tea.Cmd) {
	if m.menuOpen {
		sections := m.menuSections()
		if m.menuSection >= 0 && m.menuSection < len(sections) {
			switch mu.Button {
			case tea.MouseWheelUp:
				m.menuCursor = moveMenuCursor(sections[m.menuSection].items, m.menuCursor, -1)
			case tea.MouseWheelDown:
				m.menuCursor = moveMenuCursor(sections[m.menuSection].items, m.menuCursor, 1)
			}
		}
		return m, nil
	}
	if mu.Y < 1 || mu.Y > m.height-3 {
		return m, nil
	}
	idx, ok := m.panelAt(mu.X)
	if !ok {
		return m, nil
	}
	switch mu.Button {
	case tea.MouseWheelUp:
		m.panels[idx].moveCursor(-mouseStep)
	case tea.MouseWheelDown:
		m.panels[idx].moveCursor(mouseStep)
	}
	return m, nil
}

// handleMouseClick activates menu sections and dropdown items, and selects
// rows of the panel under the pointer. A second click on the cursor row opens
// the entry, mirroring the Enter key.
func (m *Model) handleMouseClick(mu tea.Mouse) (tea.Model, tea.Cmd) {
	// Menu bar: clicking the open section closes the dropdown, clicking any
	// other section opens it.
	if mu.Y == 0 {
		idx := m.menuSectionAt(mu.X)
		if idx < 0 {
			return m, nil
		}
		if m.menuOpen && idx == m.menuSection {
			m.menuOpen = false
			return m, nil
		}
		return m.openMenuSection(idx), nil
	}
	// Open dropdown: clicks inside the box run the item, clicks outside close it.
	if m.menuOpen {
		return m.handleDropdownClick(mu)
	}
	// Bottom function-key bar: clicking a hint runs the matching function key.
	if mu.Y == m.height-1 {
		return m.handleHelpBarClick(mu.X)
	}
	// Panel area: activate the panel under the pointer and move the cursor to
	// the clicked row.
	if mu.Y < 1 || mu.Y > m.height-3 {
		return m, nil
	}
	idx, ok := m.panelAt(mu.X)
	if !ok {
		return m, nil
	}
	m.setActive(idx)
	p := m.panels[idx]
	// Screen line 2 is the first file row; the panel top border sits on line 1.
	rowScreen := mu.Y - 2
	if rowScreen < 0 || rowScreen >= m.listHeight() {
		return m, nil
	}
	start := 0
	if p.cursor >= m.listHeight() {
		start = p.cursor - m.listHeight() + 1
	}
	rowIdx := start + rowScreen
	rows := p.rows()
	if rowIdx >= len(rows) {
		return m, nil
	}
	if rowIdx == p.cursor {
		if err := p.enter(); err != nil {
			m.status = err.Error()
		} else {
			m.status = ""
		}
		return m, nil
	}
	p.cursor = rowIdx
	return m, nil
}

// handleHelpBarClick runs the function key whose hint the click landed on.
// Clicks on the gaps between hints are ignored.
func (m *Model) handleHelpBarClick(x int) (tea.Model, tea.Cmd) {
	keys := fnKeysFor(m.tr)
	for i, b := range fnBarButtons(m.width, keys) {
		if x >= b.x0 && x < b.x1 && i < len(keys) {
			if code, ok := fnKeyCode(keys[i].key); ok {
				return m.handleKey(tea.KeyPressMsg{Code: code})
			}
		}
	}
	return m, nil
}

// fnKeyCode maps a help-bar key label ("1".."8", "10") to its function-key
// code. Labels outside that range are not clickable.
func fnKeyCode(label string) (rune, bool) {
	switch label {
	case "1":
		return tea.KeyF1, true
	case "2":
		return tea.KeyF2, true
	case "3":
		return tea.KeyF3, true
	case "4":
		return tea.KeyF4, true
	case "5":
		return tea.KeyF5, true
	case "6":
		return tea.KeyF6, true
	case "7":
		return tea.KeyF7, true
	case "8":
		return tea.KeyF8, true
	case "10":
		return tea.KeyF10, true
	}
	return 0, false
}

// handleDropdownClick runs the clicked dropdown item. Clicks outside the box,
// including its shadow, close the dropdown.
func (m *Model) handleDropdownClick(mu tea.Mouse) (tea.Model, tea.Cmd) {
	box, x, ok := m.dropdownGeometry(m.listHeight() + 4)
	if !ok {
		return m, nil
	}
	boxW := lipgloss.Width(box[0])
	// Box row r is pasted at body line r, i.e. at screen line r+1.
	r := mu.Y - 1
	if mu.X < x || mu.X >= x+boxW || r < 1 || r > len(box)-2 {
		m.menuOpen = false
		return m, nil
	}
	sections := m.menuSections()
	sec := sections[m.menuSection]
	itemIdx := r - 1
	if itemIdx < 0 || itemIdx >= len(sec.items) || sec.items[itemIdx].sep {
		return m, nil
	}
	m.menuCursor = itemIdx
	m.menuOpen = false
	if sec.items[itemIdx].run != nil {
		return m, sec.items[itemIdx].run()
	}
	return m, nil
}

// openMenuSection opens the dropdown of section idx with its cursor on the
// first selectable item.
func (m *Model) openMenuSection(idx int) *Model {
	sections := m.menuSections()
	m.menuOpen = true
	m.menuSection = idx
	m.menuCursor = firstSelectableIndex(sections[idx])
	return m
}

// panelAt returns the panel index covering column x, or false when x falls
// outside the panel area.
func (m *Model) panelAt(x int) (int, bool) {
	w := m.panelWidth()
	if x < 0 || x >= 2*w {
		return 0, false
	}
	if x < w {
		return 0, true
	}
	return 1, true
}

// menuSectionAt returns the menu bar section index covering column x, or -1
// when x falls outside the sections.
func (m *Model) menuSectionAt(x int) int {
	sections := m.menuSections()
	start := 0
	for i, s := range sections {
		w := lipgloss.Width(" " + s.title + " ")
		if x >= start && x < start+w {
			return i
		}
		start += w + 1
	}
	return -1
}
