package kilncli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Link makes dir hold a kiln command that runs the current executable, which must call Dispatch, and returns dir as an absolute path to put at the front of PATH for the processes the program starts, such as its agents. It creates dir when it is missing.
//
// It checks the entry on every call and replaces it when it no longer runs this executable, so call it each time the program starts: an app that was updated or moved repairs its entry then. A replacement is atomic, and a kiln still running from the old entry finishes undisturbed.
//
// The entry is a symlink named kiln on macOS and Linux. On Windows it is kiln.exe, a hard link to the executable, or a copy when dir is on another volume: unlike a kiln.cmd wrapper, an .exe runs from Git Bash, from programs that start it without a shell, such as Node's spawn, and under Ctrl-C without a "Terminate batch job" prompt, and it needs neither the privilege nor the developer mode that Windows symlinks need. A hard link runs with dir as its own directory, so it suits only an executable that loads no DLLs from beside itself, as Go programs do not.
func Link(dir string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("kilncli: find the executable to link: %w", err)
	}
	// A program started through a symlink of its own links the file the symlink names, so the entry does not break when that symlink goes.
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	return link(dir, self)
}

// link makes dir hold a kiln entry that runs target, the executable's absolute path.
func link(dir, target string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("kilncli: %w", err)
	}
	entry := filepath.Join(dir, entryName)
	if same, err := samePath(entry, target); err == nil && same {
		return "", fmt.Errorf("kilncli: %s is the executable itself, not a place to link it", entry)
	}
	if err := linkEntry(entry, target); err != nil {
		return "", fmt.Errorf("kilncli: link %s to %s: %w", entry, target, err)
	}
	return dir, nil
}

// samePath reports whether a and b name the same path once both are made absolute, ignoring case on Windows, so link never replaces the executable with a link to itself.
func samePath(a, b string) (bool, error) {
	a, err := filepath.Abs(a)
	if err != nil {
		return false, err
	}
	b, err = filepath.Abs(b)
	if err != nil {
		return false, err
	}
	return a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b), nil
}

// tempEntry returns an unused path in dir to build a new entry at before renaming it over the old one; the caller creates it.
func tempEntry(dir string) (string, error) {
	f, err := os.CreateTemp(dir, ".kiln-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := errors.Join(f.Close(), os.Remove(name)); err != nil {
		return "", err
	}
	return name, nil
}
