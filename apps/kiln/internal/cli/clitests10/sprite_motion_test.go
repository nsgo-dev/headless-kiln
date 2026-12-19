package clitests10

import (
	"bytes"
	"encoding/json"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/motionvec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
)

// checkCellMotion checks that every pixel of cell i the colour sheet covers moves want pixels right, within half a pixel, and that every other pixel is still.
func checkCellMotion(t *testing.T, color, mv *image.RGBA, rng float64, i int, want float64) {
	t.Helper()
	const cw, ch = 48, 32
	x0, y0 := i%(color.Rect.Dx()/cw)*cw, i/(color.Rect.Dx()/cw)*ch
	covered := 0
	for y := y0; y < y0+ch; y++ {
		for x := x0; x < x0+cw; x++ {
			off := mv.PixOffset(x, y)
			du, dv := motionvec.Decode(mv.Pix[off], mv.Pix[off+1], rng)
			if color.Pix[color.PixOffset(x, y)+3] == 0 {
				if mv.Pix[off] != 128 || mv.Pix[off+1] != 128 || mv.Pix[off+2] != 0 || mv.Pix[off+3] != 255 {
					t.Fatalf("frame %d: background pixel %d,%d encodes %v, want no motion", i+1, x, y, mv.Pix[off:off+4])
				}
				continue
			}
			covered++
			if math.Abs(du*cw-want) > 0.5 || math.Abs(dv*ch) > 0.5 {
				t.Fatalf("frame %d: pixel %d,%d moves %.3f,%.3f px, want %v,0", i+1, x, y, du*cw, dv*ch, want)
			}
		}
	}
	if covered == 0 {
		t.Fatalf("frame %d is empty", i+1)
	}
}

// A box sliding 0.2 m a frame at 20 pixels a metre moves 4 pixels right in every frame, the last one into the clip's end; the colour sheet is the one baked without -motion-vectors, and the vectors are the same on every run.
func TestSpriteMotionVectorsTranslate(t *testing.T) {
	scene, cut := clitest4.WriteSlide(t, "[{time: 0, value: -0.4, interp: linear}, {time: 1, value: 0.4, interp: linear}]")
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.png")
	pdoc := clitest3.BakeSlide(t, scene, cut, plain)
	if pdoc.MotionAtlas != "" || pdoc.MotionRange != 0 {
		t.Fatalf("motion without -motion-vectors: %+v", pdoc)
	}
	if _, err := os.Stat(spritesheet.MotionAtlasPath(plain)); !os.IsNotExist(err) {
		t.Fatalf("%s written without -motion-vectors", spritesheet.MotionAtlasPath(plain))
	}
	out := filepath.Join(dir, "slide.png")
	doc := clitest3.BakeSlide(t, scene, cut, out, "-motion-vectors", "-atlas-format", "kiln")
	if doc.PixelSHA256 != pdoc.PixelSHA256 {
		t.Fatal("-motion-vectors changed the colour sheet")
	}
	if doc.MotionAtlas != spritesheet.MotionAtlasPath(out) || doc.MotionRange != 4.0/48 && doc.MotionRange != math.Ceil(4.0/48*1e4)/1e4 {
		t.Fatalf("motion atlas %q, range %v", doc.MotionAtlas, doc.MotionRange)
	}
	var at spritesheet.Atlas
	data, err := os.ReadFile(spritesheet.AtlasPath(out))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &at); err != nil {
		t.Fatal(err)
	}
	if at.MotionAtlas != "slide_motion.png" || at.MotionRange != doc.MotionRange {
		t.Fatalf("atlas motion %q, range %v", at.MotionAtlas, at.MotionRange)
	}
	color, mv := clitest1.ReadPNG(t, out), clitest1.ReadPNG(t, doc.MotionAtlas)
	if mv.Rect != color.Rect {
		t.Fatalf("motion sheet %v, colour sheet %v", mv.Rect, color.Rect)
	}
	for i := range 4 {
		checkCellMotion(t, color, mv, doc.MotionRange, i, 4)
	}
	again := filepath.Join(dir, "again.png")
	clitest3.BakeSlide(t, scene, cut, again, "-motion-vectors", "-workers", "1")
	if !bytes.Equal(clitest1.ReadPNG(t, spritesheet.MotionAtlasPath(again)).Pix, mv.Pix) {
		t.Fatal("motion vectors differ between runs")
	}
}

// A looping box that slides right for half the clip and back for the other half moves 6 pixels right, right, left and left: the last frame moves into the first.
func TestSpriteMotionVectorsLoopWrap(t *testing.T) {
	scene, cut := clitest4.WriteSlide(t, "[{time: 0, value: -0.3, interp: linear}, {time: 0.5, value: 0.3, interp: linear}, {time: 1, value: -0.3, interp: linear}]")
	out := filepath.Join(t.TempDir(), "loop.png")
	doc := clitest3.BakeSlide(t, scene, cut, out, "-loop", "-motion-vectors", "-motion-range", "0.25")
	if doc.MotionRange != 0.25 {
		t.Fatalf("motion range %v, want 0.25", doc.MotionRange)
	}
	color, mv := clitest1.ReadPNG(t, out), clitest1.ReadPNG(t, doc.MotionAtlas)
	for i, want := range []float64{6, 6, -6, -6} {
		checkCellMotion(t, color, mv, doc.MotionRange, i, want)
	}
}

func TestSpriteMotionVectorsUsage(t *testing.T) {
	scene, cut := clitest4.WriteSlide(t, "[{time: 0, value: 0}, {time: 1, value: 1}]")
	out := filepath.Join(t.TempDir(), "s.png")
	for _, args := range [][]string{
		{"sprite", scene, "-motion-vectors", "-o", out},
		{"sprite", scene, "-anim", cut, "-motion-vectors", "-motion-range", "0", "-o", out},
		{"sprite", scene, "-anim", cut, "-motion-vectors", "-motion-range", "fast", "-o", out},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("kiln %v exit=%d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
