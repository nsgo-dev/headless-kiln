package mediatexnormal2height

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func TestTexMedianFireflyRemovalAndEdgePreservation(t *testing.T) {
	// 1) Uniform gray (120, 120, 120) with 3 isolated white (255, 255, 255) fireflies.
	const w, h = 24, 24
	gray := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			gray.SetNRGBA(x, y, color.NRGBA{R: 120, G: 120, B: 120, A: 255})
		}
	}
	fireflies := [][2]int{{4, 5}, {12, 11}, {19, 18}}
	for _, p := range fireflies {
		gray.SetNRGBA(p[0], p[1], color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}

	opts := DefaultTexMedianOptions()
	opts.Radius = 1
	out, rep, err := TexMedian(gray, opts)
	if err != nil {
		t.Fatalf("TexMedian fireflies: %v", err)
	}
	if rep.Width != w || rep.Height != h || rep.Radius != 1 {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if rep.ModifiedPixels != 3 {
		t.Fatalf("expected ModifiedPixels=3, got %d", rep.ModifiedPixels)
	}
	if rep.MaxDelta < 100 {
		t.Fatalf("expected MaxDelta >= 100, got %d", rep.MaxDelta)
	}
	if rep.MaxDelta != 135 {
		t.Fatalf("expected exact MaxDelta=135 (255-120), got %d", rep.MaxDelta)
	}
	for y := range h {
		for x := range w {
			c := out.NRGBAAt(x, y)
			if c.R != 120 || c.G != 120 || c.B != 120 || c.A != 255 {
				t.Fatalf("pixel (%d,%d) = %+v, want (120,120,120,255)", x, y, c)
			}
		}
	}

	// 2) Sharp black/white half-plane edge must stay razor-sharp with Wrap=false.
	edge := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(0)
			if x >= w/2 {
				v = 255
			}
			edge.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	edgeOpts := DefaultTexMedianOptions()
	edgeOpts.Radius = 2
	edgeOpts.Wrap = false
	edgeOut, edgeRep, err := TexMedian(edge, edgeOpts)
	if err != nil {
		t.Fatalf("TexMedian edge: %v", err)
	}
	if edgeRep.ModifiedPixels != 0 || edgeRep.MaxDelta != 0 {
		t.Fatalf("expected sharp half-plane edge untouched, got modified=%d maxDelta=%d", edgeRep.ModifiedPixels, edgeRep.MaxDelta)
	}
	for y := range h {
		if got := edgeOut.NRGBAAt(w/2-1, y).R; got != 0 {
			t.Fatalf("left of edge (%d,%d) blurred to %d", w/2-1, y, got)
		}
		if got := edgeOut.NRGBAAt(w/2, y).R; got != 255 {
			t.Fatalf("right of edge (%d,%d) blurred to %d", w/2, y, got)
		}
	}
}

func TestTexMedianThresholdDespeckle(t *testing.T) {
	// Subtle +-5 checkerboard texture detail with 2 bright fireflies.
	const w, h = 20, 20
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(100)
			if (x+y)%2 == 0 {
				v = 105
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	fireflies := [][2]int{{5, 6}, {14, 13}}
	for _, p := range fireflies {
		src.SetNRGBA(p[0], p[1], color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}

	opts := DefaultTexMedianOptions()
	opts.Radius = 1
	opts.Threshold = 0.2

	out, rep, err := TexMedian(src, opts)
	if err != nil {
		t.Fatalf("TexMedian threshold: %v", err)
	}
	if rep.ModifiedPixels != len(fireflies) {
		t.Fatalf("expected only %d firefly pixels modified, got %d", len(fireflies), rep.ModifiedPixels)
	}
	for _, p := range fireflies {
		c := out.NRGBAAt(p[0], p[1])
		if c.R > 110 {
			t.Fatalf("firefly at %v not removed: got %+v", p, c)
		}
	}
	// Verify every non-firefly pixel retained its exact +-5 subtle texture detail.
	for y := range h {
		for x := range w {
			isFirefly := false
			for _, p := range fireflies {
				if p[0] == x && p[1] == y {
					isFirefly = true
				}
			}
			if isFirefly {
				continue
			}
			if got, want := out.NRGBAAt(x, y), src.NRGBAAt(x, y); got != want {
				t.Fatalf("subtle detail at (%d,%d) changed from %+v to %+v", x, y, want, got)
			}
		}
	}
}

func TestTexMedianPercentileErosionAndDilation(t *testing.T) {
	// 11x11 dark background with a single bright pixel at center (5, 5)
	// and a single dark hole in a bright patch.
	const w, h = 11, 11
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 40, G: 40, B: 40, A: 255})
		}
	}
	src.SetNRGBA(5, 5, color.NRGBA{R: 220, G: 220, B: 220, A: 255})

	// Percentile=1.0 (dilation / max) should expand (5,5) to the full 3x3 block [4..6, 4..6].
	dilOpts := DefaultTexMedianOptions()
	dilOpts.Radius = 1
	dilOpts.Percentile = 1.0
	dilOut, _, err := TexMedian(src, dilOpts)
	if err != nil {
		t.Fatalf("TexMedian dilation: %v", err)
	}
	for y := range h {
		for x := range w {
			want := uint8(40)
			if x >= 4 && x <= 6 && y >= 4 && y <= 6 {
				want = 220
			}
			if got := dilOut.NRGBAAt(x, y).R; got != want {
				t.Fatalf("dilation (%d,%d) = %d, want %d", x, y, got, want)
			}
		}
	}

	// Percentile=0.0 (erosion / min) on the dilated 3x3 block should shrink it back to just (5,5).
	eroOpts := DefaultTexMedianOptions()
	eroOpts.Radius = 1
	eroOpts.Percentile = 0.0
	eroOut, _, err := TexMedian(dilOut, eroOpts)
	if err != nil {
		t.Fatalf("TexMedian erosion: %v", err)
	}
	for y := range h {
		for x := range w {
			want := uint8(40)
			if x == 5 && y == 5 {
				want = 220
			}
			if got := eroOut.NRGBAAt(x, y).R; got != want {
				t.Fatalf("erosion (%d,%d) = %d, want %d", x, y, got, want)
			}
		}
	}
}

