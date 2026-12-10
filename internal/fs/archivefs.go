package fs

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path"
	"strings"
)

// ArchiveFileSystem is a read-only virtual filesystem over an archive
// (.zip, .tar, .tar.gz, .tgz). It transparently exposes archive contents
// as directories so the UI can navigate inside archives.
type ArchiveFileSystem struct {
	path    string
	entries map[string]FileEntry // virtual path -> metadata (slash-separated, no leading "/")
}

// archiveKind identifies the archive format.
type archiveKind int

const (
	kindZip archiveKind = iota
	kindTar
	kindTarGz
)

// NewArchiveFileSystem opens the archive at archivePath and builds a virtual index.
func NewArchiveFileSystem(archivePath string) (*ArchiveFileSystem, error) {
	kind, err := detectArchiveKind(archivePath)
	if err != nil {
		return nil, err
	}
	index, err := buildIndex(archivePath, kind)
	if err != nil {
		return nil, err
	}
	return &ArchiveFileSystem{path: archivePath, entries: index}, nil
}

// detectArchiveKind maps the file extension to an archive format.
func detectArchiveKind(archivePath string) (archiveKind, error) {
	lower := strings.ToLower(archivePath)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		return kindZip, nil
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return kindTarGz, nil
	case strings.HasSuffix(lower, ".tar"):
		return kindTar, nil
	default:
		return 0, ErrNotArchives
	}
}

// buildIndex walks the archive and indexes every entry by virtual path.
func buildIndex(archivePath string, kind archiveKind) (map[string]FileEntry, error) {
	index := map[string]FileEntry{}
	switch kind {
	case kindZip:
		if err := indexZip(archivePath, index); err != nil {
			return nil, err
		}
	case kindTar, kindTarGz:
		if err := indexTar(archivePath, kind, index); err != nil {
			return nil, err
		}
	}
	return index, nil
}

func indexZip(archivePath string, index map[string]FileEntry) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		name := normalizeVirtualPath(f.Name)
		if name == "" {
			continue
		}
		info := f.FileInfo()
		index[name] = FileEntry{
			Name:    path.Base(name),
			Size:    info.Size(),
			ModTime: info.ModTime(),
			IsDir:   info.IsDir(),
			Mode:    info.Mode(),
		}
		// Index intermediate directories so navigation works even when
		// the archive lacks explicit directory entries.
		indexVirtualDirs(name, index)
	}
	return nil
}

func indexTar(archivePath string, kind archiveKind, index map[string]FileEntry) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	var r io.Reader = f
	if kind == kindTarGz {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer gz.Close()
		r = gz
	}

	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := normalizeVirtualPath(hdr.Name)
		if name == "" {
			continue
		}
		index[name] = FileEntry{
			Name:    path.Base(name),
			Size:    hdr.Size,
			ModTime: hdr.ModTime,
			IsDir:   hdr.Typeflag == tar.TypeDir,
			Mode:    hdr.FileInfo().Mode(),
		}
		indexVirtualDirs(name, index)
	}
}

// normalizeVirtualPath converts an archive entry name to a clean
// slash-separated virtual path without leading or trailing slashes.
func normalizeVirtualPath(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Clean("/" + name)
	return strings.TrimPrefix(name, "/")
}

// indexVirtualDirs ensures every ancestor directory of name exists in the index.
func indexVirtualDirs(name string, index map[string]FileEntry) {
	dir := path.Dir(name)
	for dir != "." && dir != "/" && dir != "" {
		if _, ok := index[dir]; ok {
			return
		}
		index[dir] = FileEntry{
			Name:  path.Base(dir),
			IsDir: true,
			Mode:  os.ModeDir | 0o755,
		}
		dir = path.Dir(dir)
	}
}

