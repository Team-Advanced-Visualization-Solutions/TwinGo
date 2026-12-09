package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/a-silaev/twingo/internal/fs"
)

// makeTree builds a small directory tree for UI tests.
func makeTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("aaa"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.txt"), []byte("bbb"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".hidden"), []byte("h"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func key(s string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: rune(s[0]), Text: s}
}

func specialKey(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

func send(m *Model, msgs ...tea.Msg) *Model {
	for _, msg := range msgs {
		updated, _ := m.Update(msg)
		m = updated.(*Model)
	}
	return m
}

func TestNavigationMovesCursor(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)

	// first row is "..", move down to first entry
	if r, ok := m.activePanel().currentRow(); !ok || !r.isUp {
		t.Fatal("cursor must start on ..")
	}
	send(m, specialKey(tea.KeyDown))
	r, _ := m.activePanel().currentRow()
	if r.isUp || r.entry.Name != "sub" {
		t.Fatalf("expected sub dir after Down, got %+v", r)
	}
}

func TestEnterDescendsAndBackspaceReturns(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)

	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyEnter))
	if got := m.activePanel().dir; got != filepath.Join(root, "sub") {
		t.Fatalf("expected to descend into sub, got %s", got)
	}
	send(m, specialKey(tea.KeyBackspace))
	if got := m.activePanel().dir; got != root {
		t.Fatalf("expected to go back up, got %s", got)
	}
}

func TestTabSwitchesActivePanel(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)

	send(m, specialKey(tea.KeyTab))
	if m.active != 1 {
		t.Fatal("right panel must become active after Tab")
	}
	if m.panels[0].active || !m.panels[1].active {
		t.Fatal("panel active flags are inconsistent")
	}
}

func TestSelectionToggle(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)

	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown)) // cursor on a.txt (dirs sort first)
	send(m, key(" "))
	p := m.activePanel()
	if !p.selected["a.txt"] {
		t.Fatal("a.txt must be selected after Space")
	}
	if names := p.selectedNames(); len(names) != 1 || names[0] != "a.txt" {
		t.Fatalf("unexpected selection: %v", names)
	}
	send(m, key(" "))
	if len(p.selected) != 0 {
		t.Fatal("selection must be cleared after second Space")
	}
}

func TestHiddenFilesToggle(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)

	for _, e := range m.activePanel().entries {
		if e.Name == ".hidden" {
			t.Fatal("hidden file must not be listed by default")
		}
	}
	send(m, tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl})
	for _, e := range m.activePanel().entries {
		if e.Name == ".hidden" {
			return
		}
	}
	t.Fatal("hidden file must appear after Ctrl+H")
}

func TestFilterHidesNonMatching(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)

	send(m, key("/"))
	if m.modal == nil || m.modal.kind != modalFilter {
		t.Fatal("filter modal must open on /")
	}
	for _, r := range []rune("b.tx") {
		send(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	p := m.activePanel()
	if len(p.entries) != 1 || p.entries[0].Name != "b.txt" {
		t.Fatalf("expected only b.txt after filter, got %+v", p.entries)
	}
	send(m, specialKey(tea.KeyEnter))
	if m.modal != nil {
		t.Fatal("filter modal must close on Enter")
	}
	if p.filter != "b.tx" {
		t.Fatalf("filter must persist, got %q", p.filter)
	}
}

func TestDeleteRemovesFile(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)

	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown)) // cursor on a.txt
	send(m, tea.KeyPressMsg{Code: tea.KeyF8})
	if m.modal == nil || m.modal.kind != modalConfirm {
		t.Fatal("delete modal must open on F8")
	}
	send(m, key("y"))
	if _, err := os.Stat(filepath.Join(root, "a.txt")); !os.IsNotExist(err) {
		t.Fatal("a.txt must be deleted")
	}
}

func TestMkdirCreatesDirectory(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)

	send(m, tea.KeyPressMsg{Code: tea.KeyF7})
	if m.modal == nil || m.modal.kind != modalInput {
		t.Fatal("mkdir modal must open on F7")
	}
	for _, r := range []rune("newdir") {
		send(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	send(m, specialKey(tea.KeyEnter))
	if !m.activePanel().fs.IsDir(filepath.Join(root, "newdir")) {
		t.Fatal("newdir must be created")
	}
}

func TestCopyMovesFileToOtherPanel(t *testing.T) {
	left := makeTree(t)
	right := t.TempDir()
	m := NewModel(left)
	m.panels[1].dir = right
	if err := m.panels[1].load(); err != nil {
		t.Fatal(err)
	}

	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown)) // cursor on a.txt
	send(m, tea.KeyPressMsg{Code: tea.KeyF5})
	if m.modal == nil || m.modal.kind != modalConfirm {
		t.Fatal("copy modal must open on F5")
	}
	send(m, key("y"))
	if _, err := os.Stat(filepath.Join(right, "a.txt")); err != nil {
		t.Fatalf("a.txt must be copied to right panel dir: %v", err)
	}
}

func TestViewOpensViewer(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)

	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown)) // cursor on a.txt
	send(m, tea.KeyPressMsg{Code: tea.KeyF3})
	if m.modal == nil || m.modal.kind != modalViewer {
		t.Fatal("viewer modal must open on F3")
	}
	send(m, key("q"))
	if m.modal != nil {
		t.Fatal("viewer must close on q")
	}
}

func TestQuitOnF10(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, tea.KeyPressMsg{Code: tea.KeyF10})
	if !m.quitting {
		t.Fatal("model must be quitting after F10")
	}
}

var _ fs.FileSystem = fs.NewOSFileSystem()
