package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/a-silaev/twingo/internal/editor"
)

// openEditor opens the built-in editor (F4) for the regular file under the
// cursor. Editing inside archives and binary files is not supported.
func (m *Model) openEditor() error {
	p := m.activePanel()
	r, ok := p.currentRow()
	if !ok || r.isUp || r.entry.IsDir {
		return fmt.Errorf("editor opens regular files only")
	}
	if p.isArchive() {
		return fmt.Errorf("editing inside an archive is not supported")
	}
	target := filepath.Join(p.dir, r.entry.Name)
	f, err := p.fs.Open(target)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if isBinary(data) {
		return fmt.Errorf("binary files cannot be edited")
	}
	content := strings.ToValidUTF8(string(data), "\uFFFD")
	em := editor.New(target, content, func(s string) error {
		return os.WriteFile(target, []byte(s), 0o644)
	})
	// The editor opens mid-session, when no fresh WindowSizeMsg arrives, so
	// hand it the current terminal size explicitly.
	em.SetSize(m.width, m.height)
	m.editor = &em
	return nil
}

// updateEditor routes messages to the embedded editor model. When the user
// leaves the editor, the active panel is reloaded so external changes
// (e.g. Shift+F4) become visible.
func (m *Model) updateEditor(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd := m.editor.Update(msg)
	em, ok := updated.(editor.Model)
	if !ok {
		return m, nil
	}
	m.editor = &em
	if em.Closed() {
		m.editor = nil
		p := m.activePanel()
		if err := p.load(); err != nil {
			m.status = err.Error()
		} else {
			m.status = ""
		}
	}
	return m, cmd
}
