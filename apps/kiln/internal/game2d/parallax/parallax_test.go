package parallax

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"regexp"
	"strconv"
	"testing"
)

func TestBandsSpacing(t *testing.T) {
	inv, err := Bands(10, 40, 3, SpacingInverse)
	if err != nil {
		t.Fatal(err)
	}
	// Even steps of 1/d: 1/10, 1/10 - 0.025, ...
	step := (1.0/10 - 1.0/40) / 3
	for i, b := range inv {
		want := 1 / (1.0/10 - step*float64(i))
		if math.Abs(b.Near-want) > 1e-9 {
			t.Errorf("inverse band %d near = %v, want %v", i, b.Near, want)
		}
	}
	if inv[0].Near != 10 || inv[2].Far != 40 {
		t.Errorf("inverse bands do not span [10, 40]: %+v", inv)
	}
	lin, err := Bands(10, 40, 3, SpacingLinear)
	if err != nil {
		t.Fatal(err)
	}
	if lin[1] != (Band{20, 30}) {
		t.Errorf("linear band 1 = %+v, want {20 30}", lin[1])
	}
	if _, err := Bands(0, 40, 3, SpacingInverse); err == nil {
		t.Error("inverse spacing from 0 should fail")
	}
	if _, err := BandsFromEdges([]float64{1, 3, 2}); err == nil {
		t.Error("decreasing edges should fail")
	}
	for d, want := range map[float64]int{5: 0, 10: 0, 19.99: 0, 20: 1, 35: 2, 99: 2} {
		if got := BandIndex(lin, d); got != want {
			t.Errorf("BandIndex(%v) = %d, want %d", d, got, want)
		}
	}
}

func TestScrollFactorAndHarmonicMean(t *testing.T) {
	if got := ScrollFactor(10, 40); got != 0.25 {
		t.Errorf("ScrollFactor(10, 40) = %v, want 0.25", got)
	}
	// A band spread evenly in depth scrolls at the mean of plane/d over it, which is plane/HarmonicMean.
	b := Band{10, 40}
	n := 200000
	sum := 0.0
	for i := range n {
		d := b.Near + (b.Far-b.Near)*(float64(i)+0.5)/float64(n)
		sum += 10 / d
	}
	if got, want := ScrollFactor(10, b.HarmonicMean()), sum/float64(n); math.Abs(got-want) > 1e-6 {
		t.Errorf("band scroll factor = %v, want the mean %v", got, want)
	}
	prev := math.Inf(1)
	for _, d := range []float64{5, 10, 20, 40, 80} {
		f := ScrollFactor(10, d)
		if f >= prev {
			t.Errorf("scroll factor %v at depth %v does not fall with depth", f, d)
		}
		prev = f
	}
}

func TestHazeAmountIncreasesWithDepth(t *testing.T) {
	prev := -1.0
	for _, tt := range []float64{0, 0.25, 0.5, 0.75, 1} {
		a := HazeAmount(0.6, tt)
		if a <= prev {
			t.Errorf("haze %v at t=%v is not above %v", a, tt, prev)
		}
		prev = a
	}
	if HazeAmount(0.6, 0) != 0 || math.Abs(HazeAmount(0.6, 1)-0.6) > 1e-12 {
		t.Errorf("haze ends = %v, %v; want 0 and 0.6", HazeAmount(0.6, 0), HazeAmount(0.6, 1))
	}
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	copy(img.Pix, []uint8{0, 0, 0, 255, 0, 0, 0, 0})
	ApplyHaze(img, color.RGBA{200, 100, 50, 255}, 0.5)
	if got := img.Pix[:8]; !bytes.Equal(got, []uint8{100, 50, 25, 255, 0, 0, 0, 0}) {
		t.Errorf("haze pixels = %v", got)
	}
}

// gradientCard is a w x h image whose column x is a ramp, transparent for the first gap columns: its left and right edges differ.
func gradientCard(w, h, gap int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := gap; x < w; x++ {
			o := y*img.Stride + x*4
			v := uint8(40 + 200*x/w)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = v, v/2, 255-v, 255
		}
	}
	return img
}

func TestCrossfadeWrapIsSeamless(t *testing.T) {
	src := gradientCard(80, 8, 6)
	if e := SeamError(src); e < 0.3 {
		t.Fatalf("test image seam error %v is too small to show anything", e)
	}
	out, err := CrossfadeWrap(src, 16)
	if err != nil {
		t.Fatal(err)
	}
	if out.Rect.Dx() != 64 {
		t.Fatalf("width = %d, want 64", out.Rect.Dx())
	}
	// Column 0 is source column 64 and the last is source column 63: neighbours.
	for y := range 8 {
		for c := range 4 {
			l, r := int(out.Pix[y*out.Stride+c]), int(out.Pix[y*out.Stride+63*4+c])
			if d := l - r; d < -4 || d > 4 {
				t.Fatalf("row %d channel %d: left %d, right %d", y, c, l, r)
			}
		}
	}
	if e := SeamError(out); e > 0.01 {
		t.Errorf("seam error after wrap = %v", e)
	}
	if _, err := CrossfadeWrap(src, 40); err == nil {
		t.Error("an overlap of half the width should fail")
	}
}

