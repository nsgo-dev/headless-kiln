package rendercore

import (
	"math"
	"runtime"
	"slices"
	"testing"
)

// glareTestImage is a w x h scene-linear image of grey bg with one pixel of luminance peak at (px, py).
func glareTestImage(w, h, px, py int, bg, peak float32) []float32 {
	src := make([]float32, 3*w*h)
	for i := range w * h {
		src[3*i], src[3*i+1], src[3*i+2] = bg, bg, bg
	}
	o := 3 * (py*w + px)
	src[o], src[o+1], src[o+2] = peak, peak, peak
	return src
}

func glareAt(g []float32, w, x, y int) float32 { return g[3*(y*w+x)] }

func TestGlareOnlyAboveThreshold(t *testing.T) {
	const w, h = 48, 32
	for _, kind := range []string{GlareFog, GlareStreaks, GlareStarburst, GlareGhosts} {
		g := DefaultGlare(kind)
		g.Size = 6
		// Every pixel at or below the threshold: no glare at all, however bright the frame is below it.
		dim := glareTestImage(w, h, 10, 10, 0.9, 1.0)
		if out := ComputeGlare(dim, w, h, g, 1); slices.ContainsFunc(out, func(v float32) bool { return v != 0 }) {
			t.Errorf("%s: a frame with nothing above threshold %v glares", kind, g.Threshold)
		}
		// One pixel 4 above the threshold glares by its excess only.
		bright := glareTestImage(w, h, 20, 16, 0.9, 5)
		out := ComputeGlare(bright, w, h, g, 1)
		var sum float64
		for _, v := range out {
			if v < 0 {
				t.Fatalf("%s: negative glare %v", kind, v)
			}
			sum += float64(v)
		}
		if sum == 0 {
			t.Fatalf("%s: a pixel above the threshold does not glare", kind)
		}
		// The grey background stays out of it: raising it to the threshold changes nothing.
		brighter := glareTestImage(w, h, 20, 16, 1.0, 5)
		if got := ComputeGlare(brighter, w, h, g, 1); !slices.Equal(got, out) {
			t.Errorf("%s: background at the threshold changed the glare", kind)
		}
	}

	// Fog spreads the excess light without adding any: its glare sums to intensity x excess per channel.
	g := DefaultGlare(GlareFog)
	g.Size, g.Intensity = 4, 1
	out := ComputeGlare(glareTestImage(w, h, 24, 16, 0, 3), w, h, g, 1)
	var sum float64
	for i := 0; i < len(out); i += 3 {
		sum += float64(out[i])
	}
	if math.Abs(sum-2) > 1e-4 {
		t.Errorf("fog glare of a pixel 2 above the threshold sums to %v, want 2", sum)
	}
	if glareAt(out, w, 24, 16) <= glareAt(out, w, 27, 16) || glareAt(out, w, 27, 16) <= 0 || glareAt(out, w, 24+5, 16) != 0 {
		t.Errorf("fog glare should fall off from the pixel and end past its 4 px radius: %v, %v, %v", glareAt(out, w, 24, 16), glareAt(out, w, 27, 16), glareAt(out, w, 29, 16))
	}
	// Intensity scales it linearly.
	g2 := g
	g2.Intensity = 0.5
	half := ComputeGlare(glareTestImage(w, h, 24, 16, 0, 3), w, h, g2, 1)
	if math.Abs(float64(half[3*(16*w+25)]*2-out[3*(16*w+25)])) > 1e-6 {
		t.Errorf("intensity 0.5 gives %v, want half of %v", half[3*(16*w+25)], out[3*(16*w+25)])
	}
}

