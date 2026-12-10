package ui

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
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

func TestF4OpensEditorAndSavesFile(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, specialKey(tea.KeyDown)) // sub dir
	send(m, specialKey(tea.KeyDown)) // a.txt
	send(m, specialKey(tea.KeyF4))
	if m.editor == nil {
		t.Fatalf("F4 must open the editor for a regular file")
	}
	send(m, key("z"))                                     // type into the buffer
	send(m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}) // Ctrl+S saves
	send(m, specialKey(tea.KeyEscape))                    // dirty -> confirm
	send(m, key("y"))                                     // confirm exit
	if m.editor != nil {
		t.Fatalf("editor must close after exit confirmation")
	}
	data, err := os.ReadFile(filepath.Join(root, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "aaaz" {
		t.Fatalf("saved content = %q, want %q", string(data), "aaaz")
	}
}

func TestF4RejectsNonFileRows(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	// Cursor starts on "..".
	send(m, specialKey(tea.KeyF4))
	if m.editor != nil {
		t.Fatalf("F4 must not open the editor on the '..' row")
	}
	if !strings.Contains(m.status, "regular files") {
		t.Fatalf("status must explain the rejection, got %q", m.status)
	}
}

func TestF4RejectsInsideArchive(t *testing.T) {
	root := t.TempDir()
	zipPath := filepath.Join(root, "test.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	fw, err := w.Create("inner.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte("data")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	m := NewModel(root)
	send(m, specialKey(tea.KeyDown))  // test.zip
	send(m, specialKey(tea.KeyEnter)) // enter the archive
	if !m.activePanel().isArchive() {
		t.Fatalf("panel must be inside the archive")
	}
	send(m, specialKey(tea.KeyDown)) // inner.txt
	send(m, specialKey(tea.KeyF4))
	if m.editor != nil {
		t.Fatalf("F4 must not open the editor inside an archive")
	}
	if !strings.Contains(m.status, "archive") {
		t.Fatalf("status must explain the rejection, got %q", m.status)
	}
}

func TestCommandLineActivateAndExecute(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	if !m.cmdlineActive {
		t.Fatalf("Ctrl+A must activate the command line")
	}
	// Type "ls" into the command line.
	for _, r := range "ls" {
		send(m, key(string(r)))
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(*Model)
	if m.cmdlineActive {
		t.Fatalf("Enter must deactivate the command line")
	}
	if cmd == nil {
		t.Fatalf("Enter must produce an ExecProcess command")
	}
	if len(m.cmdline.Value()) != 0 {
		t.Fatalf("command line must be cleared after execute")
	}
}

func TestCommandLineEscCancels(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	for _, r := range "rm" {
		send(m, key(string(r)))
	}
	send(m, specialKey(tea.KeyEscape))
	if m.cmdlineActive {
		t.Fatalf("Esc must deactivate the command line")
	}
	if m.cmdline.Value() != "" {
		t.Fatalf("Esc must clear the command line")
	}
}

func TestCommandLineEmptyEnterDoesNothing(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(*Model)
	if cmd != nil {
		t.Fatalf("empty command must not produce a process command")
	}
	if m.cmdlineActive {
		t.Fatalf("Enter must deactivate even on empty input")
	}
}

func TestCtrlOShellReturnsCommand(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatalf("Ctrl+O must produce a shell ExecProcess command")
	}
}

func TestCommandLinePromptShowsActivePanelDir(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	if !strings.Contains(m.View().Content, root+"$") && !strings.Contains(m.View().Content, root) {
		t.Fatalf("active command line must show the current path, got %q", m.View().Content)
	}
}

func TestBrokenArchiveIsHandledGracefully(t *testing.T) {
	root := t.TempDir()
	broken := filepath.Join(root, "broken.zip")
	if err := os.WriteFile(broken, []byte("not a real zip file"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := NewModel(root)
	send(m, specialKey(tea.KeyDown)) // cursor on broken.zip
	send(m, specialKey(tea.KeyEnter))
	if m.activePanel().isArchive() {
		t.Fatalf("broken archive must not be opened")
	}
	if m.status == "" {
		t.Fatalf("broken archive must report an error in the status line")
	}
	// The application must keep working after the error.
	send(m, specialKey(tea.KeyDown))
	r, ok := m.activePanel().currentRow()
	if !ok {
		t.Fatalf("navigation must still work after a broken archive")
	}
	_ = r
}

func TestPermissionDeniedIsHandledGracefully(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses file permissions")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	m := NewModel(root)
	send(m, specialKey(tea.KeyDown)) // cursor on locked dir
	send(m, specialKey(tea.KeyEnter))
	if m.status == "" {
		t.Fatalf("entering an unreadable directory must report an error")
	}
	// The application must keep working after the error.
	send(m, specialKey(tea.KeyEscape))
	send(m, specialKey(tea.KeyUp))
}

func TestWindowSizeResizesLayout(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	big := m.listHeight()
	send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	if m.listHeight() <= big {
		t.Fatalf("list height must grow with the terminal (was %d)", big)
	}
	send(m, tea.WindowSizeMsg{Width: 60, Height: 10})
	if m.listHeight() < 3 || m.panelWidth() < 20 {
		t.Fatalf("layout must clamp to minimal sizes on a small terminal")
	}
}

func TestWindowSizeResizesOpenViewer(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, specialKey(tea.KeyDown)) // sub dir -> down to a.txt
	send(m, specialKey(tea.KeyDown))
	send(m, specialKey(tea.KeyF3))
	if m.modal == nil || m.modal.kind != modalViewer {
		t.Fatalf("F3 must open the viewer")
	}
	send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	if m.modal.viewport.Height() <= 0 {
		t.Fatalf("viewer must remain valid after resize")
	}
}

func TestNortonCommanderBorders(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	content := m.View().Content
	for _, ch := range []string{"╔", "╗", "╚", "╝", "║", "╟", "╢", "═", "─"} {
		if !strings.Contains(content, ch) {
			t.Fatalf("panel must use double borders with T-junctions, missing %q", ch)
		}
	}
}

func TestSummaryLineShowsSelectionAndCursorEntry(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	// rows: .., sub, a.txt, b.txt
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown)) // cursor on a.txt
	send(m, specialKey(tea.KeySpace))                          // select a.txt
	send(m, specialKey(tea.KeyDown))                          // cursor on b.txt
	send(m, specialKey(tea.KeySpace))                          // select b.txt
	if !strings.Contains(m.View().Content, "2 selected") {
		t.Fatalf("summary line must show the selection count, got %q", m.View().Content)
	}
	send(m, specialKey(tea.KeyEscape)) // clear selection
	send(m, specialKey(tea.KeyUp))     // cursor on a.txt
	content := m.View().Content
	if !strings.Contains(content, "a.txt") || !strings.Contains(content, "-rw-r--r--") {
		t.Fatalf("summary line must show name and permissions, got %q", content)
	}
}

func TestHelpWindowF1(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, specialKey(tea.KeyF1))
	if m.modal == nil || m.modal.kind != modalHelp {
		t.Fatalf("F1 must open the help window")
	}
	if !strings.Contains(m.View().Content, "TwinGo") {
		t.Fatalf("help window must contain help text")
	}
	send(m, specialKey(tea.KeyEscape))
	if m.modal != nil {
		t.Fatalf("Esc must close the help window")
	}
}

