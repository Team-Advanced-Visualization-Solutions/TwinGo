package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/a-silaev/twingo/internal/i18n"
)

// TestMenuBarAlwaysVisible checks that the top menu bar occupies the first
// row of the main screen and names every section.
func TestMenuBarAlwaysVisible(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	content := m.View().Content
	lines := strings.Split(content, "\n")
	if len(lines) != 30 {
		t.Fatalf("screen must be exactly 30 lines, got %d", len(lines))
	}
	first := plain(lines[0])
	for _, name := range []string{"Left panel", "File", "Command", "Right panel"} {
		if !strings.Contains(first, name) {
			t.Fatalf("menu bar must contain section %q, got %q", name, first)
		}
	}
}

// TestDropdownFitsScreen checks that every F9 dropdown keeps the screen
// exactly Height rows by Width columns on several terminal sizes.
func TestDropdownFitsScreen(t *testing.T) {
	sizes := []tea.WindowSizeMsg{
		{Width: 100, Height: 30},
		{Width: 60, Height: 20},
		{Width: 40, Height: 12},
	}
	for _, size := range sizes {
		root := makeTree(t)
		m := NewModel(root, i18n.T(i18n.En))
		send(m, size)
		send(m, specialKey(tea.KeyF9))
		if !m.menuOpen {
			t.Fatalf("F9 must open the dropdown")
		}
		for s := 0; s < 4; s++ {
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) != size.Height {
				t.Fatalf("size %dx%d section %d: screen must be exactly %d lines, got %d",
					size.Width, size.Height, s, size.Height, len(lines))
			}
			for i, line := range lines {
				if w := lipgloss.Width(line); w != size.Width {
					t.Fatalf("size %dx%d section %d line %d: width %d, want %d",
						size.Width, size.Height, s, i, w, size.Width)
				}
			}
			send(m, specialKey(tea.KeyRight))
		}
	}
}

// TestDropdownNoShadow checks that the open dropdown has no drop shadow: the
// cells right of the box keep the panel content, and the row below the box is
// identical to the same row rendered without the dropdown open.
func TestDropdownNoShadow(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	closed := strings.Split(m.View().Content, "\n")
	send(m, specialKey(tea.KeyF9))
	open := strings.Split(m.View().Content, "\n")
	sections := m.menuSections()
	names := make([]string, len(sections))
	for i, s := range sections {
		names[i] = s.title
	}
	box := m.renderDropdown(sections[0])
	boxW := lipgloss.Width(box[0])
	x := menuSectionX(names, 0)
	// The box sits directly under the menu bar, so box row r lands on
	// screen line r+1 (menu bar is line 0).
	for r := range box {
		// Columns right of the box must keep the closed-screen content,
		// not a black shadow bar. Slice by runes: all rendered glyphs are
		// single-width here.
		wantRunes := []rune(plain(closed[r+1]))
		gotRunes := []rune(plain(open[r+1]))
		var wantRight, gotRight string
		if len(wantRunes) >= x+boxW {
			wantRight = string(wantRunes[x+boxW:])
		}
		if len(gotRunes) >= x+boxW {
			gotRight = string(gotRunes[x+boxW:])
		}
		if gotRight != wantRight {
			t.Fatalf("box row %d: content right of the box changed (shadow?),\n got %q\nwant %q",
				r, gotRight, wantRight)
		}
	}
	// The row below the box must be untouched panel content.
	by := len(box) + 1
	if plain(open[by]) != plain(closed[by]) {
		t.Fatalf("row below the dropdown changed (bottom shadow?),\n got %q\nwant %q",
			plain(open[by]), plain(closed[by]))
	}
}