func TestTexMedianWrapVsClamp(t *testing.T) {
	// Left column is 200, rest is 20. With Percentile=1.0 (dilation) and Radius=1:
	// Pixel at right border (w-1, y) sees column 0 when Wrap=true (becomes 200),
	// and stays 20 when Wrap=false (clamped to w-1).
	const w, h = 8, 8
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(20)
			if x == 0 {
				v = 200
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	wrapOpts := DefaultTexMedianOptions()
	wrapOpts.Radius = 1
	wrapOpts.Percentile = 1.0
	wrapOpts.Wrap = true
	wrapOut, _, err := TexMedian(src, wrapOpts)
	if err != nil {
		t.Fatalf("TexMedian wrap: %v", err)
	}
	if got := wrapOut.NRGBAAt(w-1, 3).R; got != 200 {
		t.Fatalf("Wrap=true right border got %d, want 200", got)
	}

	clampOpts := wrapOpts
	clampOpts.Wrap = false
	clampOut, _, err := TexMedian(src, clampOpts)
	if err != nil {
		t.Fatalf("TexMedian clamp: %v", err)
	}
	if got := clampOut.NRGBAAt(w-1, 3).R; got != 20 {
		t.Fatalf("Wrap=false right border got %d, want 20", got)
	}
}

func TestTexMedianMixAndAlpha(t *testing.T) {
	const w, h = 9, 9
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 100, G: 100, B: 100, A: 200})
		}
	}
	src.SetNRGBA(4, 4, color.NRGBA{R: 200, G: 200, B: 200, A: 40})

	// Mix=0.5, FilterAlpha=false: RGB blended halfway (150), alpha preserved (40).
	opts := DefaultTexMedianOptions()
	opts.Mix = 0.5
	opts.FilterAlpha = false
	out, rep, err := TexMedian(src, opts)
	if err != nil {
		t.Fatalf("TexMedian mix: %v", err)
	}
	c := out.NRGBAAt(4, 4)
	if c.R != 150 || c.G != 150 || c.B != 150 || c.A != 40 {
		t.Fatalf("Mix=0.5 FilterAlpha=false got %+v, want (150,150,150,40)", c)
	}
	if rep.MaxDelta != 50 {
		t.Fatalf("expected MaxDelta=50, got %d", rep.MaxDelta)
	}

	// FilterAlpha=true, Mix=1.0: alpha spike is also median-filtered to 200.
	alphaOpts := DefaultTexMedianOptions()
	alphaOpts.FilterAlpha = true
	alphaOut, _, err := TexMedian(src, alphaOpts)
	if err != nil {
		t.Fatalf("TexMedian filter-alpha: %v", err)
	}
	if got := alphaOut.NRGBAAt(4, 4).A; got != 200 {
		t.Fatalf("FilterAlpha=true got A=%d, want 200", got)
	}
}

