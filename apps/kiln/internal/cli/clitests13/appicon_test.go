package clitests13

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo/project"
)

// TestAppiconEndToEnd renders a cube's icon set through kiln itself: every file the report lists has its size, the -yaml section loads in NSGo next to an nsgo.yaml, a second run writes the same bytes, and without -json or -yaml the section goes to stdout.
func TestAppiconEndToEnd(t *testing.T) {
	root := t.TempDir()
	cube := filepath.Join(root, "cube.glb")
	clitest3.WriteTestGLB(t, cube, "block", clitest1.MakeCLISharpCube(1), nil)
	icons := filepath.Join(root, "assets", "icons")
	section := filepath.Join(root, "icon.yaml")
	sheet := filepath.Join(root, "sheet.png")
	args := []string{"appicon", cube, "-o", icons, "-yaml", section, "-preview", sheet, "-render-size", "256", "-bg", "#203040,#406080", "-outline", "8", "-shadow", "-json"}
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc clidraw.AppiconResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("kiln %s: exit %d %+v\n%s", strings.Join(args, " "), code, doc, stderr)
	}
	if doc.Device != "cpu" || doc.Background != "gradient" || doc.Preview != sheet || doc.Yaml != section || len(doc.Files) != 21 {
		t.Fatalf("report: %+v", doc)
	}
	for _, f := range doc.Files {
		if f.Key == "apple" || f.Key == "tvos" {
			if _, err := os.Stat(filepath.Join(icons, f.Path)); err != nil {
				t.Error(err)
			}
			continue
		}
		w, h := pngSize(t, filepath.Join(icons, f.Path))
		if w != f.Width || h != f.Height {
			t.Errorf("%s is %dx%d, reported %dx%d", f.Path, w, h, f.Width, f.Height)
		}
	}
	if w, h := pngSize(t, sheet); w != 1030 || h != 1030 {
		t.Errorf("sheet is %dx%d", w, h)
	}

	snippet, err := os.ReadFile(section)
	if err != nil {
		t.Fatal(err)
	}
	if string(snippet) != doc.Snippet || !strings.Contains(doc.Snippet, "  png: assets/icons/icon.png\n") {
		t.Fatalf("section:\n%s", snippet)
	}
	if err := os.WriteFile(filepath.Join(root, "nsgo.yaml"), append([]byte("name: Cube\n"), snippet...), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := project.Load(root)
	if err != nil {
		t.Fatalf("nsgo rejects the section: %v", err)
	}
	if cfg.Icon.Android == nil || cfg.Icon.Android.Monochrome != filepath.Join(root, "assets", "icons", "android", "monochrome.png") || filepath.Base(cfg.Icon.Apple) != "AppIcon.icns" || filepath.Base(cfg.Icon.TVOS) != "AppIconTV.brandassets" {
		t.Errorf("nsgo read %+v %+v", cfg.Icon, cfg.Icon.Android)
	}

	first, err := os.ReadFile(filepath.Join(icons, "icon.png"))
	if err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(root, "again")
	code, stdout, stderr = clitest1.RunCapture(t, "appicon", cube, "-o", again, "-render-size", "256", "-bg", "#203040,#406080", "-outline", "8", "-shadow")
	if code != clicore.ExitOK {
		t.Fatalf("second run: exit %d\n%s", code, stderr)
	}
	second, err := os.ReadFile(filepath.Join(again, "icon.png"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Error("the same flags wrote a different icon.png")
	}
	if !strings.HasPrefix(stdout, "icon:\n  apple: ") || !strings.Contains(stdout, filepath.ToSlash(again)+"/android/foreground.png") {
		t.Errorf("stdout:\n%s", stdout)
	}
}

// TestAppiconUsage refuses a bad background and a bad pad.
func TestAppiconUsage(t *testing.T) {
	for _, extra := range [][]string{{"-bg", "#12"}, {"-pad", "0.5"}, {"-render-size", "64"}} {
		args := append([]string{"appicon", "missing.glb", "-json"}, extra...)
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", extra, code)
		}
	}
}

func pngSize(t *testing.T, path string) (int, int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return cfg.Width, cfg.Height
}
