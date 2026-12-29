package atomicfile

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCreateTempMode holds the temporary file, and so the output it is renamed to, to the mode os.WriteFile gives an output on the same machine.
func TestCreateTempMode(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain")
	if err := os.WriteFile(plain, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(plain)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for range 3 {
		f, err := CreateTemp(dir, ".x-*.tmp")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString("data"); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		b := filepath.Base(f.Name())
		if filepath.Dir(f.Name()) != dir || !strings.HasPrefix(b, ".x-") || !strings.HasSuffix(b, ".tmp") || names[b] {
			t.Errorf("temporary file %s, want a new .x-*.tmp in %s", f.Name(), dir)
		}
		names[b] = true
		st, err := os.Stat(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode() != want.Mode() {
			t.Errorf("mode %v, os.WriteFile gives %v", st.Mode(), want.Mode())
		}
	}
	if _, err := CreateTemp(filepath.Join(dir, "missing"), "x"); err == nil {
		t.Error("a missing directory is no error")
	}
}

// TestWritersKeepOutputsReadable finds the writers that rename an os.CreateTemp file into place with its mode of 0600.
func TestWritersKeepOutputsReadable(t *testing.T) {
	private := map[string]bool{"pkg/previewipc/endpoint_windows.go": true}
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		s := string(data)
		if strings.Contains(s, "os.CreateTemp(") && strings.Contains(s, "os.Rename(") && !strings.Contains(s, "Chmod(") && !private[filepath.ToSlash(rel)] {
			t.Errorf("%s renames an os.CreateTemp file, which only its owner can read, into place: make it with atomicfile.CreateTemp", filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
