package mediatexpack

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	tbltDefaultRadius     = 3
	tbltDefaultSigmaSpace = 2.0
	tbltDefaultSigmaColor = 0.15
	tbltDefaultIterations = 1
	tbltMinRadius         = 1
	tbltMaxRadius         = 12
	tbltMinIterations     = 1
	tbltMaxIterations     = 8
)

// TexBilateralOptions configures BilateralTex and BilateralTexFile.
// Use DefaultTexBilateralOptions when overriding non-zero defaults to false
// (such as Tileable: false or PreserveAlpha: false); a bare zero-value
// TexBilateralOptions{} applies all defaults (Radius=3, SigmaSpace=2.0,
// SigmaColor=0.15, Iterations=1, Tileable=true, PreserveAlpha=true).
type TexBilateralOptions struct {
	Radius           int
	RadiusSet        bool
	SigmaSpace       float64
	SigmaSpaceSet    bool
	SigmaColor       float64
	SigmaColorSet    bool
	Iterations       int
	IterationsSet    bool
	Tileable         bool
	TileableSet      bool
	PreserveAlpha    bool
	PreserveAlphaSet bool
}

// DefaultTexBilateralOptions returns bilateral filter options with all defaults explicitly set.
func DefaultTexBilateralOptions() TexBilateralOptions {
	return TexBilateralOptions{
		Radius:           tbltDefaultRadius,
		RadiusSet:        true,
		SigmaSpace:       tbltDefaultSigmaSpace,
		SigmaSpaceSet:    true,
		SigmaColor:       tbltDefaultSigmaColor,
		SigmaColorSet:    true,
		Iterations:       tbltDefaultIterations,
		IterationsSet:    true,
		Tileable:         true,
		TileableSet:      true,
		PreserveAlpha:    true,
		PreserveAlphaSet: true,
	}
}

// TexBilateralReport summarizes a completed edge-preserving bilateral filter pass.
type TexBilateralReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Radius         int     `json:"radius"`
	SigmaSpace     float64 `json:"sigmaSpace"`
	SigmaColor     float64 `json:"sigmaColor"`
	Iterations     int     `json:"iterations"`
	Tileable       bool    `json:"tileable"`
	PreserveAlpha  bool    `json:"preserveAlpha"`
	MeanDelta      float64 `json:"meanDelta"`
	NoiseVarBefore float64 `json:"noiseVarBefore"`
	NoiseVarAfter  float64 `json:"noiseVarAfter"`
}

type tbltResolved struct {
	radius        int
	sigmaSpace    float64
	sigmaColor    float64
	iterations    int
	tileable      bool
	preserveAlpha bool
}

