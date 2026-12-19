package smokesim

import (
	"bytes"
	"image"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// puff is a still domain of 24 cells a side holding a dense ball of smoke at its centre.
func puff(t *testing.T) *Sim {
	t.Helper()
	o := tinyOptions()
	o.Res, o.Emitters = 24, nil
	s := newSim(t, o)
	dens := s.D.Density()
	for k := range s.NZ {
		for j := range s.NY {
			for i := range s.NX {
				dx, dy, dz := float64(i)+0.5-12, float64(j)+0.5-12, float64(k)+0.5-12
				if r := math.Sqrt(dx*dx + dy*dy + dz*dz); r < 8 {
					dens[s.Cell(i, j, k)] = float32(min(1, 8-r))
				}
			}
		}
	}
	return s
}

func sixWayRender(view string, w, h int) RenderOptions {
	return RenderOptions{View: view, Width: w, Height: h, Absorption: 12, Light: [3]float64{-1, 1.5, 1}, SelfShadow: true, SmokeColor: [3]float64{0.7, 0.7, 0.7}, FlameIntensity: 8, SixWay: true}
}

// lightmap decodes light c (SixWay order) of fr at every pixel to linear light premultiplied by opacity, the light the pixel sends the camera.
func lightmap(fr Frame, c int) func(x, y int) float64 {
	m := fr.SixWayPositive
	if c >= 3 {
		m, c = fr.SixWayNegative, c-3
	}
	return func(x, y int) float64 {
		o := m.PixOffset(x, y)
		v := float64(m.Pix[o+c]) / 255
		if v <= 0.04045 {
			v /= 12.92
		} else {
			v = math.Pow((v+0.055)/1.055, 2.4)
		}
		return v * float64(fr.SixWayPositive.Pix[o+3]) / 255
	}
}

// TestSixWayBrightestFacingEachLight lights a ball from each side: each side map is brightest on the half facing its light, front light reaches more of the visible surface than back light, and the channels sit in Unity's order.
func TestSixWayBrightestFacingEachLight(t *testing.T) {
	const n = 24
	fr, err := puff(t).Render(sixWayRender(ViewFront, n, n))
	if err != nil {
		t.Fatal(err)
	}
	sum := func(c int, in func(x, y int) bool) float64 {
		at, total := lightmap(fr, c), 0.0
		for y := range n {
			for x := range n {
				if in(x, y) {
					total += at(x, y)
				}
			}
		}
		return total
	}
	all := func(int, int) bool { return true }
	right := func(x, _ int) bool { return x >= n/2 }
	left := func(x, _ int) bool { return x < n/2 }
	top := func(_, y int) bool { return y < n/2 }
	bottom := func(_, y int) bool { return y >= n/2 }
	for _, c := range []struct {
		light       int
		lit, shaded func(x, y int) bool
	}{
		{SixWayRight, right, left},
		{SixWayLeft, left, right},
		{SixWayTop, top, bottom},
		{SixWayBottom, bottom, top},
	} {
		if l, s := sum(c.light, c.lit), sum(c.light, c.shaded); !(l > 2*s) || l == 0 {
			t.Errorf("%s light: lit half %.3f, far half %.3f, want the lit half over twice as bright", SixWayNames[c.light], l, s)
		}
	}
	if f, b := sum(SixWayFront, all), sum(SixWayBack, all); !(f > 2*b) || b == 0 {
		t.Errorf("front light %.3f, back light %.3f, want front over twice the back and back above zero", f, b)
	}
	// A back light shines through the thin rim, not the core.
	mid := func(x, y int) bool { return x >= n/2-2 && x < n/2+2 && y >= n/2-2 && y < n/2+2 }
	rim := func(x, y int) bool { dx, dy := x-n/2, y-n/2; d := dx*dx + dy*dy; return d >= 36 && d < 64 }
	if m, r := sum(SixWayBack, mid)/16, sum(SixWayBack, rim)/float64(countIn(n, rim)); !(r > m) {
		t.Errorf("back light: core %.4f, rim %.4f, want the rim brighter", m, r)
	}
	for i := 3; i < len(fr.Color.Pix); i += 4 {
		if fr.SixWayPositive.Pix[i] != fr.Color.Pix[i] {
			t.Fatalf("pixel %d: positive map alpha %d, colour alpha %d", i/4, fr.SixWayPositive.Pix[i], fr.Color.Pix[i])
		}
		if fr.SixWayNegative.Pix[i] != 0 {
			t.Fatalf("pixel %d: smoke has emission %d", i/4, fr.SixWayNegative.Pix[i])
		}
	}
}

func countIn(n int, in func(x, y int) bool) int {
	c := 0
	for y := range n {
		for x := range n {
			if in(x, y) {
				c++
			}
		}
	}
	return c
}

// TestSixWayLightsFollowTheView checks the camera-relative axes: back points away from the camera, along each view's line of sight.
func TestSixWayLightsFollowTheView(t *testing.T) {
	for view, want := range map[string][6][3]float64{
		ViewFront: {{1, 0, 0}, {0, 1, 0}, {0, 0, -1}, {-1, 0, 0}, {0, -1, 0}, {0, 0, 1}},
		ViewSide:  {{0, 0, -1}, {0, 1, 0}, {-1, 0, 0}, {0, 0, 1}, {0, -1, 0}, {1, 0, 0}},
		ViewTop:   {{1, 0, 0}, {0, 0, -1}, {0, -1, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 1, 0}},
	} {
		got, err := SixWayLights(view)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: lights %v, want %v", view, got, want)
		}
	}
}

