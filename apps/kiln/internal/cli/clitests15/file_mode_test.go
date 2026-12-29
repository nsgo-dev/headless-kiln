package clitests15

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// TestOutputsAreReadable runs commands that write by a temporary file and a rename, a generator, an animation tool, a texture tool and one that writes a folder: every file they leave has the permissions os.WriteFile gives a new file, so a build server or another user can read it, and no temporary file is left.
func TestOutputsAreReadable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission bits for other users")
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile("plain", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	plain, err := os.Stat("plain")
	if err != nil {
		t.Fatal(err)
	}
	clitest4.WritePlantedWalkGLB(t, "walk.glb")
	for _, args := range []string{
		"gen mesh crate -o out/crate.glb",
		"gen tex marble -size 32 -o out/marble.png",
		"animtrim walk.glb -start 0.1 -o out/trim.glb",
		"animspeed walk.glb -speed 2 -o out/speed.glb",
		"uikit -o out/ui",
	} {
		if code, stdout, stderr := clitest1.RunCapture(t, strings.Fields(args)...); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", args, code, stdout, stderr)
		}
	}
	files := 0
	err = filepath.WalkDir("out", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files++
		if info.Mode() != plain.Mode() {
			t.Errorf("%s has mode %v, want %v", path, info.Mode(), plain.Mode())
		}
		if strings.HasSuffix(path, ".tmp") || strings.HasPrefix(d.Name(), ".") {
			t.Errorf("%s is left behind", path)
		}
		return nil
	})
	if err != nil || files < 6 {
		t.Fatalf("%d files, %v", files, err)
	}
}
