package clitests11

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/motionvec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func runTexmotionvec(t *testing.T, args ...string) clidraw.TexmotionvecResult {
	t.Helper()
	args = append([]string{"texmotionvec", "-json"}, args...)
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc clidraw.TexmotionvecResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return doc
}

// The optical flow of the sliding box's colour sheet matches the exact vectors kiln sprite bakes, 4 pixels right a frame, within half a pixel inside the box, the last frame's motion taken from the frame before; it is the same on every run.
func TestTexmotionvecSpriteSheet(t *testing.T) {
	scene, cut := clitest4.WriteSlide(t, "[{time: 0, value: -0.4, interp: linear}, {time: 1, value: 0.4, interp: linear}]")
	dir := t.TempDir()
	sheet := filepath.Join(dir, "slide.png")
	clitest3.BakeSlide(t, scene, cut, sheet)
	out := filepath.Join(dir, "flow.png")
	doc := runTexmotionvec(t, sheet, "-grid", "4x1", "-o", out)
	if doc.Frames != 4 || doc.CellWidth != 48 || doc.CellHeight != 32 || doc.Loop || doc.MotionRange <= 0 {
		t.Fatalf("unexpected report: %+v", doc)
	}
	color, mv := clitest1.ReadPNG(t, sheet), clitest1.ReadPNG(t, out)
	if mv.Rect != color.Rect {
		t.Fatalf("motion sheet %v, colour sheet %v", mv.Rect, color.Rect)
	}
	opaque := func(x, y int) bool {
		return x >= 0 && y >= 0 && x < color.Rect.Dx() && y < color.Rect.Dy() && color.Pix[color.PixOffset(x, y)+3] == 255
	}
	for i := range 4 {
		inside := 0
		for y := range 32 {
			for x := i * 48; x < i*48+48; x++ {
				// The box's interior, two pixels from its edges.
				if !opaque(x-2, y) || !opaque(x+2, y) || !opaque(x, y-2) || !opaque(x, y+2) {
					continue
				}
				inside++
				off := mv.PixOffset(x, y)
				du, dv := motionvec.Decode(mv.Pix[off], mv.Pix[off+1], doc.MotionRange)
				if math.Abs(du*48-4) > 0.5 || math.Abs(dv*32) > 0.5 {
					t.Fatalf("frame %d: pixel %d,%d moves %.3f,%.3f px, want 4,0", i+1, x, y, du*48, dv*32)
				}
			}
		}
		if inside == 0 {
			t.Fatalf("frame %d has no interior", i+1)
		}
	}
	again := filepath.Join(dir, "again.png")
	if runTexmotionvec(t, sheet, "-grid", "4x1", "-o", again).PixelSHA256 != doc.PixelSHA256 {
		t.Fatal("flow differs between runs")
	}
}

// A sheet of one frame repeated encodes no motion anywhere, transparent or not; a looping sheet's last frame moves into its first.
func TestTexmotionvecStillAndLoop(t *testing.T) {
	dir := t.TempDir()
	frame := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 8; y < 24; y++ {
		for x := 6; x < 20; x++ {
			off := frame.PixOffset(x, y)
			frame.Pix[off], frame.Pix[off+1], frame.Pix[off+2], frame.Pix[off+3] = uint8(x*12), uint8(y*9), 90, 255
		}
	}
	still := image.NewRGBA(image.Rect(0, 0, 96, 64))
	for i := range 6 {
		draw.Draw(still, image.Rect(i%3*32, i/3*32, i%3*32+32, i/3*32+32), frame, image.Point{}, draw.Src)
	}
	sheet := filepath.Join(dir, "still.png")
	if err := mediaexr.WritePNG(sheet, still); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "still_motion.png")
	doc := runTexmotionvec(t, sheet, "-grid", "3x2", "-loop", "-o", out)
	if doc.MaxOffset != 0 || doc.MotionRange != motionvec.DefaultRange {
		t.Fatalf("still sheet: %+v", doc)
	}
	mv := clitest1.ReadPNG(t, out)
	for i := 0; i < len(mv.Pix); i += 4 {
		if mv.Pix[i] != 128 || mv.Pix[i+1] != 128 || mv.Pix[i+2] != 0 || mv.Pix[i+3] != 255 {
			t.Fatalf("pixel %d encodes %v, want no motion", i/4, mv.Pix[i:i+4])
		}
	}

	// Three frames of the square 3 pixels apart, then back: with -loop the last frame moves 6 pixels left into the first.
	moving := image.NewRGBA(image.Rect(0, 0, 96, 32))
	for i := range 3 {
		draw.Draw(moving, image.Rect(i*32+3*i, 0, i*32+32, 32), frame, image.Point{}, draw.Src)
	}
	sheet = filepath.Join(dir, "moving.png")
	if err := mediaexr.WritePNG(sheet, moving); err != nil {
		t.Fatal(err)
	}
	out = filepath.Join(dir, "moving_motion.png")
	doc = runTexmotionvec(t, sheet, "-grid", "3x1", "-loop", "-motion-range", "0.25", "-o", out)
	mv = clitest1.ReadPNG(t, out)
	for i, want := range []float64{3, 3, -6} {
		// The square's centre in frame i.
		off := mv.PixOffset(i*32+13+3*i, 16)
		du, _ := motionvec.Decode(mv.Pix[off], mv.Pix[off+1], doc.MotionRange)
		if math.Abs(du*32-want) > 0.5 {
			t.Errorf("frame %d moves %.3f px, want %v", i+1, du*32, want)
		}
	}
}

func TestTexmotionvecUsage(t *testing.T) {
	dir := t.TempDir()
	sheet := filepath.Join(dir, "s.png")
	if err := mediaexr.WritePNG(sheet, image.NewRGBA(image.Rect(0, 0, 30, 20))); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "m.png")
	for _, args := range [][]string{
		{"texmotionvec", sheet, "-o", out},
		{"texmotionvec", sheet, "-grid", "4x2", "-o", out},
		{"texmotionvec", sheet, "-grid", "3x2", "-frames", "7", "-o", out},
		{"texmotionvec", sheet, "-grid", "3x2", "-motion-range", "-1", "-o", out},
		{"texmotionvec", sheet, "-grid", "3x2"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("kiln %v exit=%d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
