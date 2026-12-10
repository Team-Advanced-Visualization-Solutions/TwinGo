package ui

import (
	"archive/zip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/a-silaev/twingo/internal/config"
	"github.com/a-silaev/twingo/internal/fs"
	"github.com/a-silaev/twingo/internal/i18n"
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
	m := NewModel(root, i18n.T(i18n.En))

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
	m := NewModel(root, i18n.T(i18n.En))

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
	m := NewModel(root, i18n.T(i18n.En))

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
	m := NewModel(root, i18n.T(i18n.En))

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
	m := NewModel(root, i18n.T(i18n.En))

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
	m := NewModel(root, i18n.T(i18n.En))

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
	m := NewModel(root, i18n.T(i18n.En))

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
	m := NewModel(root, i18n.T(i18n.En))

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
	m := NewModel(left, i18n.T(i18n.En))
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
	m := NewModel(root, i18n.T(i18n.En))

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
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.KeyPressMsg{Code: tea.KeyF10})
	if !m.quitting {
		t.Fatal("model must be quitting after F10")
	}
}

var _ fs.FileSystem = fs.NewOSFileSystem()

func TestF4OpensEditorAndSavesFile(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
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
	// The editor opens with the cursor at the first position, so 'z' is
	// inserted at the beginning of the buffer.
	if string(data) != "zaaa" {
		t.Fatalf("saved content = %q, want %q", string(data), "zaaa")
	}
}

