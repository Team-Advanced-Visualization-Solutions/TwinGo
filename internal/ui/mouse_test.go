package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/a-silaev/twingo/internal/i18n"
)

// click builds a left mouse click at screen coordinates x, y.
func click(x, y int) tea.MouseClickMsg {
	return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}
}

// wheel builds a wheel event at screen coordinates x, y.
func wheel(x, y int, up bool) tea.MouseWheelMsg {
	button := tea.MouseWheelDown
	if up {
		button = tea.MouseWheelUp
	}
	return tea.MouseWheelMsg{X: x, Y: y, Button: button}
}

func TestMouseModeEnabledInView(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	v := m.View()
	if v.MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("main view must enable cell motion mouse mode, got %v", v.MouseMode)
	}
}

func TestMouseClickSelectsRowAndOpens(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})

	// Rows: 0 "..", 1 sub, 2 a.txt, 3 b.txt; row i is drawn at screen line 2+i.
	send(m, click(5, 3))
	r, ok := m.panels[0].currentRow()
	if !ok || r.isUp || r.entry.Name != "sub" {
		t.Fatalf("click must move the cursor to sub, got %+v ok=%v", r, ok)
	}
	// A second click on the cursor row opens the entry.
	send(m, click(5, 3))
	if got := filepath.Base(m.panels[0].currentDir()); got != "sub" {
		t.Fatalf("second click must open the directory, left panel is in %q", got)
	}
}

func TestMouseClickActivatesRightPanel(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})

	send(m, click(m.panelWidth()+2, 3))
	if m.active != 1 || !m.panels[1].active {
		t.Fatalf("click must activate the right panel, active=%d", m.active)
	}
	r, ok := m.panels[1].currentRow()
	if !ok || r.isUp || r.entry.Name != "sub" {
		t.Fatalf("right panel cursor must land on sub, got %+v ok=%v", r, ok)
	}
}

func TestMouseClickOnBordersAndBarsIsIgnored(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})

	// Panel top border and command line clicks must not move cursors.
	send(m, click(5, 1), click(5, m.height-2))
	if m.panels[0].cursor != 0 || m.panels[1].cursor != 0 {
		t.Fatalf("clicks outside file rows must be ignored, cursors %d/%d",
			m.panels[0].cursor, m.panels[1].cursor)
	}
	// Right button clicks are ignored too.
	right := tea.MouseClickMsg{X: 5, Y: 3, Button: tea.MouseRight}
	send(m, right)
	if m.panels[0].cursor != 0 {
		t.Fatalf("right click must be ignored, cursor=%d", m.panels[0].cursor)
	}
}

// TestMouseClickHelpBarRunsFunctionKey checks that clicking a hint on the
// bottom function-key bar runs the matching function key: F1 opens help,
// F7 opens the mkdir dialog, F10 quits. Clicks on the gaps between hints
// do nothing.
func TestMouseClickHelpBarRunsFunctionKey(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})

	center := func(i int) int {
		btns := fnBarButtons(m.width, fnKeysFor(m.tr))
		return (btns[i].x0 + btns[i].x1) / 2
	}
	y := m.height - 1

	// F1 hint opens the help modal.
	send(m, click(center(0), y))
	if m.modal == nil || m.modal.kind != modalHelp {
		t.Fatalf("clicking F1 hint must open help, modal=%v", m.modal)
	}
	m.modal = nil

	// F7 hint opens the mkdir dialog.
	send(m, click(center(6), y))
	if m.modal == nil || m.modal.kind != modalInput {
		t.Fatalf("clicking F7 hint must open mkdir, modal=%v", m.modal)
	}
	m.modal = nil

	// F10 hint quits.
	send(m, click(center(8), y))
	if !m.quitting {
		t.Fatal("clicking F10 hint must quit")
	}

	// A fresh model: clicks on the gap between hints must do nothing.
	root2 := makeTree(t)
	m2 := NewModel(root2, i18n.T(i18n.En))
	send(m2, tea.WindowSizeMsg{Width: 100, Height: 30})
	btns := fnBarButtons(m2.width, fnKeysFor(m2.tr))
	gap := btns[0].x1 // first column after the first hint ends
	send(m2, click(gap, y))
	if m2.modal != nil || m2.quitting || m2.panels[0].cursor != 0 {
		t.Fatal("click between hints must be ignored")
	}
}

