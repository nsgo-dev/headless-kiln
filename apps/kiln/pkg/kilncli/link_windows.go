package kilncli

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// entryName is the file Link puts in its directory.
const entryName = "kiln.exe"

// companionExt ends the name of the console companion NSGo builds beside a GUI-subsystem app, and of the kiln entry linked to it.
const companionExt = ".com"

// linkEntry links entry, kiln.exe, to target, and kiln.com beside it to target's console companion when target has one, removing a kiln.com left from an executable that had one.
func linkEntry(entry, target string) error {
	removeStale(entry)
	if err := linkFile(entry, target); err != nil {
		return err
	}
	entryCompanion := strings.TrimSuffix(entry, filepath.Ext(entry)) + companionExt
	companion := strings.TrimSuffix(target, filepath.Ext(target)) + companionExt
	if info, err := os.Stat(companion); err == nil && info.Mode().IsRegular() {
		return linkFile(entryCompanion, companion)
	}
	if err := os.Remove(entryCompanion); err != nil && !errors.Is(err, fs.ErrNotExist) {
		// A kiln.com still running is renamed aside like a running kiln.exe and goes on a later call.
		if aside, err := tempEntry(filepath.Dir(entry)); err == nil {
			os.Rename(entryCompanion, aside+staleSuffix)
		}
	}
	return nil
}

// linkFile makes entry a hard link to target, or a copy of it when the two are on different volumes, leaving it alone when it already is one. The new entry is made beside the old and renamed over it; Windows refuses to replace an executable that is running, so a running old entry is first renamed aside, which Windows allows, and removed on a later call once it has exited.
func linkFile(entry, target string) error {
	if current(entry, target) {
		return nil
	}
	dir := filepath.Dir(entry)
	tmp, err := tempEntry(dir)
	if err != nil {
		return err
	}
	if err := os.Link(target, tmp); err != nil {
		if err := copyExecutable(target, tmp); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, entry); err == nil {
		return nil
	}
	aside, err := tempEntry(dir)
	if err == nil {
		aside += staleSuffix
		err = os.Rename(entry, aside)
	}
	if err == nil {
		err = os.Rename(tmp, entry)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// staleSuffix ends the name an old entry is renamed to while it is still running.
const staleSuffix = ".old"

// removeStale removes old entries renamed aside by earlier calls; one still running stays until a later call.
func removeStale(entry string) {
	stale, _ := filepath.Glob(filepath.Join(filepath.Dir(entry), ".kiln-*"+staleSuffix))
	for _, p := range stale {
		os.Remove(p)
	}
}

// current reports whether entry already runs target: it is a hard link to it, or a copy of the same size and modification time, which copyExecutable gives every copy.
func current(entry, target string) bool {
	e, err := os.Lstat(entry)
	if err != nil {
		return false
	}
	t, err := os.Stat(target)
	if err != nil {
		return false
	}
	return os.SameFile(e, t) || e.Mode().IsRegular() && e.Size() == t.Size() && e.ModTime().Equal(t.ModTime())
}

// copyExecutable copies target to path and gives it target's modification time, by which current recognises it on later calls.
func copyExecutable(target, path string) error {
	src, err := os.Open(target)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	if err := errors.Join(err, dst.Close()); err != nil {
		return err
	}
	return os.Chtimes(path, info.ModTime(), info.ModTime())
}