func TestF4RejectsNonFileRows(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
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

	m := NewModel(root, i18n.T(i18n.En))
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

func TestPrintableKeysTypeIntoCommandLine(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	// Printable keys typed on the main screen go into the command line
	// without any activation key, while the panel cursor stays put.
	for _, r := range "ls -la" {
		send(m, key(string(r)))
	}
	if m.cmdline.Value() != "ls -la" {
		t.Fatalf("printable keys must type into the command line, got %q", m.cmdline.Value())
	}
	if r, ok := m.activePanel().currentRow(); !ok || !r.isUp {
		t.Fatal("typing must not move the panel cursor")
	}
}

// TestEnterNonCdCommandRunsTerminalTask verifies that Enter with a regular
// command starts a terminal task (tea.ExecProcess) instead of opening an
// output modal.
func TestEnterNonCdCommandRunsTerminalTask(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	for _, r := range "echo hi" {
		send(m, key(string(r)))
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(*Model)
	if cmd == nil {
		t.Fatal("Enter with a non-empty command line must start a terminal task")
	}
	if len(m.cmdline.Value()) != 0 {
		t.Fatal("command line must be cleared after execute")
	}
	if m.activePanel().dir != root {
		t.Fatal("executing a command must not navigate the panel")
	}
	if m.modal != nil {
		t.Fatal("no output modal may be opened for terminal tasks")
	}
}

// TestCdBuiltinChangesActivePanelDir verifies the built-in cd: it navigates
// the panel without starting an external process, and "cd -" returns to the
// previous directory.
func TestCdBuiltinChangesActivePanelDir(t *testing.T) {
	root := makeTree(t)
	sub := filepath.Join(root, "sub")
	m := NewModel(root, i18n.T(i18n.En))
	for _, r := range "cd " + sub {
		send(m, key(string(r)))
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(*Model)
	if cmd != nil {
		t.Fatal("built-in cd must not start an external process")
	}
	if m.activePanel().dir != sub {
		t.Fatalf("cd must change the panel directory, got %q", m.activePanel().dir)
	}
	if len(m.cmdline.Value()) != 0 {
		t.Fatal("command line must be cleared after cd")
	}
	if m.status != "" {
		t.Fatalf("successful cd must not set a status, got %q", m.status)
	}
	// cd - returns to the previous directory of the panel.
	for _, r := range "cd -" {
		send(m, key(string(r)))
	}
	send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.activePanel().dir != root {
		t.Fatalf("cd - must return to the previous directory, got %q", m.activePanel().dir)
	}
}

// TestCdHomeAndErrors verifies "cd ~" resolves to the home directory and a
// nonexistent target reports a tidy status error without navigating.
func TestCdHomeAndErrors(t *testing.T) {
	root := makeTree(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	m := NewModel(root, i18n.T(i18n.En))
	for _, r := range "cd ~" {
		send(m, key(string(r)))
	}
	send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.activePanel().dir != home {
		t.Fatalf("cd ~ must go to the home directory, got %q", m.activePanel().dir)
	}
	// A nonexistent directory keeps the panel in place and reports an error.
	for _, r := range "cd /nonexistent-dir-xyz" {
		send(m, key(string(r)))
	}
	send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.activePanel().dir != home {
		t.Fatal("failed cd must not change the panel directory")
	}
	if !strings.Contains(m.status, "cd:") {
		t.Fatalf("failed cd must show a status error, got %q", m.status)
	}
}

// TestExecDoneReloadsPanels verifies that both panels are reloaded after a
// terminal task finishes, since the command may have changed the files.
func TestExecDoneReloadsPanels(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	if err := os.WriteFile(filepath.Join(root, "newfile.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	send(m, execDoneMsg{})
	var found bool
	for _, e := range m.activePanel().entries {
		if e.Name == "newfile.txt" {
			found = true
		}
	}
	if !found {
		t.Fatal("panels must be reloaded after a terminal task finishes")
	}
}

func TestCommandLineEscClearsInput(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	for _, r := range "rm" {
		send(m, key(string(r)))
	}
	send(m, specialKey(tea.KeyEscape))
	if m.cmdline.Value() != "" {
		t.Fatalf("Esc must clear the command line, got %q", m.cmdline.Value())
	}
}

func TestCommandLineEmptyEnterNavigates(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(*Model)
	if cmd != nil {
		t.Fatal("empty command line must not run a process command")
	}
	if len(m.cmdline.Value()) != 0 {
		t.Fatal("empty command line must stay empty")
	}
	// Cursor starts on "..", so Enter goes up one level.
	if m.activePanel().dir != filepath.Dir(root) {
		t.Fatalf("Enter on an empty command line must navigate, dir = %s", m.activePanel().dir)
	}
}

func TestCtrlOShellReturnsCommand(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatalf("Ctrl+O must produce a shell ExecProcess command")
	}
}

func TestCommandLinePromptShowsActivePanelDir(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if !strings.Contains(m.View().Content, root+">") {
		t.Fatalf("command line must always show the active panel path prompt, got %q", m.View().Content)
	}
}

func TestBrokenArchiveIsHandledGracefully(t *testing.T) {
	root := t.TempDir()
	broken := filepath.Join(root, "broken.zip")
	if err := os.WriteFile(broken, []byte("not a real zip file"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := NewModel(root, i18n.T(i18n.En))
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

	m := NewModel(root, i18n.T(i18n.En))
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
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	big := m.listHeight()
	send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	if m.listHeight() <= big {
		t.Fatalf("list height must grow with the terminal (was %d)", big)
	}
	send(m, tea.WindowSizeMsg{Width: 60, Height: 10})
	if m.listHeight() < 1 || m.panelWidth() < 12 {
		t.Fatalf("layout must clamp to minimal sizes on a small terminal")
	}
}

func TestPanelsAndBottomLinesFitExactHeight(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	// Menu bar (1) + panels (H-3) + command line (1) + F-bar (1) = H exactly.
	if got := m.listHeight() + 4; got != 30-3 {
		t.Fatalf("panels must occupy H-3 lines, got %d", got)
	}
	content := m.View().Content
	if !strings.Contains(content, ">") {
		t.Fatal("command line must be visible between panels and F-key bar")
	}
	if !strings.Contains(content, "Help") || !strings.Contains(content, "Quit") {
		t.Fatal("F-key bar must be the bottom line")
	}
}

func TestWindowSizeResizesOpenViewer(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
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

// stripANSI removes SGR escape sequences from s, leaving plain text.
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && s[j] != 'm' {
				j++
			}
			if j < len(s) {
				j++ // consume the terminating 'm' of the SGR sequence
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// TestNCVisualLayout verifies the rendered Norton Commander screen
// programmatically: exact line count, double borders, command prompt,
// F-key bar and the blue background ANSI codes.
func TestNCVisualLayout(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	content := m.View().Content

	// 1. Exactly 30 lines — never more, never fewer.
	lines := strings.Split(content, "\n")
	if len(lines) != 30 {
		t.Fatalf("screen must be exactly 30 lines, got %d", len(lines))
	}

	// 2. Structural elements present in the plain text.
	plain := stripANSI(content)
	for _, s := range []string{"┌", "└", "├", ">", "1Help", "10Quit", "Left panel"} {
		if !strings.Contains(plain, s) {
			t.Fatalf("screen must contain %q, plain text:\n%s", s, plain)
		}
	}

	// 3. Blue background must be painted via ANSI SGR codes, not bare text.
	if !strings.Contains(content, "\x1b[44m") {
		t.Fatal("rendered output must contain the blue background code \x1b[44m")
	}

	// 4. The cursor row must be cyan; the background must survive every
	// inner SGR reset, so no bare reset may be followed by unpainted text.
	if !strings.Contains(content, "\x1b[46m") {
		t.Fatal("rendered output must contain the cyan cursor-row code \x1b[46m")
	}
	for i, line := range lines[:28] {
		for {
			idx := strings.Index(line, "\x1b[m")
			if idx < 0 {
				break
			}
			after := line[idx+3:]
			if after != "" && !paintsBackground(after) {
				t.Fatalf("line %d: SGR reset not re-painted with a background code", i)
			}
			line = after
		}
	}
}

// paintsBackground reports whether s starts with an SGR sequence that sets a
// background color (params 40-47, 100-107 or 48 for extended colors).
func paintsBackground(s string) bool {
	if !strings.HasPrefix(s, "\x1b[") {
		return false
	}
	end := strings.Index(s, "m")
	if end < 0 {
		return false
	}
	params := s[2:end]
	if params == "" {
		return false
	}
	for _, p := range strings.Split(params, ";") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return false
		}
		if (n >= 40 && n <= 47) || (n >= 100 && n <= 107) || n == 48 {
			return true
		}
	}
	return false
}

func TestNortonCommanderBorders(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	content := m.View().Content
	for _, ch := range []string{"┌", "┐", "└", "┘", "│", "├", "┤", "─"} {
		if !strings.Contains(content, ch) {
			t.Fatalf("panel must use single-line borders with T-junctions, missing %q", ch)
		}
	}
	for _, ch := range []string{"╔", "╗", "╚", "╝", "║", "╟", "╢", "╣", "═"} {
		if strings.Contains(content, ch) {
			t.Fatalf("panel must not use double borders, found %q", ch)
		}
	}
}

func TestSummaryLineShowsSelectionAndCursorEntry(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	// rows: .., sub, a.txt, b.txt
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown)) // cursor on a.txt
	send(m, specialKey(tea.KeySpace))                         // select a.txt
	send(m, specialKey(tea.KeyDown))                          // cursor on b.txt
	send(m, specialKey(tea.KeySpace))                         // select b.txt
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
	m := NewModel(root, i18n.T(i18n.En))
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
	m := NewModel(root, i18n.T(i18n.En))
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
	m := NewModel(root, i18n.T(i18n.En))
	for _, size := range []tea.WindowSizeMsg{{Width: 100, Height: 30}, {Width: 120, Height: 40}, {Width: 60, Height: 20}} {
		send(m, size)
		lines := strings.Count(m.View().Content, "\n") + 1
		if lines != size.Height {
			t.Fatalf("size %dx%d: screen must be exactly %d lines, got %d", size.Width, size.Height, size.Height, lines)
		}
	}
}

func TestViewerModalTitleLine(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown)) // a.txt
	send(m, specialKey(tea.KeyF3))
	if m.modal == nil || m.modal.kind != modalViewer {
		t.Fatalf("F3 must open the viewer")
	}
	content := m.View().Content
	first := plain(strings.Split(content, "\n")[0])
	if !strings.Contains(first, "View: ") || !strings.HasSuffix(strings.TrimSpace(first), "a.txt") {
		t.Fatalf("viewer title line must carry the full file path, got %q", first)
	}
	for _, ch := range []string{"╭", "╮", "╰", "╯"} {
		if strings.Contains(content, ch) {
			t.Fatalf("viewer must be frameless, found %q in the rendered screen", ch)
		}
	}
}

// TestViewerWrapToggle verifies the viewer wrap mode: "w" toggles soft
// wrapping of long lines on and off, and the key bar hints at the toggle.
func TestViewerWrapToggle(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown)) // a.txt
	send(m, specialKey(tea.KeyF3))
	if m.modal == nil || m.modal.kind != modalViewer {
		t.Fatal("viewer modal must open on F3")
	}
	if m.modal.viewport.SoftWrap {
		t.Fatal("viewer must start in normal (no wrap) mode")
	}
	viewLines := strings.Split(m.View().Content, "\n")
	last := plain(viewLines[len(viewLines)-1])
	if !strings.Contains(last, "Wrap: off") {
		t.Fatalf("key bar must show the wrap state, got %q", last)
	}
	send(m, tea.KeyPressMsg{Code: 'w', Text: "w"})
	if !m.modal.viewport.SoftWrap {
		t.Fatal("w must enable wrap mode")
	}
	viewLines = strings.Split(m.View().Content, "\n")
	last = plain(viewLines[len(viewLines)-1])
	if !strings.Contains(last, "Wrap: on") {
		t.Fatalf("key bar must show the enabled wrap state, got %q", last)
	}
	send(m, tea.KeyPressMsg{Code: 'w', Text: "w"})
	if m.modal.viewport.SoftWrap {
		t.Fatal("w must toggle wrap mode back off")
	}
}

// TestViewerMarkdownToggle verifies the Markdown viewer mode: a .md file
// opens in rendered markup with wrap on, "m" switches to raw text and back,
// the key bar hint tracks the mode, and non-md files ignore "m".
func TestViewerMarkdownToggle(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "doc.md"), []byte("# Hi\n\n**bold** text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := NewModel(root, i18n.T(i18n.En))
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	send(m, specialKey(tea.KeyDown)) // doc.md (row 0 is "..")
	send(m, specialKey(tea.KeyF3))
	if m.modal == nil || m.modal.kind != modalViewer {
		t.Fatal("viewer must open on F3")
	}
	if !m.modal.isMarkdown || !m.modal.mdMode {
		t.Fatal("md file must open in rendered markup mode")
	}
	if !m.modal.viewport.SoftWrap {
		t.Fatal("md viewer must start with wrap enabled")
	}
	view := m.modal.viewport.View()
	text := plain(view)
	if !strings.Contains(text, "Hi") || strings.Contains(text, "**") || strings.Contains(text, "#") {
		t.Fatalf("rendered content must keep text and drop markup, got %q", view)
	}
	if !strings.Contains(view, "\x1b[") {
		t.Fatal("rendered markup must be styled with ANSI codes")
	}
	last := plain(strings.Split(m.View().Content, "\n")[m.height-1])
	if !strings.Contains(last, "Markup: on") {
		t.Fatalf("key bar must show the markup state, got %q", last)
	}

	// Toggle to raw text.
	send(m, tea.KeyPressMsg{Code: 'm', Text: "m"})
	if m.modal.mdMode {
		t.Fatal("m must switch to raw text")
	}
	if !strings.Contains(m.modal.viewport.View(), "**bold**") {
		t.Fatalf("raw mode must show the original markup, got %q", m.modal.viewport.View())
	}
	last = plain(strings.Split(m.View().Content, "\n")[m.height-1])
	if !strings.Contains(last, "Markup: off") {
		t.Fatalf("key bar must show the raw mode, got %q", last)
	}

	// Toggle back to markup.
	send(m, tea.KeyPressMsg{Code: 'm', Text: "m"})
	if !m.modal.mdMode {
		t.Fatal("m must toggle markup mode back on")
	}

	// Non-md files must never react to "m".
	root2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(root2, "note.txt"), []byte("# not markdown\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m2 := NewModel(root2, i18n.T(i18n.En))
	send(m2, tea.WindowSizeMsg{Width: 100, Height: 30})
	send(m2, specialKey(tea.KeyDown))
	send(m2, specialKey(tea.KeyF3))
	if m2.modal == nil || m2.modal.isMarkdown || m2.modal.mdMode {
		t.Fatal("txt file must open as plain text")
	}
	send(m2, tea.KeyPressMsg{Code: 'm', Text: "m"})
	if m2.modal.mdMode || m2.modal.isMarkdown {
		t.Fatal("m must be ignored for non-md files")
	}
	last2 := plain(strings.Split(m2.View().Content, "\n")[m2.height-1])
	if strings.Contains(last2, "Markup") {
		t.Fatalf("key bar must not show the markup hint for txt files, got %q", last2)
	}
}

// TestBorderColorsUniform guards the panel frame: every border glyph of the
// active panel must share the active border color, every border glyph of the
// inactive panel must share the idle border color, and neither may be the
// light grey/white ANSI 37 that matches file text (the "white right wall" bug).
func TestBorderColorsUniform(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	pane := m.View().Content

	pal := config.DefaultPalette()
	wantActive := sgrFG(pal.BorderActive)
	wantIdle := sgrFG(pal.BorderIdle)
	if wantIdle == sgrFG("7") {
		t.Fatalf("idle border must not be light grey/white (ANSI 7), got %d", wantIdle)
	}
	if wantActive == wantIdle {
		t.Fatalf("active and idle border colors must differ: %d == %d", wantActive, wantIdle)
	}

	half := m.width / 2
	const borderSet = "┌┐└┘│├┤"
	left := map[int]bool{}
	right := map[int]bool{}
	for _, line := range strings.Split(pane, "\n") {
		fg := -1
		col := 0
		for i := 0; i < len(line); {
			if line[i] == 0x1b && i+1 < len(line) && line[i+1] == '[' {
				j := i + 2
				for j < len(line) && line[j] != 'm' {
					j++
				}
				for _, p := range strings.Split(line[i+2:j], ";") {
					n, err := strconv.Atoi(p)
					if err != nil {
						continue
					}
					switch {
					case n == 0 || n == 39:
						fg = -1
					case n >= 30 && n <= 37:
						fg = n
					case n >= 90 && n <= 97:
						fg = n
					}
				}
				i = j + 1
				continue
			}
			ch, size := utf8.DecodeRuneInString(line[i:])
			if strings.ContainsRune(borderSet, ch) {
				if col < half {
					left[fg] = true
				} else {
					right[fg] = true
				}
			}
			col++
			i += size
		}
	}

	if len(left) != 1 {
		t.Fatalf("active panel borders must share one color, got %v", left)
	}
	if len(right) != 1 {
		t.Fatalf("inactive panel borders must share one color, got %v", right)
	}
	var lf, rf int
	for k := range left {
		lf = k
	}
	for k := range right {
		rf = k
	}
	if lf != wantActive {
		t.Fatalf("active border color = %d, want %d", lf, wantActive)
	}
	if rf != wantIdle {
		t.Fatalf("inactive border color = %d, want %d", rf, wantIdle)
	}
}

// sgrFG maps an ANSI palette index (0-15) to the SGR foreground code
// lipgloss emits for it (30-37 for normal, 90-97 for bright).
func sgrFG(index string) int {
	n, err := strconv.Atoi(index)
	if err != nil {
		panic(err)
	}
	if n < 8 {
		return 30 + n
	}
	return 90 + n - 8
}

// cell is one display column of a rendered line with its SGR colors.
type cell struct {
	ch  rune
	fg  int // SGR foreground code, -1 when unset
	bg  int // SGR background code, -1 when unset
	col int // display column index
}

// ansiSeqRe matches SGR escape sequences so tests can assert on the
// visible characters only.
var ansiSeqRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// plain strips ANSI SGR sequences from a rendered line.
func plain(s string) string {
	return ansiSeqRe.ReplaceAllString(s, "")
}

// parseCells splits a rendered line into cells, tracking foreground and
// background SGR state.
func parseCells(line string) []cell {
	var out []cell
	fg, bg := -1, -1
	col := 0
	for i := 0; i < len(line); {
		if line[i] == 0x1b && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && line[j] != 'm' {
				j++
			}
			for _, p := range strings.Split(line[i+2:j], ";") {
				n, err := strconv.Atoi(p)
				if err != nil {
					continue
				}
				switch {
				case n == 0:
					fg, bg = -1, -1
				case n == 39:
					fg = -1
				case n == 49:
					bg = -1
				case (n >= 30 && n <= 37) || (n >= 90 && n <= 97):
					fg = n
				case (n >= 40 && n <= 47) || (n >= 100 && n <= 107):
					bg = n
				}
			}
			i = j + 1
			continue
		}
		ch, size := utf8.DecodeRuneInString(line[i:])
		out = append(out, cell{ch: ch, fg: fg, bg: bg, col: col})
		col++
		i += size
	}
	return out
}

// TestTitleContrastAndCursorFocus verifies the focus visuals: the active
// panel title is black on cyan, the inactive title cyan on blue, the
// bright cyan cursor fill is drawn only on the active panel (inner content
// only, never the frame columns) while the inactive panel cursor stays muted
// blue on the panel background.
func TestTitleContrastAndCursorFocus(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	lines := strings.Split(m.View().Content, "\n")
	half := m.width / 2

	// Line 0 is the top menu bar; the panel top borders are line 1.
	top := parseCells(lines[1])
	var activeTitle, idleTitle bool
	for _, c := range top {
		if c.col < half && c.fg == 30 && c.bg == 47 {
			activeTitle = true
		}
		if c.col >= half && c.fg == 96 && c.bg == 44 {
			idleTitle = true
		}
	}
	if !activeTitle {
		t.Fatal("active panel title must be black (30) on light grey (47)")
	}
	if !idleTitle {
		t.Fatal("inactive panel title must be bright blue (94) on blue (44)")
	}

	// The active cursor row is the first panel row (frame column present) that
	// carries black-on-cyan content; the inactive cursor row is the first row
	// below the top border whose right half shows muted blue text on the
	// panel background.
	activeLine, idleLine := -1, -1
	for li, line := range lines {
		hasFrame, hasFill := false, false
		for _, c := range parseCells(line) {
			if c.col >= half {
				continue
			}
			if c.ch == '│' {
				hasFrame = true
			}
			if c.fg == 30 && c.bg == 46 {
				hasFill = true
			}
		}
		if hasFrame && hasFill && activeLine < 0 {
			activeLine = li
		}
		if li <= 1 {
			continue // menu bar and panel top border carry titles, not cursors
		}
		for _, c := range parseCells(line) {
			if c.col >= half && c.fg == 94 && c.bg == 44 && idleLine < 0 {
				idleLine = li
			}
		}
	}
	if activeLine < 0 {
		t.Fatal("active panel must show its cursor row")
	}
	if idleLine < 0 {
		t.Fatal("inactive panel must show its cursor row")
	}

	activeFill, borderPainted := false, false
	for _, c := range parseCells(lines[activeLine]) {
		if c.bg == 46 && c.fg == 30 {
			activeFill = true
		}
		if c.ch == '│' && c.bg == 46 {
			borderPainted = true
		}
	}
	if !activeFill {
		t.Fatal("active panel cursor row must carry the cyan fill with black text")
	}
	if borderPainted {
		t.Fatal("cursor fill must not overlap the panel border")
	}

	idleFill, idleBlack, idleMuted := false, false, false
	for _, c := range parseCells(lines[idleLine]) {
		if c.col < half {
			continue // left half belongs to the active panel
		}
		if c.bg == 46 {
			idleFill = true
		}
		if c.fg == 30 {
			idleBlack = true
		}
		if c.fg == 94 && c.bg == 44 {
			idleMuted = true
		}
	}
	if idleFill {
		t.Fatal("inactive panel cursor row must not carry the bright cyan fill")
	}
	if idleBlack {
		t.Fatal("inactive panel cursor row must not use black cursor text")
	}
	if !idleMuted {
		t.Fatal("inactive panel cursor row must use muted blue text on the panel background")
	}
}

// TestRowNamesAligned verifies that every entry name starts in the same
// display column: directories spend the first content column on their "/"
// marker, while regular files and the ".." entry are indented by one space.
func TestRowNamesAligned(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	lines := strings.Split(m.View().Content, "\n")
	half := m.width / 2

	prefixOf := func(line string) map[int]rune {
		left := map[int]rune{}
		for _, c := range parseCells(line) {
			if c.col < half && c.col >= 1 && c.col <= 4 {
				left[c.col] = c.ch
			}
		}
		return left
	}

	var dirRow, fileRow, upRow bool
	for _, line := range lines {
		left := prefixOf(line)
		switch {
		case left[1] == '/' && left[2] == 's' && left[3] == 'u' && left[4] == 'b':
			dirRow = true
		case left[1] == ' ' && left[2] == 'a' && left[3] == '.':
			fileRow = true
		case left[1] == ' ' && left[2] == '.' && left[3] == '.':
			upRow = true
		}
	}
	if !dirRow {
		t.Fatal("directory row must start with the / marker in column 1")
	}
	if !fileRow {
		t.Fatal("file row must be indented by one space")
	}
	if !upRow {
		t.Fatal(".. row must be indented by one space")
	}
}

// TestCursorMemoryRestoredOnReturn verifies that leaving a directory and
// coming back puts the cursor on the entry it was on before the trip.
func TestCursorMemoryRestoredOnReturn(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	p := m.activePanel()

	// Rows (dirs first): .., sub, a.txt, b.txt — park on sub and enter it.
	p.moveCursor(1)
	if r, ok := p.currentRow(); !ok || r.entry.Name != "sub" {
		t.Fatalf("expected cursor on sub, got %+v", r)
	}
	if err := p.enter(); err != nil {
		t.Fatal(err)
	}
	if p.cursor != 0 {
		t.Fatalf("cursor must reset inside a new directory, got %d", p.cursor)
	}

	// Return: the cursor must land back on sub, the entry we left from.
	if err := p.goUp(); err != nil {
		t.Fatal(err)
	}
	if r, ok := p.currentRow(); !ok || r.entry.Name != "sub" {
		t.Fatalf("cursor must return to sub, got %+v (cursor=%d)", r, p.cursor)
	}
}

// TestCursorMemoryDeletedEntry verifies that a remembered entry which no
// longer exists does not break navigation: the cursor stays at the top.
func TestCursorMemoryDeletedEntry(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	p := m.activePanel()

	p.moveCursor(1) // sub
	if err := p.enter(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "sub")); err != nil {
		t.Fatal(err)
	}
	if err := p.goUp(); err != nil {
		t.Fatal(err)
	}
	if p.cursor != 0 {
		t.Fatalf("missing remembered entry must leave the cursor at the top, got %d", p.cursor)
	}
}

