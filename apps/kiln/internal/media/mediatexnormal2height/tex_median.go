package mediatexnormal2height

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

const (
	tmedDefaultRadius     = 1
	tmedMinRadius         = 1
	tmedMaxRadius         = 16
	tmedDefaultPercentile = 0.5
	tmedDefaultThreshold  = 0.0
	tmedDefaultMix        = 1.0
)

// TexMedianOptions configures TexMedian and TexMedianFile.
// Start from DefaultTexMedianOptions when overriding individual fields.
type TexMedianOptions struct {
	Radius      int
	Percentile  float64
	Threshold   float64
	Mix         float64
	Wrap        bool
	FilterAlpha bool
}

// DefaultTexMedianOptions returns 2D median/rank filter options with defaults set.
func DefaultTexMedianOptions() TexMedianOptions {
	return TexMedianOptions{
		Radius:      tmedDefaultRadius,
		Percentile:  tmedDefaultPercentile,
		Threshold:   tmedDefaultThreshold,
		Mix:         tmedDefaultMix,
		Wrap:        true,
		FilterAlpha: false,
	}
}

// TexMedianReport summarizes a completed edge-preserving 2D median/rank filter pass.
type TexMedianReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Radius         int     `json:"radius"`
	Percentile     float64 `json:"percentile"`
	Threshold      float64 `json:"threshold"`
	Mix            float64 `json:"mix"`
	Wrap           bool    `json:"wrap"`
	FilterAlpha    bool    `json:"filterAlpha"`
	ModifiedPixels int     `json:"modifiedPixels"`
	MaxDelta       int     `json:"maxDelta"`
}

type tmedResolved struct {
	radius      int
	percentile  float64
	threshold   float64
	mix         float64
	wrap        bool
	filterAlpha bool
}