// TestDropdownNavigation checks cursor movement over the dropdown items:
// Up/Down skip separators and wrap around the section, Right switches
// sections, Enter runs the selected item, F9 and Esc close the dropdown.
func TestDropdownNavigation(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown)) // cursor on a.txt
	send(m, specialKey(tea.KeyF9))
	if !m.menuOpen || m.menuSection != 0 {
		t.Fatal("F9 must open the dropdown on the left panel section")
	}
	if m.menuCursor != 0 {
		t.Fatalf("dropdown cursor must start on the first item, got %d", m.menuCursor)
	}
	// Items: 0 QuickView, 1 Info, 2 Tree, 3 sep, 4 ListFormat.
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown), specialKey(tea.KeyDown))
	if m.menuCursor != 4 {
		t.Fatalf("cursor must skip the separator forward, got %d", m.menuCursor)
	}
	send(m, specialKey(tea.KeyUp))
	if m.menuCursor != 2 {
		t.Fatalf("cursor must skip the separator backwards, got %d", m.menuCursor)
	}
	send(m, specialKey(tea.KeyRight))
	if m.menuSection != 1 || m.menuCursor != 0 {
		t.Fatal("Right must switch to the File section and reset the cursor")
	}
	send(m, specialKey(tea.KeyEnter))
	if m.menuOpen {
		t.Fatal("Enter must close the dropdown")
	}
	if m.modal == nil || m.modal.kind != modalViewer {
		t.Fatal("File>View must open the viewer")
	}
	send(m, specialKey(tea.KeyEscape))
	send(m, specialKey(tea.KeyF9))
	if !m.menuOpen {
		t.Fatal("F9 must reopen the dropdown")
	}
	send(m, specialKey(tea.KeyF9))
	if m.menuOpen {
		t.Fatal("F9 must toggle the dropdown closed")
	}
}

// TestDropdownSortAndFormat checks the panel dropdown actions: sort order
// cycles through the four modes and the list format toggles the info column.
func TestDropdownSortAndFormat(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	// Sort order is item 5 (after the separator at 3).
	send(m, specialKey(tea.KeyF9))
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown), specialKey(tea.KeyDown),
		specialKey(tea.KeyDown))
	if m.menuCursor != 5 {
		t.Fatalf("cursor must be on Sort order, got %d", m.menuCursor)
	}
	send(m, specialKey(tea.KeyEnter))
	if m.menuOpen {
		t.Fatal("dropdown must close after running an item")
	}
	if m.panels[0].sortMode != 1 {
		t.Fatalf("sort mode must advance to extension, got %d", m.panels[0].sortMode)
	}
	if !strings.Contains(m.status, "extension") {
		t.Fatalf("status must report the new sort order, got %q", m.status)
	}
	// List format is item 4; the separator at 3 is skipped by Down.
	send(m, specialKey(tea.KeyF9))
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown), specialKey(tea.KeyDown))
	if m.menuCursor != 4 {
		t.Fatalf("cursor must be on List format, got %d", m.menuCursor)
	}
	send(m, specialKey(tea.KeyEnter))
	if m.panels[0].listFull {
		t.Fatal("list format must toggle the info column off")
	}
	if !strings.Contains(m.status, "short") {
		t.Fatalf("status must report the short format, got %q", m.status)
	}
}

// TestDropdownTreeAndInfo checks the panel dropdown information actions:
// Tree opens a directory tree in the viewer and Info shows entry details.
func TestDropdownTreeAndInfo(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown)) // cursor on a.txt
	send(m, specialKey(tea.KeyF9))
	// Tree is item 2, no separator before it.
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown))
	if m.menuCursor != 2 {
		t.Fatalf("cursor must be on Tree, got %d", m.menuCursor)
	}
	send(m, specialKey(tea.KeyEnter))
	if m.modal == nil || m.modal.kind != modalViewer {
		t.Fatal("Tree must open the viewer")
	}
	if !strings.Contains(m.modal.title, "Tree: ") {
		t.Fatalf("viewer title must announce the tree, got %q", m.modal.title)
	}
	if !strings.Contains(m.modal.viewport.View(), "sub/") {
		t.Fatal("tree content must list the sub directory")
	}
	send(m, specialKey(tea.KeyEscape))
	// Info is item 1; the cursor stays on a.txt between the two opens.
	send(m, specialKey(tea.KeyF9))
	send(m, specialKey(tea.KeyDown))
	if m.menuCursor != 1 {
		t.Fatalf("cursor must be on Info, got %d", m.menuCursor)
	}
	send(m, specialKey(tea.KeyEnter))
	if m.modal == nil || m.modal.kind != modalViewer {
		t.Fatal("Info must open the viewer")
	}
	content := m.modal.viewport.View()
	if !strings.Contains(content, "a.txt") || !strings.Contains(content, "-rw-r--r--") {
		t.Fatalf("info must show the entry name and permissions, got %q", content)
	}
}

