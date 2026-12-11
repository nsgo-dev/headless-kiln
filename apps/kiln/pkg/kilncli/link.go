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
// It checks the entry on every call and replaces it when it no longer runs this executable, so call it each time the program starts: an app that was updated or moved repairs its entry then. A replacement is atomic, and a kiln still running from the old entry finishes undisturbed. That makes dir the executable's own: two executables sharing one dir, such as an installed app and a development build of it running side by side, take the entry from each other, so give each executable a dir of its own, such as one named after its path.
//
// The entry is a symlink named kiln on macOS and Linux. On Windows it is kiln.exe, a hard link to the executable, or a copy when dir is on another volume, as Windows symlinks need a privilege or developer mode; a hard link runs with dir as its own directory, so it suits only an executable that loads no DLLs from beside itself, as Go programs do not. An executable built for the GUI subsystem, as NSGo apps are, is attached to no console, so cmd and PowerShell neither wait for it nor show its output, and only callers that pipe its output, as agents do, can use it. When such an executable has a console companion beside it, a <name>.com as NSGo's windows.command_line builds, Link also puts kiln.com in dir, linked to the companion: console command lookup takes .com before .exe, and the companion runs the kiln.exe beside it with the console's input, output, Ctrl+C and exit code.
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
	if isExecutable(entry, target) {
		return "", fmt.Errorf("kilncli: %s is the executable itself, not a place to link it", entry)
	}
	if err := linkEntry(entry, target); err != nil {
		return "", fmt.Errorf("kilncli: link %s to %s: %w", entry, target, err)
	}
	return dir, nil
}

// isExecutable reports whether entry names target: the same name in the same directory, which link must never replace with a link to itself. The directories are compared as files, so a dir reached through a symlink, such as /tmp for /private/tmp on macOS, still counts, and the names ignore case on Windows and macOS, whose file systems do by default.
func isExecutable(entry, target string) bool {
	a, b := filepath.Base(entry), filepath.Base(target)
	foldsCase := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	if a != b && !(foldsCase && strings.EqualFold(a, b)) {
		return false
	}
	d, err := os.Stat(filepath.Dir(entry))
	if err != nil {
		return false
	}
	t, err := os.Stat(filepath.Dir(target))
	return err == nil && os.SameFile(d, t)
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