// TestSixWayEmissionOnlyForFire bakes the same emitter as smoke and as fire: only fire writes the negative map's A.
func TestSixWayEmissionOnlyForFire(t *testing.T) {
	for _, flow := range []string{FlowSmoke, FlowFire} {
		o := tinyOptions()
		o.Flow = flow
		r, err := Bake(BakeOptions{Sim: o, Render: testRender(), Frames: 3, Substeps: 1, FPS: 24})
		if err != nil {
			t.Fatal(err)
		}
		glowing := 0
		for _, fr := range r.Frames {
			for i := 3; i < len(fr.SixWayNegative.Pix); i += 4 {
				if fr.SixWayNegative.Pix[i] != 0 {
					glowing++
				}
				if fr.SixWayPositive.Pix[i] != fr.Color.Pix[i] {
					t.Fatalf("%s: positive map alpha differs from the colour's at pixel %d", flow, i/4)
				}
			}
		}
		if (glowing > 0) != (flow == FlowFire) {
			t.Errorf("%s: %d emitting pixels", flow, glowing)
		}
	}
}

// TestSixWayLoopCrossfades checks a loop blends the six-way maps of its extra frames into the first ones as it does the colour.
func TestSixWayLoopCrossfades(t *testing.T) {
	const frames, extra = 4, 2
	o := tinyOptions()
	o.Flow = FlowBoth
	raw, err := Bake(BakeOptions{Sim: o, Render: testRender(), Frames: frames + extra, Substeps: 1, FPS: 24})
	if err != nil {
		t.Fatal(err)
	}
	looped, err := Bake(BakeOptions{Sim: o, Render: testRender(), Frames: frames, Substeps: 1, FPS: 24, Loop: true, LoopFrames: extra})
	if err != nil {
		t.Fatal(err)
	}
	for i := range frames {
		head, got := raw.Frames[i], looped.Frames[i]
		pos, neg := head.SixWayPositive, head.SixWayNegative
		if i < extra {
			tail, w := raw.Frames[frames+i], float64(i+1)/float64(extra+1)
			pos, neg = image.NewNRGBA(pos.Rect), image.NewNRGBA(neg.Rect)
			crossfadePix(pos.Pix, tail.SixWayPositive.Pix, head.SixWayPositive.Pix, w)
			crossfadePix(neg.Pix, tail.SixWayNegative.Pix, head.SixWayNegative.Pix, w)
		}
		if !bytes.Equal(got.SixWayPositive.Pix, pos.Pix) || !bytes.Equal(got.SixWayNegative.Pix, neg.Pix) {
			t.Fatalf("frame %d: six-way maps are not the crossfade of the loop", i)
		}
	}
	if bytes.Equal(looped.Frames[0].SixWayPositive.Pix, raw.Frames[0].SixWayPositive.Pix) {
		t.Fatal("the loop left the first frame's six-way map unchanged")
	}
}

// TestSixWayGolden holds the ball's positive and negative maps side by side, 64x32.
func TestSixWayGolden(t *testing.T) {
	fr, err := puff(t).Render(sixWayRender(ViewFront, 32, 32))
	if err != nil {
		t.Fatal(err)
	}
	// Copied byte for byte: the negative map's A is emission, so drawing through premultiplied colour would drop its RGB.
	got := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		copy(got.Pix[got.PixOffset(0, y):], fr.SixWayPositive.Pix[fr.SixWayPositive.PixOffset(0, y):][:4*32])
		copy(got.Pix[got.PixOffset(32, y):], fr.SixWayNegative.Pix[fr.SixWayNegative.PixOffset(0, y):][:4*32])
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "sixway.png"), got, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