func TestMouseWheelScrollsPanel(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})

	send(m, wheel(5, 5, false))
	if m.panels[0].cursor != 1 {
		t.Fatalf("wheel down must move the cursor down, cursor=%d", m.panels[0].cursor)
	}
	send(m, wheel(5, 5, true))
	if m.panels[0].cursor != 0 {
		t.Fatalf("wheel up must move the cursor up, cursor=%d", m.panels[0].cursor)
	}
	// Wheel over the right panel scrolls it without changing the active panel.
	send(m, wheel(m.panelWidth()+2, 5, false))
	if m.panels[1].cursor != 1 || m.active != 0 {
		t.Fatalf("wheel must scroll the panel under the pointer, right cursor=%d active=%d",
			m.panels[1].cursor, m.active)
	}
	// Wheel over the bars is ignored.
	send(m, wheel(5, m.height-1, false))
	if m.panels[0].cursor != 0 {
		t.Fatalf("wheel over the help bar must be ignored, cursor=%d", m.panels[0].cursor)
	}
}

// menuBarX returns the screen column of a menu bar section title.
func menuBarX(m *Model, idx int) int {
	sections := m.menuSections()
	names := make([]string, len(sections))
	for i, s := range sections {
		names[i] = s.title
	}
	return menuSectionX(names, idx)
}

func TestMouseMenuBarClickOpensSections(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})

	xFile := menuBarX(m, 1) + 1
	send(m, click(xFile, 0))
	if !m.menuOpen || m.menuSection != 1 {
		t.Fatalf("menu bar click must open the File section, open=%v section=%d",
			m.menuOpen, m.menuSection)
	}
	// Clicking the same section closes the dropdown.
	send(m, click(xFile, 0))
	if m.menuOpen {
		t.Fatal("clicking the open section must close the dropdown")
	}
	// Clicking another section switches to it.
	send(m, click(xFile, 0))
	send(m, click(menuBarX(m, 0)+1, 0))
	if !m.menuOpen || m.menuSection != 0 {
		t.Fatalf("click must switch to the first section, open=%v section=%d",
			m.menuOpen, m.menuSection)
	}
}

func TestMouseDropdownItemClickRunsItem(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})

	send(m, specialKey(tea.KeyF9))
	if !m.menuOpen || m.menuSection != 0 {
		t.Fatalf("F9 must open the first section, open=%v section=%d",
			m.menuOpen, m.menuSection)
	}
	// Item 4 is "List format..." at box row 5, i.e. screen line 6.
	if !m.panels[0].listFull {
		t.Fatal("precondition: list format must start enabled")
	}
	send(m, click(2, 6))
	if m.menuOpen {
		t.Fatal("running an item must close the dropdown")
	}
	if m.panels[0].listFull {
		t.Fatal("List format item must toggle the list format")
	}
	// Clicks outside the box close the dropdown.
	send(m, specialKey(tea.KeyF9))
	send(m, click(90, 20))
	if m.menuOpen {
		t.Fatal("click outside the dropdown must close it")
	}
}

func TestMouseWheelMovesMenuCursor(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})

	send(m, specialKey(tea.KeyF9))
	if m.menuCursor != 0 {
		t.Fatalf("dropdown cursor must start on the first item, got %d", m.menuCursor)
	}
	send(m, wheel(2, 5, false))
	if m.menuCursor != 1 {
		t.Fatalf("wheel down must move the dropdown cursor, got %d", m.menuCursor)
	}
	send(m, wheel(2, 5, true))
	if m.menuCursor != 0 {
		t.Fatalf("wheel up must move the dropdown cursor back, got %d", m.menuCursor)
	}
}

func TestMouseWheelScrollsViewer(t *testing.T) {
	root := makeTree(t)
	var b strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	if err := os.WriteFile(filepath.Join(root, "long.txt"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})

	// Rows: 0 "..", 1 sub, 2 a.txt, 3 b.txt, 4 long.txt.
	for i := 0; i < 4; i++ {
		send(m, specialKey(tea.KeyDown))
	}
	send(m, specialKey(tea.KeyF3))
	if m.modal == nil || m.modal.kind != modalViewer {
		t.Fatalf("F3 must open the viewer, modal=%v", m.modal)
	}
	if !m.modal.viewport.AtTop() {
		t.Fatal("fresh viewer must start at the top")
	}
	send(m, wheel(50, 15, false))
	if m.modal.viewport.AtTop() {
		t.Fatal("wheel down must scroll the viewer")
	}
	send(m, wheel(50, 15, true))
	if !m.modal.viewport.AtTop() {
		t.Fatal("wheel up must scroll the viewer back to the top")
	}
}