// BilateralTex applies a deterministic edge-preserving 2D bilateral filter to
// src, smoothing noise and painterly brush regions while keeping sharp borders
// intact.
func BilateralTex(src image.Image, opts TexBilateralOptions) (*image.NRGBA, TexBilateralReport, error) {
	if src == nil {
		return nil, TexBilateralReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexBilateralReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tbltResolveOptions(opts)
	if err != nil {
		return nil, TexBilateralReport{}, err
	}

	n := w * h
	curR := make([]float64, n)
	curG := make([]float64, n)
	curB := make([]float64, n)
	lumaBefore := make([]float64, n)
	var curA, nextA []float64
	if !cfg.preserveAlpha {
		curA = make([]float64, n)
		nextA = make([]float64, n)
	}

	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			idx := row + x
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			curR[idx] = r
			curG[idx] = g
			curB[idx] = b
			lumaBefore[idx] = tbltLuma(r, g, b)
			if !cfg.preserveAlpha {
				curA[idx] = float64(in.Pix[po+3]) / 255.0
			}
		}
	}

	nextR := make([]float64, n)
	nextG := make([]float64, n)
	nextB := make([]float64, n)

	radius := cfg.radius
	side := 2*radius + 1
	spatial := tbltSpatialKernel(radius, cfg.sigmaSpace)
	xTab := tbltCoordTable(w, radius, cfg.tileable)
	yTab := tbltCoordTable(h, radius, cfg.tileable)
	invTwoSigmaColorSq := 1.0 / (2.0 * cfg.sigmaColor * cfg.sigmaColor)

	for range cfg.iterations {
		for y := range h {
			row := y * w
			yBase := y + radius
			for x := range w {
				idx := row + x
				xBase := x + radius
				cr := curR[idx]
				cg := curG[idx]
				cb := curB[idx]

				sumR := 0.0
				sumG := 0.0
				sumB := 0.0
				sumW := 0.0

				if cfg.preserveAlpha {
					for dy := -radius; dy <= radius; dy++ {
						nyRow := yTab[yBase+dy] * w
						kRow := (dy + radius) * side
						for dx := -radius; dx <= radius; dx++ {
							nIdx := nyRow + xTab[xBase+dx]
							nr := curR[nIdx]
							ng := curG[nIdx]
							nb := curB[nIdx]

							dr := nr - cr
							dg := ng - cg
							db := nb - cb
							colorDistSq := dr*dr + dg*dg + db*db

							weight := spatial[kRow+dx+radius] * math.Exp(-colorDistSq*invTwoSigmaColorSq)
							sumW += weight
							sumR += weight * nr
							sumG += weight * ng
							sumB += weight * nb
						}
					}
					invW := 1.0 / sumW
					nextR[idx] = sumR * invW
					nextG[idx] = sumG * invW
					nextB[idx] = sumB * invW
				} else {
					ca := curA[idx]
					sumA := 0.0
					for dy := -radius; dy <= radius; dy++ {
						nyRow := yTab[yBase+dy] * w
						kRow := (dy + radius) * side
						for dx := -radius; dx <= radius; dx++ {
							nIdx := nyRow + xTab[xBase+dx]
							nr := curR[nIdx]
							ng := curG[nIdx]
							nb := curB[nIdx]
							na := curA[nIdx]

							dr := nr - cr
							dg := ng - cg
							db := nb - cb
							da := na - ca
							colorDistSq := dr*dr + dg*dg + db*db + da*da

							weight := spatial[kRow+dx+radius] * math.Exp(-colorDistSq*invTwoSigmaColorSq)
							sumW += weight
							sumR += weight * nr
							sumG += weight * ng
							sumB += weight * nb
							sumA += weight * na
						}
					}
					invW := 1.0 / sumW
					nextR[idx] = sumR * invW
					nextG[idx] = sumG * invW
					nextB[idx] = sumB * invW
					nextA[idx] = sumA * invW
				}
			}
		}

		curR, nextR = nextR, curR
		curG, nextG = nextG, curG
		curB, nextB = nextB, curB
		if !cfg.preserveAlpha {
			curA, nextA = nextA, curA
		}
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	lumaAfter := make([]float64, n)
	sumDelta := 0.0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			idx := row + x
			sOff := sRow + x*4
			dOff := dRow + x*4

			qr := QuantizeU8(Clamp01(curR[idx]))
			qg := QuantizeU8(Clamp01(curG[idx]))
			qb := QuantizeU8(Clamp01(curB[idx]))
			out.Pix[dOff+0] = qr
			out.Pix[dOff+1] = qg
			out.Pix[dOff+2] = qb
			if cfg.preserveAlpha {
				out.Pix[dOff+3] = in.Pix[sOff+3]
			} else {
				out.Pix[dOff+3] = QuantizeU8(Clamp01(curA[idx]))
			}

			rOut := float64(qr) / 255.0
			gOut := float64(qg) / 255.0
			bOut := float64(qb) / 255.0
			lumaAfter[idx] = tbltLuma(rOut, gOut, bOut)

			rIn := float64(in.Pix[sOff+0]) / 255.0
			gIn := float64(in.Pix[sOff+1]) / 255.0
			bIn := float64(in.Pix[sOff+2]) / 255.0
			sumDelta += (math.Abs(rOut-rIn) + math.Abs(gOut-gIn) + math.Abs(bOut-bIn)) / 3.0
		}
	}

	noiseBefore, noiseAfter := tbltSmoothRegionVariance(lumaBefore, lumaAfter, w, h, cfg.sigmaColor, cfg.tileable)

	report := TexBilateralReport{
		Width:          w,
		Height:         h,
		Radius:         cfg.radius,
		SigmaSpace:     cfg.sigmaSpace,
		SigmaColor:     cfg.sigmaColor,
		Iterations:     cfg.iterations,
		Tileable:       cfg.tileable,
		PreserveAlpha:  cfg.preserveAlpha,
		MeanDelta:      tbltRound6(sumDelta / float64(n)),
		NoiseVarBefore: tbltRound6(noiseBefore),
		NoiseVarAfter:  tbltRound6(noiseAfter),
	}
	return out, report, nil
}