// List returns children of the virtual directory dir.
func (a *ArchiveFileSystem) List(dir string) ([]FileEntry, error) {
	// normalizeVirtualPath maps ".." and "/" to "", so the parent of the
	// root safely resolves to the root itself.
	dir = normalizeVirtualPath(dir)
	children := map[string]FileEntry{}
	for vpath, entry := range a.entries {
		parent := path.Dir(vpath)
		if parent == "." {
			parent = ""
		}
		if parent == dir && vpath != dir {
			children[entry.Name] = entry
		}
	}
	entries := make([]FileEntry, 0, len(children))
	for _, entry := range children {
		entries = append(entries, entry)
	}
	sortEntries(entries)
	return entries, nil
}

// IsDir reports whether the virtual path is a directory.
func (a *ArchiveFileSystem) IsDir(vpath string) bool {
	entry, ok := a.entries[normalizeVirtualPath(vpath)]
	return ok && entry.IsDir
}

// Stat returns metadata for a virtual path.
func (a *ArchiveFileSystem) Stat(vpath string) (FileEntry, error) {
	entry, ok := a.entries[normalizeVirtualPath(vpath)]
	if !ok {
		return FileEntry{}, ErrNotFound
	}
	return entry, nil
}

// Open returns a reader over the file content inside the archive.
func (a *ArchiveFileSystem) Open(vpath string) (io.ReadCloser, error) {
	vpath = normalizeVirtualPath(vpath)
	entry, ok := a.entries[vpath]
	if !ok {
		return nil, ErrNotFound
	}
	if entry.IsDir {
		return nil, ErrPermission
	}
	kind, err := detectArchiveKind(a.path)
	if err != nil {
		return nil, err
	}
	switch kind {
	case kindZip:
		return openZipFile(a.path, vpath)
	case kindTar, kindTarGz:
		return openTarFile(a.path, kind, vpath)
	default:
		return nil, ErrNotArchives
	}
}

func openZipFile(archivePath, vpath string) (io.ReadCloser, error) {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, err
	}
	for _, f := range r.File {
		if normalizeVirtualPath(f.Name) == vpath {
			rc, err := f.Open()
			if err != nil {
				r.Close()
				return nil, err
			}
			return &closingZipFile{ReadCloser: rc, reader: r}, nil
		}
	}
	r.Close()
	return nil, ErrNotFound
}

// closingZipFile keeps the underlying zip.Reader alive while the file is open.
type closingZipFile struct {
	io.ReadCloser
	reader *zip.ReadCloser
}

func (c *closingZipFile) Close() error {
	err := c.ReadCloser.Close()
	if cerr := c.reader.Close(); err == nil {
		err = cerr
	}
	return err
}

func openTarFile(archivePath string, kind archiveKind, vpath string) (io.ReadCloser, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return nil, err
	}
	var r io.Reader = f
	if kind == kindTarGz {
		gz, err := gzip.NewReader(f)
		if err != nil {
			f.Close()
			return nil, err
		}
		r = gz
	}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			f.Close()
			return nil, ErrNotFound
		}
		if err != nil {
			f.Close()
			return nil, err
		}
		if normalizeVirtualPath(hdr.Name) == vpath {
			// The tar stream is sequential: buffer the entry into memory and
			// close the underlying file right away.
			data, err := io.ReadAll(tr)
			closeErr := f.Close()
			if err != nil {
				return nil, err
			}
			if closeErr != nil {
				return nil, closeErr
			}
			return io.NopCloser(bytes.NewReader(data)), nil
		}
	}
}

// MakeDir is not supported — archives are read-only.
func (a *ArchiveFileSystem) MakeDir(string) error { return ErrReadOnly }

// Delete is not supported — archives are read-only.
func (a *ArchiveFileSystem) Delete(string) error { return ErrReadOnly }

// Copy inside an archive is not supported; extraction is done by the UI
// via Open + writing to another FileSystem.
func (a *ArchiveFileSystem) Copy(string, string) error { return ErrReadOnly }

// Move is not supported — archives are read-only.
func (a *ArchiveFileSystem) Move(string, string) error { return ErrReadOnly }
