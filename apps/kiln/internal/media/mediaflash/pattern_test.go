package mediaflash

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// stripes is a w x h frame of bg with vertical stripes of a and b, each width pixels wide, inside region; offset moves them right.
func stripes(w, h int, bg, a, b color.NRGBA, region image.Rectangle, width, offset int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := bg
			if image.Pt(x, y).In(region) {
				c = a
				if ((x-offset)%(2*width)+2*width)%(2*width) >= width {
					c = b
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// sequenceOf adds frames to a sequence at 30 fps.
func sequenceOf(t *testing.T, frames ...*image.NRGBA) *Sequence {
	t.Helper()
	b := frames[0].Bounds()
	s, err := NewSequence(b.Dx(), b.Dy(), black, SourcePNG)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range frames {
		if err := s.Add(f, 1.0/30); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// still is n copies of img.
func still(img *image.NRGBA, n int) []*image.NRGBA {
	out := make([]*image.NRGBA, n)
	for i := range out {
		out[i] = img
	}
	return out
}

// drift is n frames of stripes over the whole of 128x36 frames, wide enough for ten pairs of 6-px stripes, moving by the steps, cycling through them.
func drift(n, width int, a, b color.NRGBA, steps ...int) []*image.NRGBA {
	out := make([]*image.NRGBA, n)
	off := 0
	for i := range out {
		out[i] = stripes(128, 36, black, a, b, image.Rect(0, 0, 128, 36), width, off)
		off += steps[i%len(steps)]
	}
	return out
}

func TestAStaticGratingFailsByItsArea(t *testing.T) {
	half := image.Rect(0, 0, 32, 36)
	r := analyse(t, sequenceOf(t, still(stripes(64, 36, black, black, white, half, 1, 0), 10)...), Options{})
	if r.Pass || r.Pattern == nil || r.Pattern.Pass || !r.General.Pass || !r.Red.Pass {
		t.Fatalf("a still 1-px grating over half the frame: %+v", r)
	}
	w := r.Windows[0]
	if len(r.Windows) != 1 || w.Kind != KindPattern || w.StartFrame != 1 || w.EndFrame != 10 || w.StartTime != 0 || math.Abs(w.EndTime-1.0/3) > 1e-4 || w.Motion != MotionStationary || w.Pairs != 16 {
		t.Errorf("windows %+v", r.Windows)
	}
	// the half and the edge of its last stripe
	if w.Area < 0.5 || w.Area > 33.0/64+1e-4 {
		t.Errorf("area %g, want about half", w.Area)
	}
	if !r.PerFrame[0].PatternFail || round4(r.PerFrame[0].PatternArea) != w.Area {
		t.Errorf("frame stat %+v", r.PerFrame[0])
	}

	// the same grating in a band of three rows, under a tenth of the frame
	band := image.Rect(0, 0, 64, 3)
	r = analyse(t, sequenceOf(t, still(stripes(64, 36, black, black, white, band, 1, 0), 10)...), Options{})
	if !r.Pass || !r.Pattern.Pass || math.Abs(r.Pattern.MaxArea-3.0/36) > 1e-4 || r.Pattern.MaxPairs != 32 {
		t.Errorf("a grating over a twelfth of the frame: %+v %+v", r.Pattern, r.Windows)
	}
	// four rows fill a third of a 10 degree field's twelve
	quad := image.Rect(0, 0, 64, 4)
	if r := analyse(t, sequenceOf(t, still(stripes(64, 36, black, black, white, quad, 1, 0), 10)...), Options{Viewing: ViewingDesktop}); r.Pass || math.Abs(r.Pattern.MaxArea-4.0/12) > 1e-4 {
		t.Errorf("four rows on desktop viewing: %+v", r.Pattern)
	}
	// -area raises the limit
	if r := analyse(t, sequenceOf(t, still(stripes(64, 36, black, black, white, half, 1, 0), 10)...), Options{Area: 0.6}); !r.Pass {
		t.Errorf("half the frame failed a 60%% limit: %+v", r.Pattern)
	}
}

func TestPatternContrastFollowsTheFlashThresholds(t *testing.T) {
	for _, c := range []struct {
		name string
		a, b color.NRGBA
		fail bool
	}{
		{"0.30 and 0.35", grey(0.30), grey(0.35), false},
		{"0.85 and 1.0", grey(0.85), white, false},
		{"0 and 0.15", black, grey(0.15), true},
		{"0.78 and 1.0", grey(0.78), white, true},
	} {
		r := analyse(t, sequenceOf(t, still(stripes(64, 36, black, c.a, c.b, full, 2, 0), 4)...), Options{})
		if r.Pattern.Pass == c.fail {
			t.Errorf("stripes of %s: %+v", c.name, r.Pattern)
		}
	}
}

func TestMoreThanFivePairsMakeAPattern(t *testing.T) {
	// white stripes on black: five of them make five pairs with the dark between and after, six make six
	five := stripes(64, 36, black, white, black, image.Rect(2, 0, 56, 36), 6, 2)
	if r := analyse(t, sequenceOf(t, still(five, 4)...), Options{}); !r.Pattern.Pass || r.Pattern.MaxPairs != 0 {
		t.Errorf("five pairs: %+v", r.Pattern)
	}
	six := stripes(64, 36, black, white, black, image.Rect(2, 0, 57, 36), 5, 2)
	if r := analyse(t, sequenceOf(t, still(six, 4)...), Options{}); r.Pattern.Pass || r.Pattern.MaxPairs != 6 {
		t.Errorf("six pairs: %+v", r.Pattern)
	}
}

// patternWindows are r's pattern windows.
func patternWindows(r *Result) []Window {
	var out []Window
	for _, w := range r.Windows {
		if w.Kind == KindPattern {
			out = append(out, w)
		}
	}
	return out
}

func TestSmoothDriftIsExemptAndOtherMotionIsNot(t *testing.T) {
	// 6-px stripes moving a pixel a frame flow in one direction (each pixel flashes 2.5 times a second, under the flash limit)
	r := analyse(t, sequenceOf(t, drift(30, 6, black, white, 1)...), Options{})
	if !r.Pass || r.Pattern.DriftFrames != 30 || r.Pattern.MaxArea != 0 || r.Pattern.MaxPairs < 10 {
		t.Errorf("a smooth drift: %+v %+v", r.Pattern, r.Windows)
	}
	// so do two pixels a frame the other way, and a seamless loop; the pattern test alone judges motion
	if r := analyse(t, sequenceOf(t, drift(30, 6, black, white, -2)...), Options{}); !r.Pattern.Pass {
		t.Errorf("a drift of 2 px to the left: %+v", r.Pattern)
	}
	if r := analyse(t, sequenceOf(t, drift(12, 6, black, white, 1)...), Options{Loop: true}); !r.Pattern.Pass || r.Pattern.DriftFrames != 12 {
		t.Errorf("a looping drift: %+v", r.Pattern)
	}
	for _, c := range []struct {
		name   string
		frames []*image.NRGBA
	}{
		// back and forth changes direction
		{"oscillating", drift(30, 6, black, white, 1, -1)},
		// half a period a frame reverses the contrast
		{"reversing", drift(30, 6, black, white, 6)},
		// a 1-px grating moving a pixel a frame cannot be told from one reversing
		{"a 1-px drift", drift(30, 1, black, white, 1)},
		// moving, then still
		{"stopping", append(drift(10, 6, black, white, 1), still(stripes(128, 36, black, black, white, image.Rect(0, 0, 128, 36), 6, 10), 10)...)},
	} {
		r := analyse(t, sequenceOf(t, c.frames...), Options{})
		if w := patternWindows(r); r.Pattern.Pass || len(w) == 0 || w[0].Motion != MotionChanging {
			t.Errorf("%s: %+v %+v", c.name, r.Pattern, w)
		}
	}
	// a drift whose loop jumps back judges the frames at the seam
	r = analyse(t, sequenceOf(t, drift(5, 6, black, white, 1)...), Options{Loop: true})
	if r.Pattern.Pass || r.Pattern.DriftFrames != 3 {
		t.Fatalf("a drift jumping back at the seam: %+v", r.Pattern)
	}
	if w := patternWindows(r); len(w) != 1 || w[0].StartFrame != 5 || w[0].EndFrame != 1 || math.Abs(w[0].StartTime-4.0/30) > 1e-4 || math.Abs(w[0].EndTime-6.0/30) > 1e-4 {
		t.Errorf("seam windows %+v, want frame 5 to frame 1", w)
	}
}

func TestCheckerboardsAreRowsOfElements(t *testing.T) {
	board := func(size int) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 64, 36))
		for y := range 36 {
			for x := range 64 {
				if (x/size+y/size)%2 == 0 {
					img.SetNRGBA(x, y, white)
				} else {
					img.SetNRGBA(x, y, black)
				}
			}
		}
		return img
	}
	// 2-px squares make 16 pairs a row
	if r := analyse(t, sequenceOf(t, still(board(2), 4)...), Options{}); r.Pattern.Pass || r.Pattern.MaxPairs != 16 {
		t.Errorf("a 2-px checkerboard: %+v", r.Pattern)
	}
	// 8-px squares make four pairs a row and fewer a column
	if r := analyse(t, sequenceOf(t, still(board(8), 4)...), Options{}); !r.Pattern.Pass {
		t.Errorf("an 8-px checkerboard: %+v", r.Pattern)
	}
}

func TestLargeFramesKeepTwoPixelStripes(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 640, 360))
	for y := range 360 {
		for x := range 640 {
			if x/2%2 == 0 {
				img.SetNRGBA(x, y, white)
			} else {
				img.SetNRGBA(x, y, black)
			}
		}
	}
	s := sequenceOf(t, img, img)
	if s.patW != 320 || s.patH != 180 {
		t.Fatalf("pattern samples %dx%d", s.patW, s.patH)
	}
	if r := analyse(t, s, Options{}); r.Pattern.Pass || r.Pattern.MaxArea < 0.99 {
		t.Errorf("2-px stripes on a 640x360 frame: %+v", r.Pattern)
	}
}

