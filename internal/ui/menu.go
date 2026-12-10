package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

// menuItem is one selectable row of the F9 dropdown. Separator rows carry
// label "---" with sep set and are never selectable.
type menuItem struct {
	label  string
	hotkey string // right-aligned hint before the frame border, "" if none
	sep    bool
	run    func() tea.Cmd
}

// menuSection is one dropdown of the top menu bar.
type menuSection struct {
	title string
	items []menuItem
}

// menuSections builds the five F9 sections in the session language. The
// first and last sections act on the left and right panel; the File section
// acts on the active panel; Command and Options are global.
func (m *Model) menuSections() []menuSection {
	return []menuSection{
		m.panelSection(0),
		m.fileSection(),
		m.commandSection(),
		m.optionsSection(),
		m.panelSection(1),
	}
}

// notSup builds a run function reporting that an item is not implemented in
// this version.
func (m *Model) notSup(label string) func() tea.Cmd {
	return func() tea.Cmd {
		m.status = label + ": " + m.tr.MnNotSupported
		return nil
	}
}

// reload reloads panel p and reports the outcome on the status line.
func (m *Model) reload(p *panel) tea.Cmd {
	if err := p.load(); err != nil {
		m.status = err.Error()
	} else {
		m.status = ""
	}
	return nil
}

// sortName returns the localized label of a sort mode.
func (m *Model) sortName(mode int) string {
	switch mode {
	case 1:
		return m.tr.MnSortExt
	case 2:
		return m.tr.MnSortSize
	case 3:
		return m.tr.MnSortDate
	default:
		return m.tr.MnSortName
	}
}

// panelSection builds the "Left panel"/"Right panel" dropdown of panel i.
func (m *Model) panelSection(i int) menuSection {
	p := m.panels[i]
	title := m.tr.MenuLeftPanel
	if i == 1 {
		title = m.tr.MenuRightPanel
	}
	return menuSection{
		title: title,
		items: []menuItem{
			{label: m.tr.MnListFiles},
			{label: m.tr.MnQuickView, hotkey: "C-x q", run: func() tea.Cmd {
				m.setActive(i)
				if err := m.openViewer(); err != nil {
					m.status = err.Error()
				} else {
					m.status = ""
				}
				return nil
			}},
			{label: m.tr.MnInfo, hotkey: "C-x i", run: func() tea.Cmd {
				m.setActive(i)
				m.showInfo(p)
				return nil
			}},
			{label: m.tr.MnTree, run: func() tea.Cmd {
				m.setActive(i)
				m.openTreeModal(p)
				return nil
			}},
			{label: "---", sep: true},
			{label: m.tr.MnListFormat, run: func() tea.Cmd {
				p.listFull = !p.listFull
				name := m.tr.MnFormatShort
				if p.listFull {
					name = m.tr.MnFormatFull
				}
				m.status = m.tr.MnListFormat + ": " + name
				return nil
			}},
			{label: m.tr.MnSortOrder, run: func() tea.Cmd {
				p.sortMode = (p.sortMode + 1) % 4
				cmd := m.reload(p)
				m.status = m.tr.MnSortOrder + ": " + m.sortName(p.sortMode)
				return cmd
			}},
			{label: m.tr.MnFilterItem, run: func() tea.Cmd {
				m.setActive(i)
				m.openFilterModal()
				return nil
			}},
			{label: m.tr.MnEncoding, hotkey: "M-e", run: m.notSup(m.tr.MnEncoding)},
			{label: "---", sep: true},
			{label: m.tr.MnRefresh, hotkey: "C-r", run: func() tea.Cmd {
				m.setActive(i)
				return m.reload(p)
			}},
		},
	}
}

// fileSection builds the "File" dropdown acting on the active panel.
func (m *Model) fileSection() menuSection {
	return menuSection{
		title: m.tr.MenuFile,
		items: []menuItem{
			{label: m.tr.MnViewItem, hotkey: "F3", run: func() tea.Cmd {
				if err := m.openViewer(); err != nil {
					m.status = err.Error()
				} else {
					m.status = ""
				}
				return nil
			}},
			{label: m.tr.MnEditItem, hotkey: "F4", run: func() tea.Cmd {
				if err := m.openEditor(); err != nil {
					m.status = err.Error()
				} else {
					m.status = ""
				}
				return nil
			}},
			{label: m.tr.MnCopyItem, hotkey: "F5", run: func() tea.Cmd {
				m.openCopyModal()
				return nil
			}},
			{label: m.tr.MnRenameItem, hotkey: "F6", run: func() tea.Cmd {
				m.openRenameModal()
				return nil
			}},
			{label: m.tr.MnMkdirItem, hotkey: "F7", run: func() tea.Cmd {
				m.openMkdirModal()
				return nil
			}},
			{label: m.tr.MnDeleteItem, hotkey: "F8", run: func() tea.Cmd {
				m.openDeleteModal()
				return nil
			}},
			{label: "---", sep: true},
			{label: m.tr.MnQuitItem, hotkey: "F10", run: func() tea.Cmd {
				m.quitting = true
				return tea.Quit
			}},
		},
	}
}

// commandSection builds the "Command" dropdown.
func (m *Model) commandSection() menuSection {
	return menuSection{
		title: m.tr.MenuCommand,
		items: []menuItem{
			{label: m.tr.MnDirTree, run: func() tea.Cmd {
				m.openTreeModal(m.activePanel())
				return nil
			}},
			{label: m.tr.MnFileSearch, run: m.notSup(m.tr.MnFileSearch)},
			{label: m.tr.MnSwapPanels, hotkey: "C-u", run: func() tea.Cmd {
				m.swapPanels()
				return nil
			}},
			{label: m.tr.MnCompareDirs, run: m.notSup(m.tr.MnCompareDirs)},
			{label: "---", sep: true},
			{label: m.tr.MnToggleHidden, run: func() tea.Cmd {
				p := m.activePanel()
				p.showHidden = !p.showHidden
				return m.reload(p)
			}},
		},
	}
}

