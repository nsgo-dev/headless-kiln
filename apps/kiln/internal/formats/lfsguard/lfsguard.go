// Package lfsguard recognizes an input file that is a Git LFS pointer whose content was not fetched, the small text file a checkout without "git lfs pull" holds in place of a model, image or sound, and reports it as such instead of as a decode error. NSGo Game's pkg/lfs parses the pointer; this package adds the file's name and the fetch command for it, since NSGo Game's lfs.ContentError leaves the file empty and its audio and image decoders do not check for pointers: https://github.com/nsgo-dev/nsgo-game/issues/4157. Only files of at most lfs.PointerPrefixSize bytes are read, so checking a real asset costs one stat.
package lfsguard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/lfs"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// Error is a file that is an unfetched Git LFS pointer.
type Error struct {
	// Path is the file as the caller named it.
	Path string
	// Pointer is the object ID and size the pointer records.
	Pointer lfs.Pointer
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s is a Git LFS pointer, content not fetched (oid sha256:%s, %d bytes); fix: %s", e.Path, ShortOID(e.Pointer.OID), e.Pointer.Size, FetchCommand(e.Path))
}

// ShortOID is the first 12 hex digits of an oid, as git abbreviates object names.
func ShortOID(oid string) string {
	if len(oid) > 12 {
		return oid[:12]
	}
	return oid
}

// Sniff reports whether the file at path is a Git LFS pointer, and its pointer. A file larger than lfs.PointerPrefixSize is never read; a file that cannot be read is not a pointer, so the caller's own read reports it.
func Sniff(path string) (lfs.Pointer, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > lfs.PointerPrefixSize {
		return lfs.Pointer{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return lfs.Pointer{}, false
	}
	return lfs.ParsePointer(data)
}

// Check returns an *Error when the file at path is a Git LFS pointer, and nil otherwise.
func Check(path string) error {
	if p, ok := Sniff(path); ok {
		return &Error{Path: path, Pointer: p}
	}
	return nil
}

// Explain returns err, from reading or decoding the file at path, as an *Error when that file is a Git LFS pointer, and err unchanged otherwise. Loaders call it on their failure path only, so a file that decodes costs nothing.
func Explain(path string, err error) error {
	if err == nil {
		return nil
	}
	if lerr := Check(path); lerr != nil {
		return lerr
	}
	return err
}

// Find returns the *Error for the first of candidates that is a Git LFS pointer, or for the file a *loaderr.Error in err's chain names when that file is one, and nil when none is. A command's runner calls it when the command fails, with the files its arguments name, so every command reports an unfetched input in these terms whatever loader read it.
func Find(err error, candidates []string) *Error {
	if e, ok := errors.AsType[*Error](err); ok {
		return e
	}
	if le, ok := loaderr.As(err); ok && le.File != "" {
		if e, ok := Check(le.File).(*Error); ok {
			return e
		}
	}
	for _, c := range candidates {
		if e, ok := Check(c).(*Error); ok {
			return e
		}
	}
	return nil
}

// FetchCommand is the command that fetches the content of the file at path: git lfs pull --include with its path from the root of the Git work tree that holds it, which is what --include matches, or with path itself outside a work tree.
func FetchCommand(path string) string {
	return "git lfs pull --include " + shellQuote(includePath(path))
}

// includePath is path relative to the root of the Git work tree that holds it, slash-separated; path itself when no work tree holds it.
func includePath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	for dir := filepath.Dir(abs); ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			if rel, err := filepath.Rel(dir, abs); err == nil {
				return filepath.ToSlash(rel)
			}
			break
		}
		if parent := filepath.Dir(dir); parent == dir {
			break
		}
	}
	return filepath.ToSlash(path)
}

// shellQuote quotes s for a POSIX shell when it holds anything but letters, digits and ._/-.
func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._/-+@", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
