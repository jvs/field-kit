package junk

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUniquePath(t *testing.T) {
	dir := t.TempDir()

	path := filepath.Join(dir, "notes.md")
	if got := uniquePath(path); got != path {
		t.Errorf("expected %q, got %q", path, got)
	}

	// Create the file, expect -2 suffix
	os.WriteFile(path, []byte{}, 0644)
	want2 := filepath.Join(dir, "notes-2.md")
	if got := uniquePath(path); got != want2 {
		t.Errorf("expected %q, got %q", want2, got)
	}

	// Create -2, expect -3
	os.WriteFile(want2, []byte{}, 0644)
	want3 := filepath.Join(dir, "notes-3.md")
	if got := uniquePath(path); got != want3 {
		t.Errorf("expected %q, got %q", want3, got)
	}
}

func TestUniquePathNoExtension(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "readme")
	os.WriteFile(path, []byte{}, 0644)

	want := filepath.Join(dir, "readme-2")
	if got := uniquePath(path); got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestUniquePathNotADirectory(t *testing.T) {
	dir := t.TempDir()
	// Create a file where a directory would be expected
	parent := filepath.Join(dir, "tests")
	os.WriteFile(parent, []byte{}, 0644)

	// Should not hang — stat returns "not a directory", not IsNotExist
	path := filepath.Join(parent, "item.md")
	result := uniquePath(path)
	if result != path {
		t.Errorf("expected original path %q, got %q", path, result)
	}
}