func TestSliceOwnershipAndBleed(t *testing.T) {
	w, h := 30, 4
	src := image.NewRGBA(image.Rect(0, 0, w, h))
	depth := DepthImage{W: w, H: h, Depth: make([]float64, w*h)}
	for y := range h {
		for x := range w {
			o := y*src.Stride + x*4
			src.Pix[o], src.Pix[o+1], src.Pix[o+2], src.Pix[o+3] = uint8(x*8), 100, 50, 255
			d := 12.0 // near: x < 10
			if x >= 10 {
				d = 22 // mid
			}
			if x >= 20 {
				d = 35 // far
			}
			depth.Depth[y*w+x] = d
		}
	}
	bands, _ := BandsFromEdges([]float64{10, 20, 30, 40})
	out, err := Slice(src, depth, bands, 3)
	if err != nil {
		t.Fatal(err)
	}
	alpha := func(k, x int) uint8 { return out[k].Image.Pix[x*4+3] }
	for x := range w {
		owner := x / 10
		if a := alpha(0, x); (owner == 0) != (a == 255) {
			t.Errorf("near layer alpha at x=%d = %d", x, a)
		}
		// The mid layer owns 10-19 and bleeds 3 pixels under the near layer, never into the far.
		wantMid := (x >= 7 && x < 20)
		if a := alpha(1, x); wantMid != (a == 255) {
			t.Errorf("mid layer alpha at x=%d = %d, want covered %v", x, a, wantMid)
		}
		// The farthest layer fills everything nearer.
		if a := alpha(2, x); a != 255 {
			t.Errorf("far layer alpha at x=%d = %d, want 255", x, a)
		}
	}
	for k, want := range []float64{12, 22, 35} {
		if math.Abs(out[k].MeanDepth-want) > 1e-9 {
			t.Errorf("layer %d mean depth = %v, want %v", k, out[k].MeanDepth, want)
		}
	}
}

func TestPreviewShiftsLayersByFactor(t *testing.T) {
	near := image.NewRGBA(image.Rect(0, 0, 20, 2))
	far := image.NewRGBA(image.Rect(0, 0, 20, 2))
	for y := range 2 {
		copy(near.Pix[y*near.Stride+10*4:], []uint8{255, 0, 0, 255})
		copy(far.Pix[y*far.Stride+10*4:], []uint8{0, 0, 255, 255})
	}
	strip, err := Preview([]*image.RGBA{near, far}, []float64{1, 0.5}, true, PreviewOptions{Steps: 2, Travel: 8, Background: color.RGBA{0, 0, 0, 255}, Gap: 1})
	if err != nil {
		t.Fatal(err)
	}
	if strip.Rect.Dy() != 5 {
		t.Fatalf("strip height = %d, want 5", strip.Rect.Dy())
	}
	// Second frame (rows 3-4): the camera moved 8, the near column moved 8 left to 2, the far one 4 left to 6.
	if c := strip.RGBAAt(2, 3); c.R != 255 {
		t.Errorf("near column not at x=2 in frame 2: %v", c)
	}
	if c := strip.RGBAAt(6, 3); c.B != 255 {
		t.Errorf("far column not at x=6 in frame 2: %v", c)
	}
}

func TestGodotSceneMotionScales(t *testing.T) {
	m := Manifest{Width: 256, Height: 128, Tile: "blend", Layers: []Layer{
		{Index: 0, File: "layer-0.png", ScrollFactor: 1},
		{Index: 1, File: "layer-1.png", ScrollFactor: 0.5},
		{Index: 2, File: "layer-2.png", ScrollFactor: 0.125},
	}}
	got := ParseGodotScrollScales(t, GodotScene(m, "res://bg/"))
	want := map[string]float64{"Layer0": 1, "Layer1": 0.5, "Layer2": 0.125}
	if len(got) != len(want) {
		t.Fatalf("parsed %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s scroll_scale = %v, want %v", k, got[k], v)
		}
	}
	scn := string(GodotScene(m, "res://bg/"))
	if !regexp.MustCompile(`path="res://bg/layer-2\.png"`).MatchString(scn) || !regexp.MustCompile(`repeat_size = Vector2\(256, 0\)`).MatchString(scn) {
		t.Errorf("scene lacks texture paths or repeat_size:\n%s", scn)
	}
}

// ParseGodotScrollScales reads each Parallax2D node's name and x scroll_scale back from a .tscn, checking both axes match.
func ParseGodotScrollScales(t *testing.T, scn []byte) map[string]float64 {
	t.Helper()
	node := regexp.MustCompile(`(?m)^\[node name="([^"]+)" type="Parallax2D" parent="\."\]\nscroll_scale = Vector2\(([-0-9.e]+), ([-0-9.e]+)\)$`)
	out := map[string]float64{}
	for _, m := range node.FindAllSubmatch(scn, -1) {
		x, err1 := strconv.ParseFloat(string(m[2]), 64)
		y, err2 := strconv.ParseFloat(string(m[3]), 64)
		if err1 != nil || err2 != nil || x != y {
			t.Fatalf("bad scroll_scale in %q", m[0])
		}
		out[string(m[1])] = x
	}
	return out
}
