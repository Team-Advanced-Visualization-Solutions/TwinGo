package fs

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// makeZipFixture builds a zip archive with known content.
func makeZipFixture(t *testing.T) string {
	t.Helper()
	archivePath := filepath.Join(t.TempDir(), "test.zip")
	f, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	w := zip.NewWriter(f)
	files := map[string]string{
		"hello.txt":         "hello world",
		"docs/readme.md":    "# readme",
		"docs/sub/note.txt": "nested note",
		"emptydir/.keep":    "",
	}
	for name, content := range files {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		hdr.SetModTime(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC))
		fw, err := w.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(fw, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return archivePath
}

// makeTarGzFixture builds a tar.gz archive with known content.
func makeTarGzFixture(t *testing.T) string {
	t.Helper()
	archivePath := filepath.Join(t.TempDir(), "test.tar.gz")
	f, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	files := map[string]string{
		"hello.txt":         "hello world",
		"docs/readme.md":    "# readme",
		"docs/sub/note.txt": "nested note",
	}
	for name, content := range files {
		hdr := &tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(content)),
			ModTime:  time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return archivePath
}

func TestArchiveListRoot(t *testing.T) {
	a, err := NewArchiveFileSystem(makeZipFixture(t))
	if err != nil {
		t.Fatal(err)
	}

	entries, err := a.List("/")
	if err != nil {
		t.Fatal(err)
	}
	// hello.txt (file), docs (dir), emptydir (dir) — dirs first.
	if len(entries) != 3 {
		t.Fatalf("expected 3 root entries, got %d: %+v", len(entries), entries)
	}
	if !entries[0].IsDir || entries[0].Name != "docs" {
		t.Errorf("expected docs dir first, got %+v", entries[0])
	}
}

func TestArchiveNavigateNestedDirs(t *testing.T) {
	a, err := NewArchiveFileSystem(makeZipFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if !a.IsDir("docs") {
		t.Error("docs must be a dir")
	}
	if !a.IsDir("docs/sub") {
		t.Error("docs/sub must be an implicit dir")
	}

	entries, err := a.List("docs")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries in docs, got %d: %+v", len(entries), entries)
	}
}

func TestArchiveListParentOfRoot(t *testing.T) {
	a, err := NewArchiveFileSystem(makeZipFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := a.List("/")
	if err != nil {
		t.Fatal(err)
	}
	parent, err := a.List("..")
	if err != nil {
		t.Fatal(err)
	}
	if len(parent) != len(entries) {
		t.Errorf("parent of root must equal root listing: %d vs %d", len(parent), len(entries))
	}
}

func TestArchiveOpenFile(t *testing.T) {
	for _, fixture := range []func(*testing.T) string{makeZipFixture, makeTarGzFixture} {
		a, err := NewArchiveFileSystem(fixture(t))
		if err != nil {
			t.Fatal(err)
		}
		rc, err := a.Open("docs/sub/note.txt")
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if _, err := io.Copy(&buf, rc); err != nil {
			t.Fatal(err)
		}
		rc.Close()
		if buf.String() != "nested note" {
			t.Errorf("unexpected content: %q", buf.String())
		}
	}
}

func TestArchiveStat(t *testing.T) {
	a, err := NewArchiveFileSystem(makeZipFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	entry, err := a.Stat("hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Size != int64(len("hello world")) || entry.IsDir {
		t.Errorf("unexpected stat: %+v", entry)
	}
	if _, err := a.Stat("missing.txt"); err == nil {
		t.Error("expected error for missing entry")
	}
}

func TestArchiveOpenMissingAndDir(t *testing.T) {
	a, err := NewArchiveFileSystem(makeZipFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Open("nope.txt"); err == nil {
		t.Error("expected error for missing file")
	}
	if _, err := a.Open("docs"); err == nil {
		t.Error("expected error for opening a dir")
	}
}

func TestArchiveReadOnlyOperations(t *testing.T) {
	a, err := NewArchiveFileSystem(makeZipFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.MakeDir("x"); err != ErrReadOnly {
		t.Errorf("MakeDir: expected ErrReadOnly, got %v", err)
	}
	if err := a.Delete("hello.txt"); err != ErrReadOnly {
		t.Errorf("Delete: expected ErrReadOnly, got %v", err)
	}
	if err := a.Copy("hello.txt", "copy.txt"); err != ErrReadOnly {
		t.Errorf("Copy: expected ErrReadOnly, got %v", err)
	}
	if err := a.Move("hello.txt", "moved.txt"); err != ErrReadOnly {
		t.Errorf("Move: expected ErrReadOnly, got %v", err)
	}
}

func TestNewArchiveUnsupportedExtension(t *testing.T) {
	p := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewArchiveFileSystem(p); err != ErrNotArchives {
		t.Errorf("expected ErrNotArchives, got %v", err)
	}
}

func TestNewArchiveCorrupted(t *testing.T) {
	p := filepath.Join(t.TempDir(), "broken.zip")
	if err := os.WriteFile(p, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewArchiveFileSystem(p); err == nil {
		t.Error("expected error for corrupted archive")
	}
}

func TestNewArchivePlainTar(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "plain.tar")
	f, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(f)
	content := "plain tar content"
	if err := tw.WriteHeader(&tar.Header{
		Name:     "data.txt",
		Mode:     0o644,
		Size:     int64(len(content)),
		Typeflag: tar.TypeReg,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(tw, content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	a, err := NewArchiveFileSystem(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	rc, err := a.Open("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != content {
		t.Errorf("unexpected content: %q", data)
	}
}
