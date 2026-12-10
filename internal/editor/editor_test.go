package editor

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/a-silaev/twingo/internal/i18n"
)

func newTestModel(t *testing.T, content string, save func(string) error) Model {
	t.Helper()
	m := New("test.txt", content, save, i18n.T(i18n.En))
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return updated.(Model)
}

func press(r rune, text string) tea.Msg {
	return tea.KeyPressMsg{Code: r, Text: text}
}

// send applies a message to the model and returns the updated value.
func send(m Model, msg tea.Msg) Model {
	updated, _ := m.Update(msg)
	return updated.(Model)
}

func TestDirtyFlag(t *testing.T) {
	m := newTestModel(t, "hello", nil)
	if m.Dirty() {
		t.Fatalf("fresh model must not be dirty")
	}
	m = send(m, press('x', "x"))
	if !m.Dirty() {
		t.Fatalf("typing must mark the buffer dirty")
	}
	if !strings.Contains(m.View().Content, "Modified") {
		t.Fatalf("screen must show the dirty marker, got %q", m.View().Content)
	}
}

// TestTitleStatusFragment checks that the dirty marker and the saved message
// are rendered in the title line: the dirty marker without square brackets,
// and the saved message never repeats the file name.
func TestTitleStatusFragment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "b.txt")
	save := func(content string) error { return os.WriteFile(path, []byte(content), 0o644) }
	m := newTestModel(t, "hello", save)

	m = send(m, press('x', "x"))
	title := editorPlain(strings.Split(m.View().Content, "\n")[0])
	if !strings.Contains(title, "Modified") {
		t.Fatalf("title line must show the dirty marker, got %q", title)
	}
	if strings.Contains(title, "[") {
		t.Fatalf("dirty marker must not use square brackets, got %q", title)
	}

	m = send(m, tea.KeyPressMsg{Code: 's', Text: "s", Mod: tea.ModCtrl})
	if m.Dirty() {
		t.Fatal("buffer must not be dirty after save")
	}
	lines := strings.Split(m.View().Content, "\n")
	title = editorPlain(lines[0])
	if !strings.Contains(title, "Saved") {
		t.Fatalf("title line must show the saved message, got %q", title)
	}
	if strings.Contains(title, "b.txt") {
		t.Fatalf("saved message must not repeat the file name, got %q", title)
	}
	last := editorPlain(lines[len(lines)-1])
	if strings.Contains(last, "Modified") || strings.Contains(last, "Saved") {
		t.Fatalf("bottom bar must not show status messages, got %q", last)
	}
}

func TestSaveCtrlS(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "saved.txt")
	var saved string
	save := func(content string) error {
		saved = content
		return os.WriteFile(path, []byte(content), 0o644)
	}
	m := newTestModel(t, "hello world", save)

	// The editor opens at the first position; move to the end and type.
	m.ta.CursorEnd()
	m = send(m, press('!', "!"))
	m = send(m, tea.KeyPressMsg{Code: 's', Text: "s", Mod: tea.ModCtrl})

	if saved != "hello world!" {
		t.Fatalf("save got %q, want %q", saved, "hello world!")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "hello world!" {
		t.Fatalf("file content %q err %v", string(data), err)
	}
	if m.Dirty() {
		t.Fatalf("buffer must be clean after save")
	}
	if !strings.Contains(m.status, "Saved") {
		t.Fatalf("status must report save, got %q", m.status)
	}
}

func TestSaveFailure(t *testing.T) {
	m := newTestModel(t, "data", func(string) error {
		return os.ErrPermission
	})
	m = send(m, press('x', "x")) // make the buffer dirty
	m = send(m, tea.KeyPressMsg{Code: 's', Text: "s", Mod: tea.ModCtrl})
	if !strings.Contains(m.status, "Save failed") {
		t.Fatalf("status must report failure, got %q", m.status)
	}
	if !m.Dirty() {
		t.Fatalf("buffer must stay dirty after failed save")
	}
}

func TestCleanExitImmediate(t *testing.T) {
	m := newTestModel(t, "clean", nil)
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if !m.Closed() {
		t.Fatalf("clean buffer must close on Esc without confirmation")
	}
}

func TestExitConfirmation(t *testing.T) {
	m := newTestModel(t, "dirty content", nil)
	m = send(m, press('z', "z"))

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.Closed() {
		t.Fatalf("dirty buffer must not close immediately")
	}
	if m.mode != modeConfirmExit {
		t.Fatalf("must enter confirm mode, got %v", m.mode)
	}
	if !strings.Contains(m.View().Content, "Unsaved changes") {
		t.Fatalf("confirm prompt missing in view")
	}

	m = send(m, press('n', "n"))
	if m.Closed() || m.mode != modeEdit {
		t.Fatalf("'n' must cancel the exit, closed=%v mode=%v", m.Closed(), m.mode)
	}

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	m = send(m, press('y', "y"))
	if !m.Closed() {
		t.Fatalf("'y' must confirm the exit")
	}
}

func TestF10Exit(t *testing.T) {
	m := newTestModel(t, "clean", nil)
	m = send(m, tea.KeyPressMsg{Code: tea.KeyF10})
	if !m.Closed() {
		t.Fatalf("F10 must close a clean buffer")
	}
}

