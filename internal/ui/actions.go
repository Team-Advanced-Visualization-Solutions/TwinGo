package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/a-silaev/twingo/internal/fs"
)

// modalKind distinguishes dialog types.
type modalKind int

const (
	modalNone modalKind = iota
	modalConfirm
	modalInput
	modalFilter
	modalViewer
)

// modalState describes an open dialog.
type modalState struct {
	kind           modalKind
	title          string
	prompt         string
	successMessage string
	input          textinput.Model
	viewport       viewport.Model
	action         func() error
	submit         func(string) error
}

// newTextInput builds a focused single-line input for modals.
func newTextInput(value, prompt string) textinput.Model {
	ti := textinput.New()
	ti.SetValue(value)
	ti.Prompt = prompt
	ti.Focus()
	return ti
}

// resize adapts modal components to the current terminal size.
func (mod *modalState) resize(width, height int) {
	if mod.kind == modalViewer {
		mod.viewport.SetWidth(width)
		mod.viewport.SetHeight(height)
	}
	mod.input.SetWidth(width)
}

// openFilterModal opens the real-time filter dialog.
func (m *Model) openFilterModal() {
	p := m.activePanel()
	m.modal = &modalState{
		kind:  modalFilter,
		title: "Filter",
		input: newTextInput(p.filter, "/ "),
	}
}

// openViewer opens the F3 viewer for the entry under the cursor.
func (m *Model) openViewer() error {
	p := m.activePanel()
	r, ok := p.currentRow()
	if !ok || r.isUp {
		return nil
	}
	target := r.entry.Name
	var content string
	if p.isArchive() {
		vpath := joinVirtual(p.innerDir, target)
		rc, err := p.fs.Open(vpath)
		if err != nil {
			return err
		}
		defer rc.Close()
		content, err = readViewerContent(rc, r.entry)
		if err != nil {
			return err
		}
	} else {
		f, err := p.fs.Open(filepath.Join(p.dir, target))
		if err != nil {
			return err
		}
		defer f.Close()
		content, err = readViewerContent(f, r.entry)
		if err != nil {
			return err
		}
	}
	vp := viewport.New(viewport.WithWidth(m.panelWidth()), viewport.WithHeight(m.listHeight()))
	vp.SetContent(content)
	m.modal = &modalState{
		kind:     modalViewer,
		title:    "View: " + target,
		viewport: vp,
	}
	return nil
}

// readViewerContent renders text content or a binary summary for the viewer.
func readViewerContent(rc io.Reader, entry fs.FileEntry) (string, error) {
	const maxBytes = 64 * 1024
	data, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		return "", err
	}
	truncated := len(data) > maxBytes
	if truncated {
		data = data[:maxBytes]
	}
	if isBinary(data) {
		info := fmt.Sprintf("Binary file: %s\nSize: %d bytes\nModified: %s\n\nNo textual preview available.",
			entry.Name, entry.Size, entry.ModTime.Format("2006-01-02 15:04:05"))
		return info, nil
	}
	text := strings.ToValidUTF8(string(data), "\uFFFD")
	if truncated {
		text += "\n\n[truncated]"
	}
	return text, nil
}

// isBinary heuristically detects binary content by NUL bytes.
func isBinary(data []byte) bool {
	for _, b := range data {
		if b == 0 {
			return true
		}
	}
	return false
}

// openCopyModal asks for confirmation and copies the selection (or the cursor
// entry) from the active panel into the other panel's directory.
func (m *Model) openCopyModal() {
	src := m.activePanel()
	dst := m.otherPanel()
	r, ok := src.currentRow()
	if !ok || r.isUp {
		return
	}
	var targets []fs.FileEntry
	if len(src.selected) > 0 {
		for _, e := range src.entries {
			if src.selected[e.Name] {
				targets = append(targets, e)
			}
		}
	} else {
		targets = []fs.FileEntry{r.entry}
	}

	names := make([]string, len(targets))
	for i, e := range targets {
		names[i] = e.Name
	}
	prompt := fmt.Sprintf("Copy %d item(s) to %s?", len(targets), dst.title())

	m.modal = &modalState{
		kind:           modalConfirm,
		title:          "Copy",
		prompt:         prompt,
		successMessage: fmt.Sprintf("Copied %d item(s)", len(targets)),
		action: func() error {
			dstDir := dst.currentDir()
			for _, e := range targets {
				if err := copyEntry(src, e, dstDir); err != nil {
					return err
				}
			}
			return dst.load()
		},
	}
}