func TestSkipPatterns(t *testing.T) {
	s := sequenceOf(t, still(stripes(64, 36, black, black, white, full, 1, 0), 4)...)
	r := analyse(t, s, Options{SkipPatterns: true})
	if !r.Pass || r.Pattern != nil || len(r.Windows) != 0 {
		t.Errorf("skipped: %+v", r)
	}
}

func TestPatternDeterminism(t *testing.T) {
	frames := drift(30, 4, black, white, 1, -1)
	a := analyse(t, sequenceOf(t, frames...), Options{Viewing: ViewingDesktop, Loop: true})
	b := analyse(t, sequenceOf(t, frames...), Options{Viewing: ViewingDesktop, Loop: true})
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two analyses differ")
	}
	if pa, pb := Plot(a, PlotOptions{}), Plot(b, PlotOptions{}); !bytes.Equal(pa.Pix, pb.Pix) {
		t.Fatal("two plots differ")
	}
}

// TestPatternPlotGolden holds the strip of 8 frames, a grating over most of the frame for four still frames then over two rows of nine for four, to a 64x36 golden.
func TestPatternPlotGolden(t *testing.T) {
	half := stripes(16, 9, black, black, white, image.Rect(0, 0, 14, 9), 1, 0)
	band := stripes(16, 9, black, black, white, image.Rect(0, 0, 14, 2), 1, 0)
	r := analyse(t, sequenceOf(t, append(still(half, 4), still(band, 4)...)...), Options{})
	if r.Pass || r.Windows[0].EndFrame != 4 {
		t.Fatalf("the plotted pattern: %+v", r.Windows)
	}
	img := Plot(r, PlotOptions{FrameWidth: 8, Height: 36})
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "plot-pattern.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