func TestSearchFindsAndMovesCursor(t *testing.T) {
	m := newTestModel(t, "hello world hello", nil)

	m = send(m, tea.KeyPressMsg{Code: 'f', Text: "f", Mod: tea.ModCtrl})
	if m.mode != modeSearch {
		t.Fatalf("Ctrl+F must enter search mode, got %v", m.mode)
	}
	for _, r := range "world" {
		m = send(m, press(r, string(r)))
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.mode != modeEdit {
		t.Fatalf("Enter must leave search mode, got %v", m.mode)
	}
	if m.ta.Line() != 0 || m.ta.Column() != 6 {
		t.Fatalf("cursor must land on the match (line %d col %d)", m.ta.Line(), m.ta.Column())
	}
	if !strings.Contains(m.status, "Found") {
		t.Fatalf("status must report the found match, got %q", m.status)
	}
}

func TestSearchWrapsAround(t *testing.T) {
	m := newTestModel(t, "first line\nsecond line\nfirst again", nil)
	// Move the cursor to the last line.
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnd})
	m = send(m, tea.KeyPressMsg{Code: tea.KeyDown})
	m = send(m, tea.KeyPressMsg{Code: tea.KeyDown})

	m = send(m, tea.KeyPressMsg{Code: 'f', Text: "f", Mod: tea.ModCtrl})
	for _, r := range "first" {
		m = send(m, press(r, string(r)))
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.ta.Line() != 0 {
		t.Fatalf("search must wrap to the first match, line %d", m.ta.Line())
	}
	if m.ta.Column() != 0 {
		t.Fatalf("cursor column after wrap = %d, want 0", m.ta.Column())
	}
}

func TestSearchNotFound(t *testing.T) {
	m := newTestModel(t, "abc", nil)
	m = send(m, tea.KeyPressMsg{Code: 'f', Text: "f", Mod: tea.ModCtrl})
	for _, r := range "xyz" {
		m = send(m, press(r, string(r)))
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if !strings.Contains(m.status, "Not found") {
		t.Fatalf("status must report not-found, got %q", m.status)
	}
}

func TestSearchCancelWithEsc(t *testing.T) {
	m := newTestModel(t, "abc", nil)
	m = send(m, tea.KeyPressMsg{Code: 'f', Text: "f", Mod: tea.ModCtrl})
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.mode != modeEdit {
		t.Fatalf("Esc must cancel search, got %v", m.mode)
	}
}

func TestShiftF4WithoutEditorEnv(t *testing.T) {
	// Shift+F4 on a path launches $EDITOR; with an empty path it must
	// report an error instead of crashing.
	m := New("", "content", nil, i18n.T(i18n.En))
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyF4, Mod: tea.ModShift})
	m = updated.(Model)
	if cmd != nil {
		t.Fatalf("no external editor command expected for empty path")
	}
	if !strings.Contains(m.status, "External editor requires") {
		t.Fatalf("status must explain the missing path, got %q", m.status)
	}
}

// editorPlain strips SGR escape sequences from a rendered line.
var editorAnsiSeqRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

func editorPlain(s string) string {
	return editorAnsiSeqRe.ReplaceAllString(s, "")
}

// TestTitleCarriesStatusNoGutter guards the frameless editor layout: the
// status fragment lives in the green title line after the file name, and the
// textarea gutters (┃ prompt and line numbers) are gone.
func TestTitleCarriesStatusNoGutter(t *testing.T) {
	em := New("file.txt", "hello\nworld", nil, i18n.T(i18n.En))
	em.SetSize(100, 30)
	content := em.View().Content
	lines := strings.Split(content, "\n")
	// The editor opens with the cursor at the first position (line 1, col 1).
	if !strings.Contains(lines[0], "file.txt") || !strings.Contains(lines[0], "Ln 1, Col 1") {
		t.Fatalf("title line must carry the file name and cursor status, got %q", lines[0])
	}
	if strings.Contains(content, "┃") {
		t.Fatal("textarea prompt gutter must be removed, got ┃ in the rendered screen")
	}
	// No line numbers: the first body line starts with the file text.
	if !strings.HasPrefix(editorPlain(lines[1]), "hello") {
		t.Fatalf("line-number gutter must be removed, got %q", editorPlain(lines[1]))
	}
}

func TestViewRendersAltScreen(t *testing.T) {
	m := newTestModel(t, "some text", nil)
	v := m.View()
	if !v.AltScreen {
		t.Fatalf("editor must request the alt screen")
	}
	// The cursor sits on the first character, so the rendered bytes are split
	// by the virtual cursor's escape sequences; strip them before matching.
	if !strings.Contains(editorPlain(v.Content), "some text") {
		t.Fatalf("view must contain the buffer content")
	}
}

// TestSetSizeAndKeysBar verifies that the editor adopts the terminal size
// handed over by the host UI and shows the function-key bar at the bottom.
func TestSetSizeAndKeysBar(t *testing.T) {
	em := New("notes.txt", "hello world\n", nil, i18n.T(i18n.En))
	em.SetSize(100, 30)
	lines := strings.Split(em.View().Content, "\n")
	if len(lines) != 30 {
		t.Fatalf("editor must fill the terminal height, got %d lines", len(lines))
	}
	for i, line := range lines {
		if lipgloss.Width(line) != 100 {
			t.Fatalf("line %d must span the full width, got %d", i, lipgloss.Width(line))
		}
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"Ctrl+S", "Ctrl+F", "Shift+F4", "Esc/F10"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("key bar must mention %q", want)
		}
	}
}