// TexMedian applies a deterministic edge-preserving 2D median/rank filter to
// img using a fast 256-bin sliding histogram per channel. Setting Threshold > 0
// enables Cycles despeckle mode, replacing only pixels whose RGB difference
// from the neighborhood rank exceeds Threshold.
func TexMedian(img image.Image, opts TexMedianOptions) (*image.NRGBA, TexMedianReport, error) {
	if img == nil {
		return nil, TexMedianReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexMedianReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tmedResolveOptions(opts)
	if err != nil {
		return nil, TexMedianReport{}, err
	}

	r := cfg.radius
	side := 2*r + 1
	windowSize := side * side
	rank := int(math.Round(cfg.percentile * float64(windowSize-1)))
	if rank < 0 {
		rank = 0
	} else if rank >= windowSize {
		rank = windowSize - 1
	}

	xTab := tmedCoordTable(w, r, cfg.wrap)
	yTab := tmedCoordTable(h, r, cfg.wrap)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	modifiedPixels := 0
	maxDelta := 0

	var histR, histG, histB, histA [256]int
	inPix := in.Pix
	inStride := in.Stride
	outPix := out.Pix
	outStride := out.Stride

	for y := range h {
		histR = [256]int{}
		histG = [256]int{}
		histB = [256]int{}
		if cfg.filterAlpha {
			histA = [256]int{}
		}

		// Initialize the (2r+1)x(2r+1) sliding histograms at x = 0.
		for dy := range side {
			rowOff := yTab[y+dy] * inStride
			for dx := range side {
				po := rowOff + xTab[dx]*4
				histR[inPix[po+0]]++
				histG[inPix[po+1]]++
				histB[inPix[po+2]]++
				if cfg.filterAlpha {
					histA[inPix[po+3]]++
				}
			}
		}

		inRowOff := y * inStride
		outRowOff := y * outStride

		for x := range w {
			if x > 0 {
				// Slide window right by 1 pixel: remove leaving column, add entering column.
				oldCol := xTab[x-1] * 4
				newCol := xTab[x+side-1] * 4
				for dy := range side {
					rowOff := yTab[y+dy] * inStride
					poOld := rowOff + oldCol
					poNew := rowOff + newCol
					histR[inPix[poOld+0]]--
					histG[inPix[poOld+1]]--
					histB[inPix[poOld+2]]--
					histR[inPix[poNew+0]]++
					histG[inPix[poNew+1]]++
					histB[inPix[poNew+2]]++
					if cfg.filterAlpha {
						histA[inPix[poOld+3]]--
						histA[inPix[poNew+3]]++
					}
				}
			}

			sOff := inRowOff + x*4
			dOff := outRowOff + x*4

			origR := inPix[sOff+0]
			origG := inPix[sOff+1]
			origB := inPix[sOff+2]
			origA := inPix[sOff+3]

			medR := tmedSelectRank(&histR, rank)
			medG := tmedSelectRank(&histG, rank)
			medB := tmedSelectRank(&histB, rank)
			medA := origA
			if cfg.filterAlpha {
				medA = tmedSelectRank(&histA, rank)
			}

			apply := true
			if cfg.threshold > 0 {
				diff := tmedMaxRGBDiff(origR, origG, origB, medR, medG, medB)
				if diff <= cfg.threshold {
					apply = false
				}
			}

			var outR, outG, outB, outA uint8
			if !apply || cfg.mix == 0 {
				outR, outG, outB, outA = origR, origG, origB, origA
			} else if cfg.mix == 1 {
				outR, outG, outB, outA = medR, medG, medB, medA
			} else {
				outR = tmedLerpU8(origR, medR, cfg.mix)
				outG = tmedLerpU8(origG, medG, cfg.mix)
				outB = tmedLerpU8(origB, medB, cfg.mix)
				if cfg.filterAlpha {
					outA = tmedLerpU8(origA, medA, cfg.mix)
				} else {
					outA = origA
				}
			}

			outPix[dOff+0] = outR
			outPix[dOff+1] = outG
			outPix[dOff+2] = outB
			outPix[dOff+3] = outA

			delta := tmedPixelMaxDelta(origR, origG, origB, origA, outR, outG, outB, outA)
			if delta >= 1 {
				modifiedPixels++
				if delta > maxDelta {
					maxDelta = delta
				}
			}
		}
	}

	report := TexMedianReport{
		Width:          w,
		Height:         h,
		Radius:         cfg.radius,
		Percentile:     cfg.percentile,
		Threshold:      cfg.threshold,
		Mix:            cfg.mix,
		Wrap:           cfg.wrap,
		FilterAlpha:    cfg.filterAlpha,
		ModifiedPixels: modifiedPixels,
		MaxDelta:       maxDelta,
	}
	return out, report, nil
}

// TexMedianFile reads an input image from inPath, applies TexMedian, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func TexMedianFile(inPath, outPath string, opts TexMedianOptions) (TexMedianReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexMedianReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexMedianReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tmedResolveOptions(opts); err != nil {
		return TexMedianReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexMedianReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexMedianReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexMedianReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexMedian(src, opts)
	if err != nil {
		return TexMedianReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexMedianReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexMedianReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tmedResolveOptions(opts TexMedianOptions) (tmedResolved, error) {
	if opts.Radius < tmedMinRadius || opts.Radius > tmedMaxRadius {
		return tmedResolved{}, fmt.Errorf("media: radius must be between %d and %d, got %d", tmedMinRadius, tmedMaxRadius, opts.Radius)
	}
	if !tmedFiniteInRange(opts.Percentile, 0, 1) {
		return tmedResolved{}, fmt.Errorf("media: percentile must be in [0, 1], got %v", opts.Percentile)
	}
	if !tmedFiniteInRange(opts.Threshold, 0, 1) {
		return tmedResolved{}, fmt.Errorf("media: threshold must be in [0, 1], got %v", opts.Threshold)
	}
	if !tmedFiniteInRange(opts.Mix, 0, 1) {
		return tmedResolved{}, fmt.Errorf("media: mix must be in [0, 1], got %v", opts.Mix)
	}
	return tmedResolved{
		radius:      opts.Radius,
		percentile:  opts.Percentile,
		threshold:   opts.Threshold,
		mix:         opts.Mix,
		wrap:        opts.Wrap,
		filterAlpha: opts.FilterAlpha,
	}, nil
}

func tmedFiniteInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

func tmedCoordTable(n, radius int, wrap bool) []int {
	tab := make([]int, n+2*radius)
	for i := range tab {
		tab[i] = tmedCoord(i-radius, n, wrap)
	}
	return tab
}

func tmedCoord(i, n int, wrap bool) int {
	if wrap {
		r := i % n
		if r < 0 {
			r += n
		}
		return r
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func tmedSelectRank(hist *[256]int, rank int) uint8 {
	acc := 0
	for v := range 256 {
		acc += hist[v]
		if acc > rank {
			return uint8(v)
		}
	}
	return 255
}

func tmedMaxRGBDiff(r0, g0, b0, r1, g1, b1 uint8) float64 {
	dr := tmedAbsDiff(r0, r1)
	dg := tmedAbsDiff(g0, g1)
	db := tmedAbsDiff(b0, b1)
	m := dr
	if dg > m {
		m = dg
	}
	if db > m {
		m = db
	}
	return float64(m) / 255.0
}

func tmedPixelMaxDelta(r0, g0, b0, a0, r1, g1, b1, a1 uint8) int {
	m := tmedAbsDiff(r0, r1)
	if d := tmedAbsDiff(g0, g1); d > m {
		m = d
	}
	if d := tmedAbsDiff(b0, b1); d > m {
		m = d
	}
	if d := tmedAbsDiff(a0, a1); d > m {
		m = d
	}
	return m
}

func tmedAbsDiff(a, b uint8) int {
	if a >= b {
		return int(a - b)
	}
	return int(b - a)
}

func tmedLerpU8(a, b uint8, t float64) uint8 {
	v := math.Round(float64(a)*(1.0-t) + float64(b)*t)
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}
