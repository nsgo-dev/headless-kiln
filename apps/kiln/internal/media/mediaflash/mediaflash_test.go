package mediaflash

import (
	"bytes"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

var (
	black = color.NRGBA{0, 0, 0, 255}
	white = color.NRGBA{255, 255, 255, 255}
	red   = color.NRGBA{255, 0, 0, 255}
)

// grey returns the 8-bit grey whose relative luminance is closest to l.
func grey(l float64) color.NRGBA {
	v := linearToSRGB8(l)
	return color.NRGBA{v, v, v, 255}
}

// square returns frame i of a hz square wave at fps: whether it shows the second state.
func square(i int, hz, fps float64) bool {
	return int(math.Floor(float64(i)*2*hz/fps))%2 == 1
}

// flashFrame is a w x h frame of base with the rect region in c.
func flashFrame(w, h int, base, c color.NRGBA, region image.Rectangle) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if image.Pt(x, y).In(region) {
				img.SetNRGBA(x, y, c)
			} else {
				img.SetNRGBA(x, y, base)
			}
		}
	}
	return img
}

// strobe is seconds of a hz flash between a and b over region of a 64x36 frame at 30 fps, the rest of the frame a.
func strobe(t *testing.T, hz, seconds float64, a, b color.NRGBA, region image.Rectangle) *Sequence {
	t.Helper()
	const w, h, fps = 64, 36, 30.0
	s, err := NewSequence(w, h, black, SourcePNG)
	if err != nil {
		t.Fatal(err)
	}
	for i := range int(seconds * fps) {
		c := a
		if square(i, hz, fps) {
			c = b
		}
		if err := s.Add(flashFrame(w, h, a, c, region), 1/fps); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

var full = image.Rect(0, 0, 64, 36)

func analyse(t *testing.T, s *Sequence, o Options) *Result {
	t.Helper()
	r, err := Analyze(s, o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func kinds(r *Result) map[string]int {
	m := map[string]int{}
	for _, w := range r.Windows {
		m[w.Kind]++
	}
	return m
}

func TestAFiveHertzFullFrameFlashFails(t *testing.T) {
	r := analyse(t, strobe(t, 5, 2, black, white, full), Options{})
	if r.Pass || r.General.Pass {
		t.Fatalf("a 5 Hz black and white strobe passed: %+v", r)
	}
	if r.General.MaxFlashes != 5 || r.General.MaxArea != 1 {
		t.Errorf("general: %+v, want 5 flashes over the whole frame", r.General)
	}
	if !r.Red.Pass || kinds(r)[KindRed] != 0 {
		t.Errorf("black and white failed the red test: %+v", r.Windows)
	}
	w := r.Windows[0]
	if w.Kind != KindGeneral || w.StartFrame != 1 || w.StartTime != 0 || w.Flashes != 5 || w.Area != 1 {
		t.Errorf("first window %+v", w)
	}
	if w.EndTime <= w.StartTime+1-1e-3 || w.EndFrame <= w.StartFrame {
		t.Errorf("window %+v ends before a second has passed", w)
	}
}

func TestATwoHertzFlashPasses(t *testing.T) {
	r := analyse(t, strobe(t, 2, 3, black, white, full), Options{})
	if !r.Pass || len(r.Windows) != 0 {
		t.Fatalf("a 2 Hz strobe failed: %+v", r.Windows)
	}
	if r.General.MaxFlashes != 2 {
		t.Errorf("max flashes %g, want 2", r.General.MaxFlashes)
	}
}

func TestThreeFlashesASecondPassAndFourFail(t *testing.T) {
	if r := analyse(t, strobe(t, 3, 3, black, white, full), Options{}); !r.Pass {
		t.Errorf("3 Hz failed with %g flashes", r.General.MaxFlashes)
	}
	if r := analyse(t, strobe(t, 4, 3, black, white, full), Options{}); r.Pass {
		t.Errorf("4 Hz passed with %g flashes", r.General.MaxFlashes)
	}
}

func TestTheAreaOfAFlashDecides(t *testing.T) {
	tenth := image.Rect(0, 0, 6, 36)  // 9.4% of the frame
	forty := image.Rect(0, 0, 26, 36) // 40.6%
	r := analyse(t, strobe(t, 5, 2, black, white, tenth), Options{})
	if !r.Pass {
		t.Errorf("a 5 Hz flash over 10%% of the frame failed: %+v", r.Windows)
	}
	if math.Abs(r.General.MaxArea-6.0/64) > 1e-4 {
		t.Errorf("max area %g, want %g", r.General.MaxArea, 6.0/64)
	}
	if r := analyse(t, strobe(t, 5, 2, black, white, forty), Options{}); r.Pass || r.Windows[0].Area != math.Round(26.0/64*1e4)/1e4 {
		t.Errorf("a 5 Hz flash over 40%% of the frame: %+v", r.Windows)
	}
	// -area raises the limit
	if r := analyse(t, strobe(t, 5, 2, black, white, forty), Options{Area: 0.5}); !r.Pass {
		t.Errorf("40%% failed a 50%% limit: %+v", r.Windows)
	}
	// on a desktop the tenth fills more than a quarter of a 10 degree field, a third of the frame across
	r = analyse(t, strobe(t, 5, 2, black, white, tenth), Options{Viewing: ViewingDesktop})
	if r.Pass || r.Viewing != ViewingDesktop {
		t.Errorf("a tenth of the frame passed the desktop field: %+v", r)
	}
	if want := math.Round(6.0/21*1e4) / 1e4; r.General.MaxArea != want {
		t.Errorf("desktop area %g, want %g of a 21x12 field", r.General.MaxArea, want)
	}
}

func TestTheDarkerStateMustBeBelowPointEight(t *testing.T) {
	// both states bright: a change of 0.15 whose darker state is not below 0.80 is no flash
	if r := analyse(t, strobe(t, 5, 2, grey(0.85), white, full), Options{}); !r.Pass {
		t.Errorf("0.85 to 1.0 failed: %+v", r.General)
	}
	// the same change among dark states is
	if r := analyse(t, strobe(t, 5, 2, black, grey(0.15), full), Options{}); r.Pass {
		t.Errorf("0 to 0.15 passed: %+v", r.General)
	}
	// a change under 10% of the maximum is not
	if r := analyse(t, strobe(t, 5, 2, black, grey(0.05), full), Options{}); !r.Pass || r.General.MaxFlashes != 0 {
		t.Errorf("0 to 0.05 counted: %+v", r.General)
	}
	// a darker state just below 0.80 counts
	if r := analyse(t, strobe(t, 5, 2, grey(0.78), white, full), Options{}); r.Pass {
		t.Errorf("0.78 to 1.0 passed: %+v", r.General)
	}
}

func TestSaturatedRedIsTheRedTests(t *testing.T) {
	same := grey(0.2126) // the luminance of pure red
	// red against the grey of its own luminance: no general flash, a red one
	r := analyse(t, strobe(t, 5, 2, same, red, full), Options{})
	if k := kinds(r); k[KindRed] == 0 || k[KindGeneral] != 0 || r.Red.Pass || !r.General.Pass {
		t.Errorf("red against equal grey: %+v", r.Windows)
	}
	// the same luminance change in grey is the general test's alone
	r = analyse(t, strobe(t, 5, 2, black, same, full), Options{})
	if k := kinds(r); k[KindGeneral] == 0 || k[KindRed] != 0 {
		t.Errorf("grey against black: %+v", r.Windows)
	}
	// red against black fails both
	r = analyse(t, strobe(t, 5, 2, black, red, full), Options{})
	if k := kinds(r); k[KindGeneral] == 0 || k[KindRed] == 0 {
		t.Errorf("red against black: %+v", r.Windows)
	}
	// a dim red too dark for a general flash is still a red one
	r = analyse(t, strobe(t, 5, 2, black, color.NRGBA{96, 0, 0, 255}, full), Options{})
	if k := kinds(r); k[KindRed] == 0 || k[KindGeneral] != 0 {
		t.Errorf("dim red against black: %+v", r.Windows)
	}
	// an orange below the 0.8 red ratio is no red flash
	r = analyse(t, strobe(t, 5, 2, same, color.NRGBA{255, 140, 0, 255}, full), Options{})
	if kinds(r)[KindRed] != 0 {
		t.Errorf("orange counted as saturated red: %+v", r.Windows)
	}
}

func TestStateOfFollowsTheDefinitions(t *testing.T) {
	w := stateOf(65535, 65535, 65535)
	if math.Abs(w.lum-1) > 1e-9 || w.redSat || math.Abs(w.u-d65[0]) > 1e-3 || math.Abs(w.v-d65[1]) > 1e-3 {
		t.Errorf("white: %+v", w)
	}
	r := stateOf(65535, 0, 0)
	if !r.redSat || math.Abs(r.lum-0.2126) > 1e-9 || math.Abs(r.u-0.4507) > 1e-3 || math.Abs(r.v-0.5229) > 1e-3 {
		t.Errorf("red: %+v", r)
	}
	if b := stateOf(0, 0, 0); b.redSat || b.u != d65[0] || b.v != d65[1] {
		t.Errorf("black: %+v", b)
	}
	if math.Abs(srgbLUT[128]-0.2158605) > 1e-6 {
		t.Errorf("sRGB 128 linearizes to %g", srgbLUT[128])
	}
}

func TestLoopingCountsAcrossTheSeam(t *testing.T) {
	// two frames, black then white, at 10 fps: one transition a play, five flashes a second looped
	s, _ := NewSequence(8, 8, black, SourcePNG)
	_ = s.Add(flashFrame(8, 8, black, black, image.Rectangle{}), 0.1)
	_ = s.Add(flashFrame(8, 8, white, white, image.Rectangle{}), 0.1)
	if r := analyse(t, s, Options{}); !r.Pass {
		t.Errorf("one play failed: %+v", r.Windows)
	}
	r := analyse(t, s, Options{Loop: true})
	if r.Pass || r.General.MaxFlashes != 5 {
		t.Fatalf("looped: %+v", r)
	}
	w := r.Windows[0]
	// the windows starting at either frame fail; the second's ends at frame 1 five plays on
	if w.StartFrame != 1 || w.StartTime != 0 || w.EndFrame != 1 || w.EndTime != 1.1 {
		t.Errorf("looped window %+v, want frame 1 at 0 s to frame 1 at 1.1 s", w)
	}
}

func writeGIF(t *testing.T, path string, frames int, delay, loop int) {
	t.Helper()
	g := &gif.GIF{LoopCount: loop}
	for i := range frames {
		p := image.NewPaletted(image.Rect(0, 0, 16, 9), palette.Plan9)
		c := uint8(0)
		if i%2 == 1 {
			c = 255
		}
		for j := range p.Pix {
			p.Pix[j] = uint8(p.Palette.Index(color.NRGBA{c, c, c, 255}))
		}
		g.Image = append(g.Image, p)
		g.Delay = append(g.Delay, delay)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGIFInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "strobe.gif")
	writeGIF(t, path, 20, 10, 0)
	s, err := LoadGIF(path, black)
	if err != nil {
		t.Fatal(err)
	}
	if s.Len() != 20 || !s.Loop || s.Source != SourceGIF || math.Abs(s.Duration()-2) > 1e-9 {
		t.Fatalf("loaded %d frames over %g s, loop %v", s.Len(), s.Duration(), s.Loop)
	}
	if r := analyse(t, s, Options{Loop: s.Loop}); r.Pass || r.General.MaxFlashes != 5 {
		t.Errorf("a 5 Hz GIF: %+v", r.General)
	}
	// delays under 2/100 s play at 1/10 s, as browsers play them
	writeGIF(t, path, 2, 1, -1)
	if s, err = LoadGIF(path, black); err != nil || s.Loop || math.Abs(s.Duration()-0.2) > 1e-9 {
		t.Fatalf("2 frames of delay 1: %v, %+v", err, s)
	}
	if r := analyse(t, s, Options{Loop: s.Loop}); !r.Pass {
		t.Errorf("a GIF played once with one transition failed: %+v", r.Windows)
	}
}

func TestSheetInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sheet.png")
	sheet := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for i := range 8 {
		c := color.NRGBA{0, 0, 0, 0} // clear cells show the background
		if i%2 == 1 {
			c = white
		}
		r := image.Rect((i%4)*16, (i/4)*16, (i%4+1)*16, (i/4+1)*16)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				sheet.SetNRGBA(x, y, c)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, sheet)
	_ = os.WriteFile(path, b.Bytes(), 0o644)
	s, err := LoadSheet(path, 4, 2, 0, 10, black)
	if err != nil {
		t.Fatal(err)
	}
	if s.Len() != 8 || s.Width != 16 || s.Height != 16 {
		t.Fatalf("sheet: %d frames of %dx%d", s.Len(), s.Width, s.Height)
	}
	if r := analyse(t, s, Options{Loop: true}); r.Pass || r.General.MaxFlashes != 5 {
		t.Errorf("a looped 10 fps alternating sheet: %+v", r.General)
	}
	// over a white background the clear cells no longer flash
	s, _ = LoadSheet(path, 4, 2, 0, 10, white)
	if r := analyse(t, s, Options{Loop: true}); !r.Pass {
		t.Errorf("over white: %+v", r.General)
	}
	if _, err := LoadSheet(path, 3, 2, 0, 10, black); err == nil {
		t.Error("a 3x2 grid of a 64x32 sheet loaded")
	}
	if _, err := LoadSheet(path, 4, 2, 9, 10, black); err == nil {
		t.Error("9 frames of a 4x2 grid loaded")
	}
	if s, _ := LoadSheet(path, 4, 2, 5, 10, black); s.Len() != 5 {
		t.Errorf("-frames 5 gave %d frames", s.Len())
	}
}

func TestLargeFramesAreAveragedOntoTheGrid(t *testing.T) {
	s, err := NewSequence(640, 360, black, SourcePNG)
	if err != nil {
		t.Fatal(err)
	}
	if s.GridW != MaxGridEdge || s.GridH != 90 {
		t.Fatalf("grid %dx%d", s.GridW, s.GridH)
	}
	// a checkerboard of single pixels averages to an even grey and does not flash when inverted
	for i := range 30 {
		img := image.NewNRGBA(image.Rect(0, 0, 640, 360))
		for y := range 360 {
			for x := range 640 {
				if (x+y+i)%2 == 0 {
					img.SetNRGBA(x, y, white)
				} else {
					img.SetNRGBA(x, y, black)
				}
			}
		}
		_ = s.Add(img, 1.0/30)
	}
	if r := analyse(t, s, Options{}); !r.Pass {
		t.Errorf("an inverting fine checkerboard failed: %+v", r.General)
	}
}

func TestDeterminism(t *testing.T) {
	a := analyse(t, strobe(t, 5, 2, black, red, image.Rect(4, 4, 40, 30)), Options{Viewing: ViewingDesktop})
	b := analyse(t, strobe(t, 5, 2, black, red, image.Rect(4, 4, 40, 30)), Options{Viewing: ViewingDesktop})
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two analyses differ")
	}
	if pa, pb := Plot(a, PlotOptions{}), Plot(b, PlotOptions{}); !bytes.Equal(pa.Pix, pb.Pix) {
		t.Fatal("two plots differ")
	}
}

func TestOptionErrors(t *testing.T) {
	s := strobe(t, 2, 1, black, white, full)
	for _, o := range []Options{{Area: -0.1}, {Area: 1.5}, {Area: math.NaN()}, {Viewing: "cinema"}} {
		if _, err := Analyze(s, o); err == nil {
			t.Errorf("%+v was accepted", o)
		}
	}
	empty, _ := NewSequence(4, 4, black, SourcePNG)
	if _, err := Analyze(empty, Options{}); err == nil {
		t.Error("an empty sequence was analysed")
	}
	if _, err := NewSequence(0, 4, black, SourcePNG); err == nil {
		t.Error("a 0x4 sequence was made")
	}
	if err := s.Add(image.NewNRGBA(image.Rect(0, 0, 8, 8)), 0.1); err == nil {
		t.Error("a frame of another size was added")
	}
	if err := s.Add(image.NewNRGBA(image.Rect(0, 0, 64, 36)), 0); err == nil {
		t.Error("a frame of no duration was added")
	}
}

func TestNaturalOrder(t *testing.T) {
	p := []string{"f10.png", "f2.png", "f1.png", "f02.png"}
	SortNatural(p)
	if want := []string{"f1.png", "f02.png", "f2.png", "f10.png"}; !reflect.DeepEqual(p, want) {
		t.Errorf("%v, want %v", p, want)
	}
}

// TestPlotGolden holds the strip of a failing 8-frame strobe to a 64x36 golden.
func TestPlotGolden(t *testing.T) {
	s, _ := NewSequence(16, 9, black, SourcePNG)
	for i := range 8 {
		c := black
		switch i % 4 {
		case 1:
			c = white
		case 3:
			c = red
		}
		_ = s.Add(flashFrame(16, 9, c, c, image.Rectangle{}), 1.0/8)
	}
	r := analyse(t, s, Options{})
	if r.Pass {
		t.Fatalf("the plotted strobe passed: %+v", r)
	}
	img := Plot(r, PlotOptions{FrameWidth: 8, Height: 36})
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 36 {
		t.Fatalf("plot is %v", b)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "plot-strobe.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
