package fs

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func newTestTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	// directories first in sort order
	if err := os.MkdirAll(filepath.Join(root, "beta"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "alpha", "nested", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "zebra.txt"), []byte("z"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "apple.txt"), []byte("aa"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Alpha.TXT"), []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestListSortsDirsFirst(t *testing.T) {
	root := newTestTree(t)
	f := NewOSFileSystem()

	entries, err := f.List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 {
		t.Fatalf("expected 5 entries, got %d", len(entries))
	}
	// dirs before files
	if !entries[0].IsDir || !entries[1].IsDir {
		t.Errorf("first two entries must be dirs, got %+v", entries[:2])
	}
	if entries[0].Name != "alpha" || entries[1].Name != "beta" {
		t.Errorf("dirs not sorted alphabetically: %s, %s", entries[0].Name, entries[1].Name)
	}
	// files after dirs, case-insensitive order
	if entries[2].IsDir {
		t.Error("entry 2 must be a file")
	}
	names := []string{entries[2].Name, entries[3].Name, entries[4].Name}
	want := []string{"Alpha.TXT", "apple.txt", "zebra.txt"}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("file order mismatch at %d: got %v, want %v", i, names, want)
		}
	}
}

func TestListMissingDir(t *testing.T) {
	f := NewOSFileSystem()
	if _, err := f.List(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("expected error for missing directory")
	}
}

func TestStatAndIsDir(t *testing.T) {
	root := newTestTree(t)
	f := NewOSFileSystem()

	entry, err := f.Stat(filepath.Join(root, "apple.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if entry.Name != "apple.txt" || entry.Size != 2 || entry.IsDir {
		t.Errorf("unexpected stat: %+v", entry)
	}
	if !f.IsDir(filepath.Join(root, "alpha")) {
		t.Error("alpha must be a dir")
	}
	if f.IsDir(filepath.Join(root, "apple.txt")) {
		t.Error("apple.txt must not be a dir")
	}
	if f.IsDir(filepath.Join(root, "missing")) {
		t.Error("missing path must not be a dir")
	}
}

func TestMakeDir(t *testing.T) {
	root := t.TempDir()
	f := NewOSFileSystem()

	target := filepath.Join(root, "a", "b", "c")
	if err := f.MakeDir(target); err != nil {
		t.Fatal(err)
	}
	if !f.IsDir(target) {
		t.Fatal("directory was not created")
	}
}

func TestCopyFile(t *testing.T) {
	root := newTestTree(t)
	f := NewOSFileSystem()

	dst := filepath.Join(root, "copy.txt")
	if err := f.Copy(filepath.Join(root, "apple.txt"), dst); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, []byte("aa")) {
		t.Errorf("copied content mismatch: %q", data)
	}
}

func TestCopyDirRecursive(t *testing.T) {
	root := newTestTree(t)
	f := NewOSFileSystem()

	dst := filepath.Join(t.TempDir(), "copy-alpha")
	if err := f.Copy(filepath.Join(root, "alpha"), dst); err != nil {
		t.Fatal(err)
	}
	if !f.IsDir(filepath.Join(dst, "nested", "deep")) {
		t.Fatal("nested dir was not copied")
	}
}

func TestMoveRenamesFile(t *testing.T) {
	root := newTestTree(t)
	f := NewOSFileSystem()

	src := filepath.Join(root, "apple.txt")
	dst := filepath.Join(root, "moved.txt")
	if err := f.Move(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Error("source must be gone after move")
	}
	if _, err := f.Stat(dst); err != nil {
		t.Errorf("destination must exist: %v", err)
	}
}

func TestMoveDir(t *testing.T) {
	root := newTestTree(t)
	f := NewOSFileSystem()

	dst := filepath.Join(root, "renamed-alpha")
	if err := f.Move(filepath.Join(root, "alpha"), dst); err != nil {
		t.Fatal(err)
	}
	if !f.IsDir(filepath.Join(dst, "nested", "deep")) {
		t.Fatal("dir contents lost after move")
	}
}

func TestDelete(t *testing.T) {
	root := newTestTree(t)
	f := NewOSFileSystem()

	if err := f.Delete(filepath.Join(root, "apple.txt")); err != nil {
		t.Fatal(err)
	}
	if err := f.Delete(filepath.Join(root, "alpha")); err != nil {
		t.Fatal(err)
	}
	entries, err := f.List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Errorf("expected 3 entries left, got %d", len(entries))
	}
}

func TestOpenFile(t *testing.T) {
	root := newTestTree(t)
	f := NewOSFileSystem()

	rc, err := f.Open(filepath.Join(root, "zebra.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()

	var buf bytes.Buffer
	if _, err := buf.ReadFrom(rc); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "z" {
		t.Errorf("unexpected content: %q", buf.String())
	}
}

func TestOSFileSystemReportsMode(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "exec.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plain.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := NewOSFileSystem().List(dir)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]FileEntry{}
	for _, e := range entries {
		byName[e.Name] = e
	}
	if byName["exec.sh"].Mode&0o111 == 0 {
		t.Fatalf("executable must carry execute bits, got %v", byName["exec.sh"].Mode)
	}
	if byName["plain.txt"].Mode.Perm() != 0o644 {
		t.Fatalf("plain file must carry 0644, got %v", byName["plain.txt"].Mode.Perm())
	}
	if byName["d"].Mode&os.ModeDir == 0 {
		t.Fatalf("directory entry must carry ModeDir, got %v", byName["d"].Mode)
	}
}
