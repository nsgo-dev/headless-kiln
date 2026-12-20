package lfsguard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

const oid = "4d7a214614ab2935c943f9e0ff69d22eadbb8f32b1258daaa5e2ca24d17e2393"

const pointer = "version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize 12345\n"

func write(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckPointer(t *testing.T) {
	dir := t.TempDir()
	p := write(t, filepath.Join(dir, "hero.glb"), pointer)
	err := Check(p)
	e, ok := err.(*Error)
	if !ok {
		t.Fatalf("Check(pointer) = %v, want *Error", err)
	}
	if e.Pointer.OID != oid || e.Pointer.Size != 12345 || e.Path != p {
		t.Errorf("Error = %+v", e)
	}
	msg := err.Error()
	for _, want := range []string{p, "Git LFS pointer", "sha256:4d7a214614ab,", "12345 bytes", "git lfs pull --include "} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
}

func TestCheckOrdinaryFiles(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{
		"model.glb":  "glTF\x02\x00\x00\x00",
		"empty.png":  "",
		"big.wav":    pointer + strings.Repeat("x", 2000),
		"broken.png": "version https://git-lfs.github.com/spec/v1\noid sha256:abc\nsize 3\n",
	} {
		if err := Check(write(t, filepath.Join(dir, name), data)); err != nil {
			t.Errorf("Check(%s) = %v, want nil", name, err)
		}
	}
	if err := Check(filepath.Join(dir, "missing.png")); err != nil {
		t.Errorf("Check(missing) = %v, want nil", err)
	}
	if err := Check(dir); err != nil {
		t.Errorf("Check(dir) = %v, want nil", err)
	}
}

func TestExplain(t *testing.T) {
	dir := t.TempDir()
	p := write(t, filepath.Join(dir, "t.png"), pointer)
	real := write(t, filepath.Join(dir, "r.png"), "\x89PNG garbage")
	decodeErr := errors.New("png: invalid format: not a PNG file")
	if _, ok := Explain(p, decodeErr).(*Error); !ok {
		t.Errorf("Explain(pointer) is not an *Error")
	}
	if got := Explain(real, decodeErr); got != decodeErr {
		t.Errorf("Explain(real) = %v, want the decode error", got)
	}
	if Explain(p, nil) != nil {
		t.Error("Explain(nil error) != nil")
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	p := write(t, filepath.Join(dir, "a.wav"), pointer)
	other := write(t, filepath.Join(dir, "b.txt"), "hello")
	if e := Find(errors.New("x"), []string{other, p}); e == nil || e.Path != p {
		t.Errorf("Find(candidates) = %+v, want %s", e, p)
	}
	if e := Find(errors.New("x"), []string{other, "-", ""}); e != nil {
		t.Errorf("Find(no pointer) = %+v", e)
	}
	le := loaderr.WithFile(loaderr.Errorf("", "fix", "bad"), p)
	if e := Find(fmt.Errorf("load: %w", le), nil); e == nil || e.Path != p {
		t.Errorf("Find(loaderr) = %+v, want %s", e, p)
	}
	wrapped := fmt.Errorf("load: %w", &Error{Path: "x.glb"})
	if e := Find(wrapped, []string{p}); e == nil || e.Path != "x.glb" {
		t.Errorf("Find(wrapped *Error) = %+v", e)
	}
}

func TestFetchCommand(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := write(t, filepath.Join(root, "assets", "my hero.glb"), pointer)
	if got, want := FetchCommand(p), "git lfs pull --include 'assets/my hero.glb'"; got != want {
		t.Errorf("FetchCommand = %q, want %q", got, want)
	}
	q := write(t, filepath.Join(root, "art", "t.png"), pointer)
	if got, want := FetchCommand(q), "git lfs pull --include art/t.png"; got != want {
		t.Errorf("FetchCommand = %q, want %q", got, want)
	}
}