// optionsSection builds the "Options" dropdown; none of its entries are
// implemented yet, so every item reports the "not supported" status.
func (m *Model) optionsSection() menuSection {
	return menuSection{
		title: m.tr.MenuOptions,
		items: []menuItem{
			{label: m.tr.MnConfiguration, run: m.notSup(m.tr.MnConfiguration)},
			{label: m.tr.MnAppearance, run: m.notSup(m.tr.MnAppearance)},
			{label: m.tr.MnSaveSettings, run: m.notSup(m.tr.MnSaveSettings)},
		},
	}
}

// setActive makes panel i the active one.
func (m *Model) setActive(i int) {
	m.active = i
	m.panels[0].active = i == 0
	m.panels[1].active = i == 1
}

// swapPanels exchanges the two panels and keeps the active side.
func (m *Model) swapPanels() {
	m.panels[0], m.panels[1] = m.panels[1], m.panels[0]
	m.setActive(1 - m.active)
}

// openTopMenu opens the F9 dropdown on the section of the active panel.
func (m *Model) openTopMenu() {
	sections := m.menuSections()
	m.menuOpen = true
	if m.active == 1 {
		m.menuSection = len(sections) - 1
	} else {
		m.menuSection = 0
	}
	m.menuCursor = firstSelectableIndex(sections[m.menuSection])
}

// firstSelectableIndex returns the first non-separator item index.
func firstSelectableIndex(sec menuSection) int {
	for i, it := range sec.items {
		if !it.sep {
			return i
		}
	}
	return 0
}

// updateMenu routes keys while the F9 dropdown is open: F9/Esc close it,
// Left/Right switch sections, Up/Down (and vi keys) move the cursor over
// items skipping separators, Enter runs the selected item.
func (m *Model) updateMenu(keyMsg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	sections := m.menuSections()
	if m.menuSection < 0 || m.menuSection >= len(sections) {
		m.menuOpen = false
		return m, nil
	}
	sec := sections[m.menuSection]
	switch keyMsg.String() {
	case "f9", "esc":
		m.menuOpen = false
	case "left":
		m.menuSection = (m.menuSection + len(sections) - 1) % len(sections)
		m.menuCursor = firstSelectableIndex(sections[m.menuSection])
	case "right":
		m.menuSection = (m.menuSection + 1) % len(sections)
		m.menuCursor = firstSelectableIndex(sections[m.menuSection])
	case "up", "k":
		m.menuCursor = moveMenuCursor(sec.items, m.menuCursor, -1)
	case "down", "j":
		m.menuCursor = moveMenuCursor(sec.items, m.menuCursor, 1)
	case "enter":
		m.menuOpen = false
		if item := sec.items[m.menuCursor]; item.run != nil {
			return m, item.run()
		}
	}
	return m, nil
}

// moveMenuCursor steps the dropdown cursor by delta skipping separator rows,
// wrapping around the section.
func moveMenuCursor(items []menuItem, cur, delta int) int {
	n := len(items)
	if n == 0 {
		return 0
	}
	idx := cur
	for step := 0; step < n; step++ {
		idx = (idx + delta + n) % n
		if !items[idx].sep {
			return idx
		}
	}
	return cur
}

// childPath joins a child directory path in the terms of the panel filesystem.
func childPath(p *panel, dir, name string) string {
	if p.isArchive() {
		return joinVirtual(dir, name)
	}
	return filepath.Join(dir, name)
}

// openTreeModal opens a bounded directory tree of panel p in the viewer.
func (m *Model) openTreeModal(p *panel) {
	var b strings.Builder
	count := 0
	start := p.currentDir()
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if depth > 4 || count >= 400 {
			return
		}
		entries, err := p.fs.List(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !p.showHidden && strings.HasPrefix(e.Name, ".") {
				continue
			}
			count++
			b.WriteString(strings.Repeat("  ", depth))
			if e.IsDir {
				b.WriteString(e.Name + "/\n")
				walk(childPath(p, dir, e.Name), depth+1)
			} else {
				b.WriteString(e.Name + "\n")
			}
		}
	}
	walk(start, 0)
	if count >= 400 {
		b.WriteString("...\n")
	}
	vp := viewport.New(viewport.WithWidth(max(m.width, 10)), viewport.WithHeight(max(m.height-2, 3)))
	vp.SetContent(b.String())
	m.modal = &modalState{
		kind:     modalViewer,
		title:    fmt.Sprintf("%s: %s", m.tr.MnTree, start),
		viewport: vp,
	}
}

// showInfo opens the viewer with detailed information about the entry under
// the cursor of panel p (about the directory itself on the ".." row).
func (m *Model) showInfo(p *panel) {
	r, ok := p.currentRow()
	name := p.currentDir()
	var text string
	if !ok {
		text = name
	} else if r.isUp {
		name = p.currentDir()
		text = fmt.Sprintf("%s\n%d entries", p.currentDir(), len(p.entries))
	} else {
		e := r.entry
		name = e.Name
		text = fmt.Sprintf("%s\n%s\n%s\n%s", e.Name, formatSize(e.Size), e.Mode.String(), e.ModTime.Format("2006-01-02 15:04:05"))
	}
	vp := viewport.New(viewport.WithWidth(max(m.width, 10)), viewport.WithHeight(max(m.height-2, 3)))
	vp.SetContent(text)
	m.modal = &modalState{
		kind:     modalViewer,
		title:    fmt.Sprintf("%s: %s", m.tr.MnInfo, name),
		viewport: vp,
	}
}
