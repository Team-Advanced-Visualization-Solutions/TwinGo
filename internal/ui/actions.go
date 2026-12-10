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
	"github.com/a-silaev/twingo/internal/i18n"
)

// modalKind distinguishes dialog types.
type modalKind int

const (
	modalNone modalKind = iota
	modalConfirm
	modalInput
	modalFilter
	modalViewer
	modalHelp
	modalMenu
)

// menuEntry is one selectable item of the F2 menu.
type menuEntry struct {
	label string
	run   func() tea.Cmd
}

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
	helpBody       string      // static content of the F1 help window
	menuItems      []menuEntry // selectable items of the F2 menu
	menuCursor     int         // index of the highlighted menu item
	rawContent     string      // viewer source text
	isMarkdown     bool        // viewer file is a Markdown document
	mdMode         bool        // viewer shows rendered Markdown instead of raw text
}

// applyViewerContent refreshes the viewer viewport from the raw source,
// rendering Markdown when the file is Markdown and the markup mode is on.
func (mod *modalState) applyViewerContent() {
	content := mod.rawContent
	if mod.isMarkdown && mod.mdMode {
		content = renderMarkdown(content, mod.viewport.Width())
	}
	mod.viewport.SetContent(content)
}

// newTextInput builds a focused single-line input for modals.
func newTextInput(value, prompt string) textinput.Model {
	ti := textinput.New()
	ti.SetValue(value)
	ti.Prompt = prompt
	ti.Focus()
	return ti
}

// resize adapts modal components to the current terminal size. width is the
// panel width and height the panel list height; the modal frame consumes two
// border columns plus two padding columns on each side.
func (mod *modalState) resize(width, height int) {
	innerW := width - 6
	if innerW < 10 {
		innerW = 10
	}
	if mod.kind == modalViewer {
		mod.viewport.SetWidth(innerW)
		mod.viewport.SetHeight(max(height-3, 3))
	}
	mod.input.SetWidth(innerW)
}

// resizeFullscreen adapts the full-screen viewer to terminal dimensions: the
// title line and the function-key bar line consume two rows; there are no
// frame walls, so the viewport spans the full width.
func (mod *modalState) resizeFullscreen(width, height int) {
	if mod.kind != modalViewer {
		return
	}
	mod.viewport.SetWidth(max(width, 10))
	mod.viewport.SetHeight(max(height-2, 3))
}

// openFilterModal opens the real-time filter dialog.
func (m *Model) openFilterModal() {
	p := m.activePanel()
	m.modal = &modalState{
		kind:  modalFilter,
		title: m.tr.TitleFilter,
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
	var content, fullPath string
	if p.isArchive() {
		vpath := joinVirtual(p.innerDir, target)
		fullPath = p.archivePath + "#" + vpath
		rc, err := p.fs.Open(vpath)
		if err != nil {
			return err
		}
		defer rc.Close()
		content, err = readViewerContent(rc, r.entry, m.tr)
		if err != nil {
			return err
		}
	} else {
		fullPath = filepath.Join(p.dir, target)
		f, err := p.fs.Open(fullPath)
		if err != nil {
			return err
		}
		defer f.Close()
		content, err = readViewerContent(f, r.entry, m.tr)
		if err != nil {
			return err
		}
	}
	// The viewer is full-screen without a frame: the title line and the key
	// bar consume two lines. Markdown files open in the rendered mode with
	// soft wrapping on; "m" switches between markup and raw text.
	vp := viewport.New(viewport.WithWidth(max(m.width, 10)), viewport.WithHeight(max(m.height-2, 3)))
	lower := strings.ToLower(target)
	isMd := strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown")
	if isMd {
		vp.SoftWrap = true
	}
	m.modal = &modalState{
		kind:        modalViewer,
		title:       fmt.Sprintf("%s: %s", m.tr.TitleView, fullPath),
		viewport:    vp,
		rawContent:  content,
		isMarkdown:  isMd,
		mdMode:      isMd,
	}
	m.modal.applyViewerContent()
	return nil
}

// readViewerContent renders text content or a binary summary for the viewer.
func readViewerContent(rc io.Reader, entry fs.FileEntry, tr *i18n.Strings) (string, error) {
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
		info := fmt.Sprintf(tr.BinaryPreview,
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
	prompt := fmt.Sprintf(m.tr.CopyPrompt, len(targets), dst.title())

	m.modal = &modalState{
		kind:           modalConfirm,
		title:          m.tr.TitleCopy,
		prompt:         prompt,
		successMessage: fmt.Sprintf(m.tr.CopyDone, len(targets)),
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
		title: m.tr.TitleRename,
		input: newTextInput(old, ""),
		submit: func(newName string) error {
			newName = strings.TrimSpace(newName)
			if newName == "" || newName == old {
				return nil
			}
			if p.isArchive() {
				return fmt.Errorf("%s", m.tr.ErrArchiveRename)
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
		title: m.tr.TitleMkdir,
		input: newTextInput("", ""),
		submit: func(name string) error {
			name = strings.TrimSpace(name)
			if name == "" {
				return nil
			}
			if p.isArchive() {
				return fmt.Errorf("%s", m.tr.ErrArchiveMkdir)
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
	prompt := fmt.Sprintf(m.tr.DeletePrompt, len(targets))

	m.modal = &modalState{
		kind:           modalConfirm,
		title:          m.tr.TitleDelete,
		prompt:         prompt,
		successMessage: fmt.Sprintf(m.tr.DeleteDone, len(targets)),
		action: func() error {
			for _, name := range targets {
				if p.isArchive() {
					return fmt.Errorf("%s", m.tr.ErrArchiveDelete)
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

// openHelpModal opens the F1 help window.
func (m *Model) openHelpModal() {
	m.modal = &modalState{kind: modalHelp, title: m.tr.TitleHelp, helpBody: m.tr.HelpText}
}

// openMenuModal opens the F2 menu with the classic NC actions.
func (m *Model) openMenuModal() {
	p := m.activePanel()
	hidden := m.tr.MenuOff
	if p.showHidden {
		hidden = m.tr.MenuOn
	}
	m.modal = &modalState{
		kind:  modalMenu,
		title: m.tr.TitleMenu,
		menuItems: []menuEntry{
			{
				label: fmt.Sprintf(m.tr.MenuHiddenFiles, hidden),
				run: func() tea.Cmd {
					p.showHidden = !p.showHidden
					if err := p.load(); err != nil {
						m.status = err.Error()
					} else {
						m.status = ""
					}
					return nil
				},
			},
			{
				label: m.tr.MenuFilter,
				run: func() tea.Cmd {
					m.openFilterModal()
					return nil
				},
			},
			{
				label: m.tr.MenuExit,
				run: func() tea.Cmd {
					m.quitting = true
					return tea.Quit
				},
			},
		},
	}
}