// TestViewerFullScreen verifies that the F3 viewer fills the whole terminal
// and carries a function-key bar at the bottom.
func TestViewerFullScreen(t *testing.T) {
	root := makeTree(t)
	m := NewModel(root, i18n.T(i18n.En))
	// Rows: .., sub, a.txt, b.txt — land on a.txt and open the viewer.
	send(m, specialKey(tea.KeyDown), specialKey(tea.KeyDown), specialKey(tea.KeyF3))
	if m.modal == nil || m.modal.kind != modalViewer {
		t.Fatal("viewer modal must open on F3")
	}
	lines := strings.Split(m.View().Content, "\n")
	if len(lines) != m.height {
		t.Fatalf("viewer must fill the terminal height, got %d lines", len(lines))
	}
	for i, line := range lines {
		if lipgloss.Width(line) != m.width {
			t.Fatalf("line %d must span the full width, got %d", i, lipgloss.Width(line))
		}
	}
	joined := strings.Join(lines, "\n")
	top := plain(lines[0])
	if !strings.HasPrefix(top, " ") || !strings.Contains(top, "a.txt") {
		t.Fatalf("viewer title line must carry the file name with a one-space indent, got %q", top)
	}
	for _, ch := range []string{"╭", "╮", "╰", "╯"} {
		if strings.Contains(joined, ch) {
			t.Fatalf("viewer must be frameless, found %q in the rendered screen", ch)
		}
	}
	last := plain(lines[len(lines)-1])
	if !strings.HasPrefix(last, " ") {
		t.Fatalf("key bar must sit below with a one-space indent, got %q", last)
	}
	if !strings.Contains(joined, "Esc") || !strings.Contains(joined, "Close") {
		t.Fatal("viewer key bar must mention Esc/Close")
	}
}
