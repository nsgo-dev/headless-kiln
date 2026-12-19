package clitests10

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
)

// TestSpriteFit bakes the walking character with the default -fit: every cell keeps the margin clear, the subject reaches the margin on at least one side of some cell (the scale is the largest that fits), every frame has the same pivot, and the subject is larger than with -fit=false.
func TestSpriteFit(t *testing.T) {
	dir := t.TempDir()
	charDir := filepath.Join(dir, "char")
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "character", charDir); code != clicore.ExitOK {
		t.Fatalf("init: exit %d, stderr %s", code, stderr)
	}
	const cell, margin = 32, 2
	bake := func(name string, args ...string) (clidraw.SpriteAtlas, *image.RGBA) {
		out := filepath.Join(dir, name+".png")
		args = append([]string{"sprite", filepath.Join(charDir, "character.scene.yaml"), "-anim", filepath.Join(charDir, "walk.cutscene.yaml"), "-fps", "2", "-dirs", "4", "-size", "32x32", "-atlas-format", "kiln", "-o", out}, args...)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%s: exit %d, stderr %s", name, code, stderr)
		}
		data, err := os.ReadFile(filepath.Join(dir, name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var a clidraw.SpriteAtlas
		if err := json.Unmarshal(data, &a); err != nil {
			t.Fatal(err)
		}
		return a, clitest1.ReadPNG(t, out)
	}
	opaqueArea := func(a clidraw.SpriteAtlas, img *image.RGBA) (area int, boxes []image.Rectangle) {
		for _, f := range a.Frames {
			r := spritesheet.AlphaTrimRect(img.SubImage(image.Rect(f.X, f.Y, f.X+f.W, f.Y+f.H)).(*image.RGBA))
			if r == nil {
				t.Fatalf("frame %s is empty", f.Name)
			}
			b := image.Rect(r[0], r[1], r[0]+r[2], r[1]+r[3])
			boxes = append(boxes, b)
			area += b.Dx() * b.Dy()
		}
		return area, boxes
	}

	fit, fitImg := bake("fit", "-margin", "2")
	if fit.Fit == nil || fit.Fit.Margin != margin || fit.Fit.PixelsPerMetre <= 0 {
		t.Fatalf("atlas fit = %+v, want margin %d and a positive scale", fit.Fit, margin)
	}
	fitArea, boxes := opaqueArea(fit, fitImg)
	inner := image.Rect(margin, margin, cell-margin, cell-margin)
	touches := false
	for i, b := range boxes {
		if !b.In(inner) {
			t.Errorf("frame %s: opaque box %v crosses the margin %v", fit.Frames[i].Name, b, inner)
		}
		touches = touches || b.Min.X == inner.Min.X || b.Min.Y == inner.Min.Y || b.Max.X == inner.Max.X || b.Max.Y == inner.Max.Y
		if f := fit.Frames[i]; f.PivotX != fit.Frames[0].PivotX || f.PivotY != fit.Frames[0].PivotY {
			t.Errorf("frame %s pivot (%v, %v), frame %s (%v, %v): -fit keeps the anchor at one pixel", f.Name, f.PivotX, f.PivotY, fit.Frames[0].Name, fit.Frames[0].PivotX, fit.Frames[0].PivotY)
		}
	}
	if !touches {
		t.Errorf("no frame reaches the margin %v: the scale is not the largest that fits (%v)", inner, boxes)
	}

	loose, looseImg := bake("loose", "-fit=false")
	if loose.Fit != nil {
		t.Errorf("-fit=false recorded fit %+v", loose.Fit)
	}
	if looseArea, _ := opaqueArea(loose, looseImg); fitArea <= looseArea {
		t.Errorf("fitted frames cover %d pixels of opaque boxes, the bounding-sphere framing %d", fitArea, looseArea)
	}

	if code, _, stderr := clitest1.RunCapture(t, "sprite", filepath.Join(charDir, "character.scene.yaml"), "-ortho=false", "-fit", "-o", filepath.Join(dir, "p.png")); code != clicore.ExitUsage || !strings.Contains(stderr, "orthographic") {
		t.Errorf("-ortho=false -fit: exit %d, stderr %s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "sprite", filepath.Join(charDir, "character.scene.yaml"), "-size", "8x8", "-margin", "4", "-o", filepath.Join(dir, "m.png")); code != clicore.ExitUsage || !strings.Contains(stderr, "-margin") {
		t.Errorf("-margin 4 in 8x8: exit %d, stderr %s", code, stderr)
	}
}
