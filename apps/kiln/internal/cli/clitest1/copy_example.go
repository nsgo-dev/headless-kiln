package clitest1

import (
	"os"
	"path"
	"path/filepath"
	"testing"
)

// CopyExample copies the directory name of examples/ into a temporary one of the same name and returns it, for a test that writes a scene beside the files it names.
func CopyExample(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), path.Base(name))
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "examples", filepath.FromSlash(name)))); err != nil {
		t.Fatalf("copy the example %s: %v", name, err)
	}
	return dir
}
