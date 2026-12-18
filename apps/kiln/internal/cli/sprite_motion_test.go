package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/motionvec"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/spritesheet"
)

const slideScene = `version: 4
name: Slide
layers:
  - name: main
    objects:
      - id: sun
        rotX: -0.6
        rotY: 0.4
        light: {kind: directional}
      - id: crate
        "y": 0.3
        csg: {shape: box, size: [0.6, 0.6, 0.6]}
`

// writeSlide writes a box that a one-second cutscene slides along x through keys, linearly, and returns the scene and the cutscene.
func writeSlide(t *testing.T, keys string) (scene, cut string) {
	t.Helper()
	dir := t.TempDir()
	scene = writeTestFile(t, filepath.Join(dir, "slide.scene.yaml"), slideScene)
	writeTestFile(t, filepath.Join(dir, "slide.animation.yaml"), "type: animation\nversion: 1\nlength: 1\ntracks:\n  - property: \"x\"\n    keys: "+keys+"\n")
	cut = writeTestFile(t, filepath.Join(dir, "slide.cutscene.yaml"), `version: 2
kind: timeline
scene: slide.scene.yaml
length: 1s
tracks:
  - id: slide
    kind: animation
    target: crate
    clips:
      - {start: 0s, duration: 1s, animation: slide.animation.yaml}
`)
	return scene, cut
}

// bakeSlide bakes the front of the slide at 4 fps into 48x32 cells at 20 pixels a metre.
func bakeSlide(t *testing.T, scene, cut, out string, extra ...string) spriteResult {
	t.Helper()
	args := append([]string{"sprite", scene, "-anim", cut, "-fps", "4", "-dirs", "1", "-elevation", "0", "-size", "48x32", "-ppm", "20", "-device", "cpu", "-json", "-o", out}, extra...)
	var stdout, stderr bytes.Buffer
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("kiln %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc spriteResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return doc
}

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
	scene, cut := writeSlide(t, "[{time: 0, value: -0.4, interp: linear}, {time: 1, value: 0.4, interp: linear}]")
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.png")
	pdoc := bakeSlide(t, scene, cut, plain)
	if pdoc.MotionAtlas != "" || pdoc.MotionRange != 0 {
		t.Fatalf("motion without -motion-vectors: %+v", pdoc)
	}
	if _, err := os.Stat(spritesheet.MotionAtlasPath(plain)); !os.IsNotExist(err) {
		t.Fatalf("%s written without -motion-vectors", spritesheet.MotionAtlasPath(plain))
	}
	out := filepath.Join(dir, "slide.png")
	doc := bakeSlide(t, scene, cut, out, "-motion-vectors", "-atlas-format", "kiln")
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
	color, mv := readPNG(t, out), readPNG(t, doc.MotionAtlas)
	if mv.Rect != color.Rect {
		t.Fatalf("motion sheet %v, colour sheet %v", mv.Rect, color.Rect)
	}
	for i := range 4 {
		checkCellMotion(t, color, mv, doc.MotionRange, i, 4)
	}
	again := filepath.Join(dir, "again.png")
	bakeSlide(t, scene, cut, again, "-motion-vectors", "-workers", "1")
	if !bytes.Equal(readPNG(t, spritesheet.MotionAtlasPath(again)).Pix, mv.Pix) {
		t.Fatal("motion vectors differ between runs")
	}
}

// A looping box that slides right for half the clip and back for the other half moves 6 pixels right, right, left and left: the last frame moves into the first.
func TestSpriteMotionVectorsLoopWrap(t *testing.T) {
	scene, cut := writeSlide(t, "[{time: 0, value: -0.3, interp: linear}, {time: 0.5, value: 0.3, interp: linear}, {time: 1, value: -0.3, interp: linear}]")
	out := filepath.Join(t.TempDir(), "loop.png")
	doc := bakeSlide(t, scene, cut, out, "-loop", "-motion-vectors", "-motion-range", "0.25")
	if doc.MotionRange != 0.25 {
		t.Fatalf("motion range %v, want 0.25", doc.MotionRange)
	}
	color, mv := readPNG(t, out), readPNG(t, doc.MotionAtlas)
	for i, want := range []float64{6, 6, -6, -6} {
		checkCellMotion(t, color, mv, doc.MotionRange, i, want)
	}
}

func TestSpriteMotionVectorsUsage(t *testing.T) {
	scene, cut := writeSlide(t, "[{time: 0, value: 0}, {time: 1, value: 1}]")
	out := filepath.Join(t.TempDir(), "s.png")
	for _, args := range [][]string{
		{"sprite", scene, "-motion-vectors", "-o", out},
		{"sprite", scene, "-anim", cut, "-motion-vectors", "-motion-range", "0", "-o", out},
		{"sprite", scene, "-anim", cut, "-motion-vectors", "-motion-range", "fast", "-o", out},
	} {
		if code, _, _ := runCapture(t, args...); code != ExitUsage {
			t.Errorf("kiln %v exit=%d, want %d", args, code, ExitUsage)
		}
	}
}