func TestTexMedianSlidingHistogramMatchesReference(t *testing.T) {
	// Verify the sliding 256-bin histogram matches a naive sorted-slice rank filter
	// across a non-trivial multi-channel pattern with Radius=3 and Percentile=0.35.
	const w, h = 17, 13
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x*37 + y*73 + x*y*11) % 256)
			g := uint8((x*53 + y*29 + 17) % 256)
			b := uint8((x*19 + y*97 + 131) % 256)
			a := uint8((x*41 + y*61 + 7) % 256)
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}

	opts := DefaultTexMedianOptions()
	opts.Radius = 3
	opts.Percentile = 0.35
	opts.Wrap = true
	opts.FilterAlpha = true

	got, _, err := TexMedian(src, opts)
	if err != nil {
		t.Fatalf("TexMedian reference check: %v", err)
	}

	side := 2*opts.Radius + 1
	rank := int(math.Round(opts.Percentile * float64(side*side-1)))
	bufR := make([]uint8, side*side)
	bufG := make([]uint8, side*side)
	bufB := make([]uint8, side*side)
	bufA := make([]uint8, side*side)

	for y := range h {
		for x := range w {
			k := 0
			for dy := -opts.Radius; dy <= opts.Radius; dy++ {
				sy := tmedCoord(y+dy, h, true)
				for dx := -opts.Radius; dx <= opts.Radius; dx++ {
					sx := tmedCoord(x+dx, w, true)
					c := src.NRGBAAt(sx, sy)
					bufR[k] = c.R
					bufG[k] = c.G
					bufB[k] = c.B
					bufA[k] = c.A
					k++
				}
			}
			slices.Sort(bufR)
			slices.Sort(bufG)
			slices.Sort(bufB)
			slices.Sort(bufA)
			want := color.NRGBA{R: bufR[rank], G: bufG[rank], B: bufB[rank], A: bufA[rank]}
			if actual := got.NRGBAAt(x, y); actual != want {
				t.Fatalf("pixel (%d,%d) got %+v, want %+v", x, y, actual, want)
			}
		}
	}
}

func TestTexMedianDeterminismAndFileRoundTrip(t *testing.T) {
	const w, h = 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*17 + y*31) % 256),
				G: uint8((x*43 + y*13) % 256),
				B: uint8((x*23 + y*59) % 256),
				A: 255,
			})
		}
	}
	opts := DefaultTexMedianOptions()
	opts.Radius = 2
	opts.Threshold = 0.05

	out1, rep1, err := TexMedian(src, opts)
	if err != nil {
		t.Fatalf("TexMedian run 1: %v", err)
	}
	out2, rep2, err := TexMedian(src, opts)
	if err != nil {
		t.Fatalf("TexMedian run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("TexMedian is not deterministic")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "sub", "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	fileRep, err := TexMedianFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexMedianFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath || fileRep.ModifiedPixels != rep1.ModifiedPixels || fileRep.MaxDelta != rep1.MaxDelta {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}
	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if !bytes.Equal(mediatexpack.InternalToNRGBA(decoded).Pix, out1.Pix) {
		t.Fatalf("file round-trip pixels differ from in-memory output")
	}
}

func TestTexMedianInvalidOptions(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))

	if _, _, err := TexMedian(nil, DefaultTexMedianOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexMedian(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexMedianOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badCases := []TexMedianOptions{
		{Radius: 0, Percentile: 0.5, Mix: 1},
		{Radius: 17, Percentile: 0.5, Mix: 1},
		{Radius: 1, Percentile: -0.1, Mix: 1},
		{Radius: 1, Percentile: 1.1, Mix: 1},
		{Radius: 1, Percentile: math.NaN(), Mix: 1},
		{Radius: 1, Percentile: 0.5, Threshold: -0.1, Mix: 1},
		{Radius: 1, Percentile: 0.5, Threshold: 1.2, Mix: 1},
		{Radius: 1, Percentile: 0.5, Mix: -0.1},
		{Radius: 1, Percentile: 0.5, Mix: 1.5},
	}
	for i, opts := range badCases {
		if _, _, err := TexMedian(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	if _, err := TexMedianFile("", filepath.Join(dir, "out.png"), DefaultTexMedianOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexMedianFile(inPath, "", DefaultTexMedianOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexMedianFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexMedianOptions()); err == nil {
		t.Fatalf("expected error for non-png extension")
	}
}
