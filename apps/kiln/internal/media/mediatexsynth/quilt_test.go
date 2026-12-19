package mediatexsynth

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func encode(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := mediaexr.EncodePNG(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestQuiltWraps checks that the seams across the tile's wrap edges are no worse than its interior ones, while the sample itself, lit by a gradient, shows a hard edge when tiled.
func TestQuiltWraps(t *testing.T) {
	sample := pebbleSample(96, 96, 3)
	for _, size := range [][2]int{{192, 160}, {100, 260}} {
		res, err := Quilt(sample, nil, QuiltOptions{Width: size[0], Height: size[1], Patch: 32, Overlap: 6, Tolerance: 0.1, Seed: 7})
		if err != nil {
			t.Fatal(err)
		}
		r := res.Report
		if b := res.Image.Bounds(); b.Dx() != size[0] || b.Dy() != size[1] {
			t.Fatalf("tile is %v, want %v", b, size)
		}
		wrap, interior := seamErrors(toPixels(res.Image))
		if round6(wrap) != r.WrapSeamError || round6(interior) != r.InteriorSeamError {
			t.Fatalf("report seams %v/%v, measured %v/%v", r.WrapSeamError, r.InteriorSeamError, wrap, interior)
		}
		_, sampleInterior := seamErrors(toPixels(sample))
		t.Logf("%dx%d: %dx%d patches, wrap seam %.4f, interior %.4f (ratio %.2f); sample tiled as is: wrap %.4f, interior %.4f",
			size[0], size[1], r.Columns, r.Rows, r.WrapSeamError, r.InteriorSeamError, r.WrapSeamError/r.InteriorSeamError, r.SampleWrapSeamError, sampleInterior)
		if r.SampleWrapSeamError < 2*sampleInterior {
			t.Fatalf("the sample should not tile: wrap %v, interior %v", r.SampleWrapSeamError, sampleInterior)
		}
		if r.WrapSeamError > 1.5*r.InteriorSeamError {
			t.Errorf("wrap seam %v is not comparable to the interior's %v", r.WrapSeamError, r.InteriorSeamError)
		}
		if r.WrapSeamError > 0.5*r.SampleWrapSeamError {
			t.Errorf("wrap seam %v is not far below the sample's %v", r.WrapSeamError, r.SampleWrapSeamError)
		}
	}
}

// TestQuiltWrapSeamsAreCut checks the wrap seams against the quilt's own block seams: every boundary between two neighbouring patch columns or rows, the one across the wrap included, is cut along a minimum-error path, so no line of the tile stands out.
func TestQuiltWrapSeamsAreCut(t *testing.T) {
	res, err := Quilt(pebbleSample(96, 96, 5), nil, QuiltOptions{Width: 160, Height: 160, Patch: 32, Overlap: 8, Seed: 2})
	if err != nil {
		t.Fatal(err)
	}
	p := toPixels(res.Image)
	colErr := func(x int) float64 {
		var s float64
		for y := range p.h {
			a, b := p.rgb(x, y), p.rgb((x+1)%p.w, y)
			s += (abs(a[0]-b[0]) + abs(a[1]-b[1]) + abs(a[2]-b[2])) / 3
		}
		return s / float64(p.h)
	}
	var worst, mean float64
	for x := range p.w - 1 {
		e := colErr(x)
		worst = max(worst, e)
		mean += e
	}
	mean /= float64(p.w - 1)
	wrap := colErr(p.w - 1)
	t.Logf("column seams: wrap %.4f, interior mean %.4f, worst %.4f", wrap, mean, worst)
	if wrap > worst {
		t.Errorf("the wrap column %v is the worst seam of the tile (interior worst %v, mean %v)", wrap, worst, mean)
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func TestQuiltDeterministicPerSeed(t *testing.T) {
	sample := pebbleSample(64, 64, 1)
	run := func(seed uint64) []byte {
		res, err := Quilt(sample, nil, QuiltOptions{Width: 96, Height: 80, Patch: 24, Overlap: 4, Tolerance: 0.2, Seed: seed})
		if err != nil {
			t.Fatal(err)
		}
		return encode(t, res.Image)
	}
	a, b, c := run(9), run(9), run(10)
	if !bytes.Equal(a, b) {
		t.Fatal("the same seed gave different bytes")
	}
	if bytes.Equal(a, c) {
		t.Fatal("different seeds gave the same tile")
	}
}

// TestQuiltCompanionsShareSeams quilts a sample with an index map holding each pixel's own coordinates: every output pixel's index must name the sample pixel its colour came from.
func TestQuiltCompanionsShareSeams(t *testing.T) {
	const sw, sh = 72, 64
	sample := pebbleSample(sw, sh, 4)
	index := image.NewNRGBA64(image.Rect(0, 0, sw, sh))
	normal := image.NewNRGBA(image.Rect(0, 0, sw, sh))
	for y := range sh {
		for x := range sw {
			index.SetNRGBA64(x, y, color.NRGBA64{R: uint16(x), G: uint16(y), A: 65535})
			normal.SetNRGBA(x, y, color.NRGBA{R: uint8(3 * x), G: uint8(3 * y), B: 255, A: 255})
		}
	}
	res, err := Quilt(sample, []image.Image{index, normal}, QuiltOptions{Width: 150, Height: 130, Patch: 24, Overlap: 5, Seed: 11})
	if err != nil {
		t.Fatal(err)
	}
	out := res.Image.(*image.NRGBA)
	idx, ok := res.Companions[0].(*image.NRGBA64)
	if !ok {
		t.Fatalf("a 16-bit companion came back as %T", res.Companions[0])
	}
	nrm := res.Companions[1].(*image.NRGBA)
	var runs, pairs int
	for y := range 130 {
		for x := range 150 {
			c := idx.NRGBA64At(x, y)
			sx, sy := int(c.R), int(c.G)
			if sx >= sw || sy >= sh {
				t.Fatalf("pixel (%d, %d) has index (%d, %d) outside the sample", x, y, sx, sy)
			}
			if got, want := out.NRGBAAt(x, y), sample.NRGBAAt(sx, sy); got != want {
				t.Fatalf("pixel (%d, %d) is %v but its index (%d, %d) names %v", x, y, got, sx, sy, want)
			}
			if got, want := nrm.NRGBAAt(x, y), normal.NRGBAAt(sx, sy); got != want {
				t.Fatalf("normal at (%d, %d) is %v, want %v from (%d, %d)", x, y, got, want, sx, sy)
			}
			if x+1 < 150 {
				pairs++
				if n := idx.NRGBA64At(x+1, y); int(n.R) == sx+1 && int(n.G) == sy {
					runs++
				}
			}
		}
	}
	// Patches are copied whole between their seams, so most neighbours are neighbours in the sample too.
	if frac := float64(runs) / float64(pairs); frac < 0.85 {
		t.Errorf("only %.2f of horizontal neighbours are sample neighbours", frac)
	}
	for _, p := range res.Placements {
		if p.SX < 0 || p.SY < 0 || p.SX+p.W > sw || p.SY+p.H > sh {
			t.Errorf("placement %+v reads outside the sample", p)
		}
	}
}

func TestQuiltRejects(t *testing.T) {
	sample := pebbleSample(32, 32, 1)
	cases := []struct {
		o    QuiltOptions
		want string
	}{
		{QuiltOptions{Patch: 40}, "larger than"},
		{QuiltOptions{Patch: 24, Overlap: 9}, "overlap"},
		{QuiltOptions{Width: -1}, "output"},
		{QuiltOptions{Width: 8, Patch: 24, Overlap: 6}, "too small"},
		{QuiltOptions{Tolerance: -0.1}, "tolerance"},
		{QuiltOptions{Search: -3}, "search"},
	}
	for _, c := range cases {
		if _, err := Quilt(sample, nil, c.o); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: got %v, want an error about %q", c.o, err, c.want)
		}
	}
	if _, err := Quilt(sample, []image.Image{pebbleSample(16, 16, 1)}, QuiltOptions{}); err == nil || !strings.Contains(err.Error(), "companion") {
		t.Errorf("a companion of another size: %v", err)
	}
	if _, err := Quilt(pebbleSample(4, 4, 1), nil, QuiltOptions{}); err == nil {
		t.Error("a 4x4 sample was accepted")
	}
}

func TestResolveQuiltDefaults(t *testing.T) {
	o, err := ResolveQuiltOptions(QuiltOptions{}, 200, 120)
	if err != nil {
		t.Fatal(err)
	}
	if o.Width != 400 || o.Height != 240 || o.Patch != 30 || o.Overlap != 5 || o.Search != QuiltDefaultSearch {
		t.Fatalf("defaults %+v", o)
	}
}

// TestSeamPathFindsTheValley checks the dynamic programme on a strip whose only cheap path zigzags.
func TestSeamPathFindsTheValley(t *testing.T) {
	valley := []int{2, 3, 3, 2, 1, 0, 1, 2}
	path := seamPath(func(along, across int) int64 {
		if across == valley[along] {
			return 0
		}
		return 10
	}, 5, len(valley), 100)
	for i, p := range path {
		if p != 100+valley[i] {
			t.Fatalf("path %v, want the valley %v offset by 100", path, valley)
		}
	}
}
