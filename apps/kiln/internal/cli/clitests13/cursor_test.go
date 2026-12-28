package clitests13

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/cursorset"
)

func runCursor(t *testing.T, args ...string) clidraw.CursorResult {
	t.Helper()
	args = append([]string{"cursor"}, args...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc clidraw.CursorResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("kiln %s: exit %d %+v\n%s", strings.Join(args, " "), code, doc, stderr)
	}
	return doc
}

// checkCursorFiles holds every file the report lists to its size and hotspot: each PNG's pixels, each .cur entry's directory hotspot, and the .ani's frames.
func checkCursorFiles(t *testing.T, doc clidraw.CursorResult) {
	t.Helper()
	for _, c := range doc.Cursors {
		for _, img := range c.Images {
			if img.Hotspot.X != c.Hotspot.X*img.Scale || img.Hotspot.Y != c.Hotspot.Y*img.Scale || img.Hotspot.X >= img.Width || img.Hotspot.Y >= img.Height {
				t.Errorf("%s @%dx: hotspot %+v for %+v at 1x in %dx%d", c.Name, img.Scale, img.Hotspot, c.Hotspot, img.Width, img.Height)
			}
			names := append([]string{img.PNG}, img.Frames...)
			for _, n := range names {
				if w, h := pngSize(t, filepath.Join(doc.OutDir, n)); w != img.Width || h != img.Height {
					t.Errorf("%s is %dx%d, reported %dx%d", n, w, h, img.Width, img.Height)
				}
			}
		}
		data, err := os.ReadFile(filepath.Join(doc.OutDir, c.Cur))
		if err != nil {
			t.Fatal(err)
		}
		entries, err := cursorset.ParseCUR(data)
		if err != nil || len(entries) != len(c.Images) {
			t.Fatalf("%s: %d entries, %v", c.Cur, len(entries), err)
		}
		for j, e := range entries {
			want := c.Images[j]
			if e.Width != want.Width || e.Hotspot != image.Pt(want.Hotspot.X, want.Hotspot.Y) {
				t.Errorf("%s entry %d: %dx%d at %v, want %+v", c.Cur, j, e.Width, e.Height, e.Hotspot, want)
			}
		}
		if c.Ani != "" {
			data, err := os.ReadFile(filepath.Join(doc.OutDir, c.Ani))
			if err != nil {
				t.Fatal(err)
			}
			a, err := cursorset.ParseANI(data)
			if err != nil || a.Frames != c.Frames || len(a.Icons) != c.Frames || a.Rate != c.Rate {
				t.Errorf("%s: %+v %v, want %d frames at %d", c.Ani, a, err, c.Frames, c.Rate)
			}
		}
	}
}

// TestCursorEndToEnd makes built-in cursors through kiln itself: the report lists each cursor's files, which hold their sizes and hotspots, a second run writes the same bytes, and the preview sheet is a row per scale.
func TestCursorEndToEnd(t *testing.T) {
	root := t.TempDir()
	var docs [2]clidraw.CursorResult
	for i := range docs {
		out := filepath.Join(root, "run"+string(rune('a'+i)), "ui-cursors")
		docs[i] = runCursor(t, "-o", out, "-shapes", "arrow,crosshair,busy", "-style", "3d", "-scales", "1,2", "-size", "24", "-frames", "4", "-rate", "9", "-preview", filepath.Join(root, "sheet.png"), "-json")
	}
	doc := docs[0]
	if doc.Source != "builtin" || len(doc.Cursors) != 3 || doc.Cursors[2].Ani != "busy.ani" || doc.Cursors[2].Frames != 4 || doc.Cursors[2].Rate != 9 || doc.PixelHash == "" || doc.PixelHash != docs[1].PixelHash {
		t.Fatalf("report %+v", doc)
	}
	if doc.Cursors[1].Hotspot != (cursorset.Point{X: 12, Y: 10}) {
		t.Errorf("crosshair hotspot %+v", doc.Cursors[1].Hotspot)
	}
	checkCursorFiles(t, doc)
	files, _ := os.ReadDir(doc.OutDir)
	for _, f := range files {
		a, _ := os.ReadFile(filepath.Join(doc.OutDir, f.Name()))
		b, err := os.ReadFile(filepath.Join(docs[1].OutDir, f.Name()))
		if err != nil || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", f.Name())
		}
	}
	src, err := os.ReadFile(doc.Go)
	if err != nil || !bytes.Contains(src, []byte("package uicursors\n")) || !bytes.Contains(src, []byte("var BusyFrames = []*core.CustomCursor{")) {
		t.Errorf("Go file (%v):\n%s", err, src)
	}
	if w, h := pngSize(t, filepath.Join(root, "sheet.png")); w != 8+3*(48+8) || h != 8+2*(48+8) {
		t.Errorf("sheet is %dx%d", w, h)
	}
}

// TestCursorFromImageAndModel makes a cursor from a PNG with a hotspot and one from a rendered cube on the cpu device.
func TestCursorFromImageAndModel(t *testing.T) {
	root := t.TempDir()
	gem := filepath.Join(root, "Gem.png")
	img := image.NewNRGBA(image.Rect(0, 0, 20, 30))
	for y := 5; y < 25; y++ {
		for x := 2; x < 18; x++ {
			img.SetNRGBA(x, y, color.NRGBA{40, 180, 90, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gem, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runCursor(t, gem, "-o", filepath.Join(root, "gem"), "-hotspot", "3,4", "-scales", "1,2,4", "-json")
	if doc.Source != "image" || len(doc.Cursors) != 1 || doc.Cursors[0].Name != "gem" || len(doc.Cursors[0].Images) != 3 || doc.Cursors[0].Images[2].Hotspot != (cursorset.Point{X: 12, Y: 16}) {
		t.Fatalf("report %+v", doc)
	}
	checkCursorFiles(t, doc)

	cube := filepath.Join(root, "cube.glb")
	clitest3.WriteTestGLB(t, cube, "block", clitest1.MakeCLISharpCube(1), nil)
	doc = runCursor(t, cube, "-o", filepath.Join(root, "cube"), "-render-size", "128", "-scales", "1,2", "-style", "3d", "-json")
	if doc.Source != "model" || doc.Device != "cpu" || doc.Cursors[0].Name != "cube" || doc.Cursors[0].Hotspot != (cursorset.Point{}) {
		t.Fatalf("report %+v", doc)
	}
	checkCursorFiles(t, doc)
}

func TestCursorUsage(t *testing.T) {
	for _, args := range [][]string{
		{"-hotspot", "1,1"},
		{"-shapes", "arrow", "-hotspot", "40,1"},
		{"-scales", "2,3"},
		{"-size", "128", "-scales", "1,3"},
		{"-style", "neon"},
		{"-name", "x"},
		{"a.png", "b.png"},
		{"-go-package", "not-a-name"},
	} {
		dir := t.TempDir()
		code, _, stderr := clitest1.RunCapture(t, append([]string{"cursor", "-o", dir}, args...)...)
		if code != clicore.ExitUsage {
			t.Errorf("kiln cursor %s: exit %d, want usage\n%s", strings.Join(args, " "), code, stderr)
		}
		if left, err := os.ReadDir(dir); err != nil || len(left) > 0 {
			t.Errorf("kiln cursor %s: wrote %d files, %v", strings.Join(args, " "), len(left), err)
		}
	}
}
