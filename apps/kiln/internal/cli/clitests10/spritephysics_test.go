package clitests10

import (
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// TestSpritephysicsAtlas traces the frames of a kiln spriteslice atlas and writes every engine's file and the overlay.
func TestSpritephysicsAtlas(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "gen.png")
	clitest4.SpritesliceSheet(t, in)
	atlas := filepath.Join(dir, "out", "hero.json")
	if code, stdout, stderr := clitest1.RunCapture(t, "spriteslice", "-in", in, "-o", atlas); code != clicore.ExitOK {
		t.Fatalf("spriteslice exit %d: %s %s", code, stdout, stderr)
	}
	sheet := filepath.Join(dir, "out", "hero.png")
	out := filepath.Join(dir, "phys", "hero.json")
	overlay := filepath.Join(dir, "phys", "check.png")
	code, stdout, stderr := clitest1.RunCapture(t, "spritephysics", "-in", sheet, "-atlas", atlas, "-o", out, "-engine", "godot,unity,phaser,box2d", "-overlay", overlay, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.SpritephysicsResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Frames) != 5 || len(doc.Engine) != 5 || doc.Overlay != overlay {
		t.Fatalf("result %+v", doc)
	}
	for _, f := range doc.Frames {
		// Every frame is one opaque rectangle.
		if f.Islands != 1 || f.Holes != 0 || f.Pieces != 1 {
			t.Fatalf("frame %+v", f)
		}
	}
	for _, p := range append(doc.Engine, out, overlay) {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "phys", "KilnSpritePhysics.cs")); err != nil {
		t.Fatal(err)
	}
}

func TestSpritephysicsUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "s.png")
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	img.SetNRGBA(3, 3, color.NRGBA{0, 0, 0, 255})
	clitest3.WriteTestNRGBA(t, in, img)
	for _, args := range [][]string{
		{},
		{"-in", in, "-engine", "unreal"},
		{"-in", in, "-piece-verts", "9"},
		{"-in", in, "-pivot", "1.5,0"},
		{"-in", in, "-body", "ghost"},
		{"-in", in, "-ppu", "0"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"spritephysics"}, args...)...); code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want usage", args, code)
		}
	}
}
