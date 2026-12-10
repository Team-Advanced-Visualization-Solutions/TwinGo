// Package fs provides a filesystem abstraction used by the TwinGo file manager.
// It defines a common FileSystem interface with two implementations:
// OSFileSystem (real OS files) and ArchiveFileSystem (read-only VFS over archives).
package fs

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"time"
)

// FileEntry describes a single directory entry.
type FileEntry struct {
	Name    string
	Size    int64
	ModTime time.Time
	IsDir   bool
	Mode    os.FileMode // permission and mode bits (drwxr-xr-x etc.)
}

// FileSystem is the abstraction both the OS and archive backends implement.
type FileSystem interface {
	// List returns directory entries of dir sorted: directories first, then files,
	// each group alphabetically (case-insensitive).
	List(dir string) ([]FileEntry, error)
	// IsDir reports whether the given path is a directory inside this filesystem.
	IsDir(path string) bool
	// Stat returns metadata for a single entry.
	Stat(path string) (FileEntry, error)
	// Open opens a file for reading.
	Open(path string) (io.ReadCloser, error)
	// MakeDir creates a directory (including parents) at the given path.
	MakeDir(path string) error
	// Delete removes a file or directory recursively.
	Delete(path string) error
	// Copy copies src to dst. For directories it is recursive.
	Copy(src, dst string) error
	// Move moves or renames src to dst (copy + delete across boundaries if needed).
	Move(src, dst string) error
}

// Sentinel errors shared by all implementations.
var (
	ErrNotFound    = fs.ErrNotExist
	ErrPermission  = fs.ErrPermission
	ErrReadOnly    = errors.New("filesystem is read-only")
	ErrNotArchives = errors.New("unsupported archive format")
)
