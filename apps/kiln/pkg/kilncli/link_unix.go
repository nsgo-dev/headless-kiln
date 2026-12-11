//go:build !windows

package kilncli

import (
	"os"
	"path/filepath"
)

// entryName is the file Link puts in its directory.
const entryName = "kiln"

// linkEntry points the symlink entry at target, leaving it alone when it already points there. A new symlink is made beside it and renamed over it, so a kiln starting at that moment finds either the old executable or the new one.
func linkEntry(entry, target string) error {
	if dest, err := os.Readlink(entry); err == nil && dest == target {
		return nil
	}
	tmp, err := tempEntry(filepath.Dir(entry))
	if err != nil {
		return err
	}
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, entry); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