// BilateralTexFile reads an input image from inPath, applies BilateralTex, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func BilateralTexFile(inPath, outPath string, opts TexBilateralOptions) (TexBilateralReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexBilateralReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexBilateralReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tbltResolveOptions(opts); err != nil {
		return TexBilateralReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexBilateralReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexBilateralReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexBilateralReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := BilateralTex(src, opts)
	if err != nil {
		return TexBilateralReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexBilateralReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexBilateralReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tbltResolveOptions(opts TexBilateralOptions) (tbltResolved, error) {
	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = tbltDefaultRadius
	}
	if radius < tbltMinRadius || radius > tbltMaxRadius {
		return tbltResolved{}, fmt.Errorf("media: radius must be between %d and %d, got %d", tbltMinRadius, tbltMaxRadius, radius)
	}

	sigmaSpace := opts.SigmaSpace
	if !opts.SigmaSpaceSet && sigmaSpace == 0 {
		sigmaSpace = tbltDefaultSigmaSpace
	}
	if math.IsNaN(sigmaSpace) || math.IsInf(sigmaSpace, 0) || sigmaSpace <= 0 {
		return tbltResolved{}, fmt.Errorf("media: sigma-space must be greater than 0, got %v", sigmaSpace)
	}

	sigmaColor := opts.SigmaColor
	if !opts.SigmaColorSet && sigmaColor == 0 {
		sigmaColor = tbltDefaultSigmaColor
	}
	if math.IsNaN(sigmaColor) || math.IsInf(sigmaColor, 0) || sigmaColor <= 0 || sigmaColor > 1.0 {
		return tbltResolved{}, fmt.Errorf("media: sigma-color must be in (0, 1], got %v", sigmaColor)
	}

	iterations := opts.Iterations
	if !opts.IterationsSet && iterations == 0 {
		iterations = tbltDefaultIterations
	}
	if iterations < tbltMinIterations || iterations > tbltMaxIterations {
		return tbltResolved{}, fmt.Errorf("media: iterations must be between %d and %d, got %d", tbltMinIterations, tbltMaxIterations, iterations)
	}

	tileable := opts.Tileable
	if !opts.TileableSet {
		tileable = true
	}

	preserveAlpha := opts.PreserveAlpha
	if !opts.PreserveAlphaSet {
		preserveAlpha = true
	}

	return tbltResolved{
		radius:        radius,
		sigmaSpace:    sigmaSpace,
		sigmaColor:    sigmaColor,
		iterations:    iterations,
		tileable:      tileable,
		preserveAlpha: preserveAlpha,
	}, nil
}

func tbltSpatialKernel(radius int, sigmaSpace float64) []float64 {
	side := 2*radius + 1
	kernel := make([]float64, side*side)
	invTwoSigmaSq := 1.0 / (2.0 * sigmaSpace * sigmaSpace)
	for dy := -radius; dy <= radius; dy++ {
		kRow := (dy + radius) * side
		for dx := -radius; dx <= radius; dx++ {
			distSq := float64(dx*dx + dy*dy)
			kernel[kRow+dx+radius] = math.Exp(-distSq * invTwoSigmaSq)
		}
	}
	return kernel
}

func tbltCoordTable(n, radius int, tileable bool) []int {
	tab := make([]int, n+2*radius)
	for i := range tab {
		tab[i] = tbltCoord(i-radius, n, tileable)
	}
	return tab
}

func tbltCoord(i, n int, tileable bool) int {
	if tileable {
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

func tbltLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

// tbltSmoothRegionVariance measures average 3x3 local luminance variance before
// and after filtering over the same smooth-region pixel mask derived from the
// input image (excluding high-contrast edges). If every pixel lies on a sharp
// edge, it falls back to averaging across all pixels.
func tbltSmoothRegionVariance(before, after []float64, w, h int, sigmaColor float64, tileable bool) (float64, float64) {
	edgeThresh := math.Min(0.5, math.Max(0.25, 2.0*sigmaColor))
	sumSmoothBefore, sumSmoothAfter := 0.0, 0.0
	smoothCount := 0
	sumAllBefore, sumAllAfter := 0.0, 0.0

	for y := range h {
		ym := tbltCoord(y-1, h, tileable) * w
		y0 := y * w
		yp := tbltCoord(y+1, h, tileable) * w
		for x := range w {
			xm := tbltCoord(x-1, w, tileable)
			xp := tbltCoord(x+1, w, tileable)

			vb, rangeB := tbltPatch3x3Stats(before, ym, y0, yp, xm, x, xp)
			va, _ := tbltPatch3x3Stats(after, ym, y0, yp, xm, x, xp)

			sumAllBefore += vb
			sumAllAfter += va
			if rangeB <= edgeThresh {
				sumSmoothBefore += vb
				sumSmoothAfter += va
				smoothCount++
			}
		}
	}

	if smoothCount > 0 {
		inv := 1.0 / float64(smoothCount)
		return sumSmoothBefore * inv, sumSmoothAfter * inv
	}
	inv := 1.0 / float64(w*h)
	return sumAllBefore * inv, sumAllAfter * inv
}

func tbltPatch3x3Stats(luma []float64, ym, y0, yp, xm, x, xp int) (variance, spread float64) {
	v0 := luma[ym+xm]
	v1 := luma[ym+x]
	v2 := luma[ym+xp]
	v3 := luma[y0+xm]
	v4 := luma[y0+x]
	v5 := luma[y0+xp]
	v6 := luma[yp+xm]
	v7 := luma[yp+x]
	v8 := luma[yp+xp]

	sum := v0 + v1 + v2 + v3 + v4 + v5 + v6 + v7 + v8
	sumSq := v0*v0 + v1*v1 + v2*v2 + v3*v3 + v4*v4 + v5*v5 + v6*v6 + v7*v7 + v8*v8
	mean := sum / 9.0
	v := sumSq/9.0 - mean*mean
	if v < 0 {
		v = 0
	}

	minV := v0
	maxV := v0
	for _, s := range [...]float64{v1, v2, v3, v4, v5, v6, v7, v8} {
		if s < minV {
			minV = s
		}
		if s > maxV {
			maxV = s
		}
	}
	return v, maxV - minV
}

func tbltRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