func TestGlareShapes(t *testing.T) {
	const w, h = 64, 48
	const cx, cy = 32, 24
	src := glareTestImage(w, h, cx, cy, 0, 9)

	// Two streaks at 0 degrees are one horizontal line through the pixel.
	g := DefaultGlare(GlareStreaks)
	g.Size, g.Streaks, g.Intensity = 10, 2, 1
	out := ComputeGlare(src, w, h, g, 1)
	if glareAt(out, w, cx-5, cy) <= 0 || glareAt(out, w, cx+5, cy) <= 0 {
		t.Error("horizontal streaks do not reach 5 px either side")
	}
	if glareAt(out, w, cx, cy-5) != 0 || glareAt(out, w, cx+4, cy+4) != 0 {
		t.Error("horizontal streaks light pixels off their row")
	}
	// Rotated 90 degrees they run vertically instead.
	g.Angle = 90
	out = ComputeGlare(src, w, h, g, 1)
	if glareAt(out, w, cx, cy-5) <= 0 || glareAt(out, w, cx-5, cy) != 0 {
		t.Error("streaks at 90 degrees should run vertically")
	}

	// A starburst of 4 long and 4 short rays reaches farther along the axes than along the diagonals.
	g = DefaultGlare(GlareStarburst)
	g.Size, g.Streaks, g.Intensity = 12, 4, 1
	out = ComputeGlare(src, w, h, g, 1)
	if glareAt(out, w, cx+10, cy) <= 0 || glareAt(out, w, cx+7, cy+7) != 0 || glareAt(out, w, cx+4, cy+4) <= 0 {
		t.Errorf("starburst: axis 10 px %v, diagonal 7 px %v, diagonal 4 px %v; want long axis rays and short diagonal ones", glareAt(out, w, cx+10, cy), glareAt(out, w, cx+7, cy+7), glareAt(out, w, cx+4, cy+4))
	}

	// Ghosts mirror a highlight through the frame centre.
	off := glareTestImage(w, h, 10, 10, 0, 9)
	g = DefaultGlare(GlareGhosts)
	g.Size, g.Intensity = 8, 1
	out = ComputeGlare(off, w, h, g, 1)
	mx, my := w-1-10, h-1-10
	if glareAt(out, w, mx, my) <= glareAt(out, w, mx, 10) {
		t.Errorf("ghosts: the mirrored spot (%d, %d) %v is no brighter than (%d, 10) %v", mx, my, glareAt(out, w, mx, my), mx, glareAt(out, w, mx, 10))
	}

	// Supersampling scales the size: at scale 2 the fog reaches twice as far.
	g = DefaultGlare(GlareFog)
	g.Size, g.Intensity = 4, 1
	if out := ComputeGlare(src, w, h, g, 2); glareAt(out, w, cx+7, cy) <= 0 {
		t.Error("fog at scale 2 does not reach 7 px with size 4")
	}
}

func TestGlareDeterministic(t *testing.T) {
	const w, h = 96, 80
	src := make([]float32, 3*w*h)
	for i := range src {
		src[i] = float32((i*7919)%23) * 0.25
	}
	for _, kind := range []string{GlareFog, GlareStreaks, GlareStarburst, GlareGhosts} {
		g := DefaultGlare(kind)
		want := ComputeGlare(src, w, h, g, 1)
		prev := runtime.GOMAXPROCS(1)
		got := ComputeGlare(src, w, h, g, 1)
		runtime.GOMAXPROCS(prev)
		if !slices.Equal(got, want) {
			t.Errorf("%s: glare depends on GOMAXPROCS", kind)
		}
	}
}

func TestGlareValidate(t *testing.T) {
	ok := DefaultGlare(GlareFog)
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mod := range map[string]func(*Glare){
		"kind":          func(g *Glare) { g.Kind = "bloom" },
		"threshold":     func(g *Glare) { g.Threshold = -1 },
		"intensity":     func(g *Glare) { g.Intensity = math.NaN() },
		"big intensity": func(g *Glare) { g.Intensity = 1e300 },
		"size":          func(g *Glare) { g.Size = 0 },
		"big size":      func(g *Glare) { g.Size = MaxGlareSize + 1 },
		"streaks":       func(g *Glare) { g.Streaks = 0 },
		"angle":         func(g *Glare) { g.Angle = math.Inf(1) },
	} {
		g := ok
		mod(&g)
		if g.Validate() == nil {
			t.Errorf("%s: Validate accepted %+v", name, g)
		}
	}
	var none *Glare
	if none.Active() || (&Glare{}).Active() || !(&ok).Active() {
		t.Error("Active should be true only for a glare with a kind")
	}
	if !(Options{Format: FormatPNG, Glare: &ok}).FloatPath() || (Options{Format: FormatPNG}).FloatPath() {
		t.Error("FloatPath should follow Glare for PNG output")
	}
}
