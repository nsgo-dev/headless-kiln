package clitest4

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// bakeAtlas runs kiln sprite with args, writing to name.png in dir, and returns its result with the sheet and atlas bytes.
func BakeAtlas(t *testing.T, dir, name string, args ...string) (clidraw.SpriteResult, []byte, []byte) {
	t.Helper()
	out := filepath.Join(dir, name+".png")
	code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{"sprite"}, args...), "-device", "cpu", "-o", out, "-json")...)
	var doc clidraw.SpriteResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK {
		t.Fatalf("%s: exit %d, doc %+v, stderr %s", name, code, doc, stderr)
	}
	png, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	return doc, png, data
}

func NewCharacter(t *testing.T) (dir, scenePath, charDir string) {
	t.Helper()
	dir = t.TempDir()
	charDir = filepath.Join(dir, "char")
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "character", charDir); code != clicore.ExitOK {
		t.Fatalf("init: exit %d, stderr %s", code, stderr)
	}
	return dir, filepath.Join(charDir, "character.scene.yaml"), charDir
}