// copyEntry copies one entry from source panel into dstDir (an OS directory),
// recursing into directories and extracting archive members transparently.
func copyEntry(src *panel, entry fs.FileEntry, dstDir string) error {
	osfs := fs.NewOSFileSystem()
	if entry.IsDir {
		dstPath := filepath.Join(dstDir, entry.Name)
		if err := osfs.MakeDir(dstPath); err != nil {
			return err
		}
		var inner string
		if src.isArchive() {
			inner = joinVirtual(src.innerDir, entry.Name)
		}
		children, err := src.fs.List(inner)
		if err != nil {
			return err
		}
		for _, child := range children {
			if err := copyEntry(src, child, dstPath); err != nil {
				return err
			}
		}
		return nil
	}

	dstPath := filepath.Join(dstDir, entry.Name)
	if src.isArchive() {
		rc, err := src.fs.Open(joinVirtual(src.innerDir, entry.Name))
		if err != nil {
			return err
		}
		defer rc.Close()
		return writeFile(dstPath, rc)
	}
	return osfs.CopyFile(filepath.Join(src.dir, entry.Name), dstPath)
}

// writeFile streams r into a new file at dstPath with 0644 permissions.
func writeFile(dstPath string, r io.Reader) error {
	f, err := os.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// openRenameModal opens the F6 rename/move dialog.
func (m *Model) openRenameModal() {
	p := m.activePanel()
	r, ok := p.currentRow()
	if !ok || r.isUp {
		return
	}
	old := r.entry.Name
	m.modal = &modalState{
		kind:  modalInput,
		title: "Rename / Move",
		input: newTextInput(old, ""),
		submit: func(newName string) error {
			newName = strings.TrimSpace(newName)
			if newName == "" || newName == old {
				return nil
			}
			if p.isArchive() {
				return fmt.Errorf("renaming inside an archive is not supported")
			}
			if err := p.fs.Move(filepath.Join(p.dir, old), filepath.Join(p.dir, newName)); err != nil {
				return err
			}
			if err := p.load(); err != nil {
				return err
			}
			p.cursor = clampCursor(p.rows(), len(p.rows())-1)
			return nil
		},
	}
}

// openMkdirModal opens the F7 create-directory dialog.
func (m *Model) openMkdirModal() {
	p := m.activePanel()
	m.modal = &modalState{
		kind:  modalInput,
		title: "Create directory",
		input: newTextInput("", ""),
		submit: func(name string) error {
			name = strings.TrimSpace(name)
			if name == "" {
				return nil
			}
			if p.isArchive() {
				return fmt.Errorf("creating directories inside an archive is not supported")
			}
			if err := p.fs.MakeDir(filepath.Join(p.dir, name)); err != nil {
				return err
			}
			if err := p.load(); err != nil {
				return err
			}
			p.cursor = clampCursor(p.rows(), len(p.rows())-1)
			return nil
		},
	}
}

// openDeleteModal asks for confirmation and deletes the selection (or cursor
// entry) from the active panel.
func (m *Model) openDeleteModal() {
	p := m.activePanel()
	r, ok := p.currentRow()
	if !ok || r.isUp {
		return
	}
	var targets []string
	if len(p.selected) > 0 {
		targets = p.selectedNames()
	} else {
		targets = []string{r.entry.Name}
	}
	prompt := fmt.Sprintf("Delete %d item(s)? This cannot be undone.", len(targets))

	m.modal = &modalState{
		kind:           modalConfirm,
		title:          "Delete",
		prompt:         prompt,
		successMessage: fmt.Sprintf("Deleted %d item(s)", len(targets)),
		action: func() error {
			for _, name := range targets {
				if p.isArchive() {
					return fmt.Errorf("deleting inside an archive is not supported")
				}
				if err := p.fs.Delete(filepath.Join(p.dir, name)); err != nil {
					return err
				}
			}
			p.selected = map[string]bool{}
			if err := p.load(); err != nil {
				return err
			}
			p.cursor = clampCursor(p.rows(), len(p.rows())-1)
			return nil
		},
	}
}

// joinVirtual joins a virtual archive path safely.
func joinVirtual(inner, name string) string {
	if inner == "" {
		return name
	}
	return inner + "/" + name
}

// clampCursor keeps the cursor within the row list bounds.
func clampCursor(rows []row, idx int) int {
	if idx < 0 {
		return 0
	}
	if idx >= len(rows) {
		return len(rows) - 1
	}
	return idx
}

var _ tea.Model = (*Model)(nil)
