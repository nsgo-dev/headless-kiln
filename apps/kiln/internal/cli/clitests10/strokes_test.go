package clitests10

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
)

func TestStrokesPresetFlipbook(t *testing.T) {
	dir := t.TempDir()
	sheet, emit := filepath.Join(dir, "impact.png"), filepath.Join(dir, "impact.strokes.yaml")
	code, stdout, stderr := clitest1.RunApp(t, nil, "strokes", "-preset", "impact", "-seed", "3", "-scale", "0.25", "-cols", "4", "-atlas-format", "kiln",
		"-emit", emit, "-o", sheet, "-frames-dir", filepath.Join(dir, "frames"), "-svg-dir", filepath.Join(dir, "svg"), "-onion", filepath.Join(dir, "onion.png"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr, stdout)
	}
	var doc clitintmask.StrokesResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Frames != 10 || doc.Cols != 4 || doc.Rows != 3 || doc.CellWidth != 64 || doc.CellHeight != 64 || doc.ImportSidecar == "" {
		t.Fatalf("result %+v", doc)
	}
	raw, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	var at spritesheet.Atlas
	if err := json.Unmarshal(raw, &at); err != nil {
		t.Fatal(err)
	}
	if len(at.Frames) != 10 || at.FPS != 24 {
		t.Fatalf("atlas has %d frames at %d fps", len(at.Frames), at.FPS)
	}
	img := clitest1.ReadPNG(t, sheet)
	for i, f := range at.Frames {
		if f.Frame != i+1 || f.X != i%4*64 || f.Y != i/4*64 || !strings.HasPrefix(f.Name, "impact") {
			t.Errorf("atlas frame %d: %+v", i, f)
		}
		// The sheet cell holds the frame written to -frames-dir under the same number.
		cell := img.SubImage(image.Rect(f.X, f.Y, f.X+f.W, f.Y+f.H)).(*image.RGBA)
		fr := clitest1.ReadPNG(t, filepath.Join(dir, "frames", fmt.Sprintf("frame_%04d.png", i+1)))
		for y := range 64 {
			a := cell.Pix[cell.PixOffset(f.X, f.Y+y):][:4*64]
			if !bytes.Equal(a, fr.Pix[fr.PixOffset(0, y):][:4*64]) {
				t.Errorf("sheet cell %d differs from its frame file", i+1)
				break
			}
		}
	}
	svgs, _ := filepath.Glob(filepath.Join(dir, "svg", "*.svg"))
	if len(svgs) != 10 {
		t.Errorf("%d SVG frames", len(svgs))
	}
	if _, err := os.Stat(filepath.Join(dir, "onion.png")); err != nil {
		t.Error(err)
	}
	// The emitted file renders the same sheet.
	code, stdout2, stderr := clitest1.RunApp(t, nil, "strokes", emit, "-scale", "0.25", "-cols", "4", "-o", filepath.Join(dir, "again.png"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var doc2 clitintmask.StrokesResult
	if err := json.Unmarshal([]byte(stdout2), &doc2); err != nil {
		t.Fatal(err)
	}
	if doc2.PixelSHA256 != doc.PixelSHA256 {
		t.Error("the emitted file renders a different sheet from the preset")
	}
}

func TestStrokesErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.strokes.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\nwidth: 8\nheight: 8\nlayers:\n  - frames: [{frame: 1}]\n    blend: glow\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := clitest1.RunApp(t, nil, "strokes", bad, "-o", filepath.Join(dir, "x.png"), "-json")
	if code == clicore.ExitOK || !strings.Contains(stdout, `"field": "layers[0].blend"`) && !strings.Contains(stdout, `"field":"layers[0].blend"`) {
		t.Errorf("exit %d: %s", code, stdout)
	}
	if code, _, _ := clitest1.RunApp(t, nil, "strokes", "-preset", "slash"); code != clicore.ExitUsage {
		t.Errorf("no output exited %d, want usage", code)
	}
	code, stdout, _ = clitest1.RunApp(t, nil, "strokes", "-spec")
	if code != clicore.ExitOK || !strings.Contains(stdout, "kiln strokes: *.strokes.yaml") {
		t.Errorf("-spec exited %d: %s", code, stdout)
	}
}