// TestDropdownSwapPanels checks Command>Swap panels exchanges the panel order.
func TestDropdownSwapPanels(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	send(m, specialKey(tea.KeyF9))
	send(m, specialKey(tea.KeyRight), specialKey(tea.KeyRight)) // Command section
	if m.menuSection != 2 {
		t.Fatalf("must switch to the Command section, got %d", m.menuSection)
	}
	before := m.panels[0]
	send(m, specialKey(tea.KeyDown)) // Swap panels is item 1
	send(m, specialKey(tea.KeyEnter))
	if m.panels[0] == before {
		t.Fatal("swap panels must exchange the panel order")
	}
}

// TestNamesAdaptToPanelWidth checks that the name column grows together
// with the window: the same long name reaches further right on a wide
// screen than on a narrow one (the terminal is resizable).
func TestNamesAdaptToPanelWidth(t *testing.T) {
	root := t.TempDir()
	long := strings.Repeat("x", 120) + ".txt"
	if err := os.WriteFile(filepath.Join(root, long), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	render := func(w int) []string {
		m := NewModel(root, i18n.T(i18n.En))
		send(m, tea.WindowSizeMsg{Width: w, Height: 30})
		return strings.Split(m.View().Content, "\n")
	}
	// Ellipsis column of the clipped long name on both screen widths.
	nameCol := func(lines []string) int {
		for _, l := range lines {
			p := plain(l)
			if strings.Contains(p, "xxx") && strings.Contains(p, "\u2026") {
				return strings.Index(p, "\u2026")
			}
		}
		return -1
	}
	narrow, wide := nameCol(render(60)), nameCol(render(120))
	if narrow < 0 || wide < 0 {
		t.Fatalf("long name must be clipped: narrow=%d wide=%d", narrow, wide)
	}
	if wide <= narrow {
		t.Fatalf("name column must adapt to panel width: narrow=%d wide=%d", narrow, wide)
	}
	for _, w := range []int{60, 120} {
		for _, l := range render(w) {
			if got := lipgloss.Width(l); got != w {
				t.Fatalf("width %d line %q: width %d, want %d", w, plain(l), got, w)
			}
		}
	}
}

// TestLongNamesClipped checks that very long file and directory names are
// clipped with an ellipsis inside the panel frame instead of breaking the
// borders, in both list formats and on the cursor row.
func TestLongNamesClipped(t *testing.T) {
	root := t.TempDir()
	long := strings.Repeat("x", 200)
	if err := os.WriteFile(filepath.Join(root, long+".txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, strings.Repeat("d", 200)), 0o755); err != nil {
		t.Fatal(err)
	}
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 60, Height: 20})

	for _, full := range []bool{true, false} {
		m.panels[0].listFull = full
		m.panels[0].cursor = 0
		lines := strings.Split(m.View().Content, "\n")
		for i, line := range lines {
			if w := lipgloss.Width(line); w != 60 {
				t.Fatalf("listFull=%v line %d: width %d, want 60:\n%q", full, i, w, plain(line))
			}
		}
		// Walk the cursor over every row: the cursor fill must stay inside
		// the frame too.
		for c := 0; c < 5 && c < len(m.panels[0].rows()); c++ {
			m.panels[0].cursor = c
			lines = strings.Split(m.View().Content, "\n")
			for i, line := range lines {
				if w := lipgloss.Width(line); w != 60 {
					t.Fatalf("listFull=%v cursor=%d line %d: width %d, want 60:\n%q",
						full, c, i, w, plain(line))
				}
			}
		}
	}
}
