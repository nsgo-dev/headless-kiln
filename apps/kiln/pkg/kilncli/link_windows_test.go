package kilncli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestLinkCompanion links an executable with a console companion beside it, as NSGo builds a GUI-subsystem app, then one without, and checks kiln.com follows the companion and goes with it.
func TestLinkCompanion(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "bin")
	app := fakeExecutable(t, root, "app")
	companion := filepath.Join(root, "app"+companionExt)
	if err := os.WriteFile(companion, []byte("companion"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := link(dir, app); err != nil {
		t.Fatal(err)
	}
	requireEntry(t, filepath.Join(dir, entryName), app)
	requireEntry(t, filepath.Join(dir, "kiln"+companionExt), companion)

	other := fakeExecutable(t, root, "other")
	if _, err := link(dir, other); err != nil {
		t.Fatal(err)
	}
	requireEntry(t, filepath.Join(dir, entryName), other)
	if _, err := os.Lstat(filepath.Join(dir, "kiln"+companionExt)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("kiln%s outlived the companion it ran: %v", companionExt, err)
	}
	requireOnlyEntry(t, dir)
}