func TestMenuF2TogglesHiddenFiles(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, specialKey(tea.KeyF2))
	if m.modal == nil || m.modal.kind != modalMenu {
		t.Fatalf("F2 must open the menu")
	}
	if !m.activePanel().showHidden {
		send(m, specialKey(tea.KeyEnter)) // run "Hidden files"
	}
	if !m.activePanel().showHidden {
		t.Fatalf("menu must toggle hidden files")
	}
	if m.modal != nil {
		t.Fatalf("menu must close after running an item")
	}
}

func TestMainScreenHeightIsExact(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	for _, size := range []tea.WindowSizeMsg{{Width: 100, Height: 30}, {Width: 120, Height: 40}, {Width: 60, Height: 20}} {
		send(m, size)
		lines := strings.Count(m.View().Content, "\n") + 1
		if lines != size.Height {
			t.Fatalf("size %dx%d: screen must be exactly %d lines, got %d", size.Width, size.Height, size.Height, lines)
		}
	}
}

func TestViewerModalHasDoubleBorder(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root)
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown)) // a.txt
	send(m, specialKey(tea.KeyF3))
	if m.modal == nil || m.modal.kind != modalViewer {
		t.Fatalf("F3 must open the viewer")
	}
	content := m.View().Content
	if !strings.Contains(content, "╔") || !strings.Contains(content, "╚") {
		t.Fatalf("viewer modal must have a double border, got %q", content)
	}
	if !strings.Contains(content, "View: a.txt") {
		t.Fatalf("viewer title must name the file")
	}
}
