package mediatexspecaa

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported sharpening modes for SharpenTex.
const (
	TexSharpenModeUnsharp   = "unsharp"
	TexSharpenModeHighPass  = "highpass"
	TexSharpenModeLaplacian = "laplacian"
)

const (
	tshpDefaultRadius    = 2
	tshpMinRadius        = 1
	tshpMaxRadius        = 32
	tshpDefaultAmount    = 1.0
	tshpDefaultThreshold = 0.0
)

// TexSharpenOptions configures SharpenTex and SharpenTexFile.
// Use DefaultTexSharpenOptions when overriding non-zero defaults to zero or false
// (such as Amount: 0 or Tileable: false); a bare zero-value TexSharpenOptions{}
// applies all defaults (Mode="unsharp", Radius=2, Amount=1.0, Threshold=0.0,
// LumaOnly=false, Tileable=true).
type TexSharpenOptions struct {
	Mode         string
	Radius       int
	RadiusSet    bool
	Amount       float64
	AmountSet    bool
	Threshold    float64
	ThresholdSet bool
	LumaOnly     bool
	Tileable     bool
	TileableSet  bool
}

// DefaultTexSharpenOptions returns sharpening options with all defaults explicitly set.
func DefaultTexSharpenOptions() TexSharpenOptions {
	return TexSharpenOptions{
		Mode:         TexSharpenModeUnsharp,
		Radius:       tshpDefaultRadius,
		RadiusSet:    true,
		Amount:       tshpDefaultAmount,
		AmountSet:    true,
		Threshold:    tshpDefaultThreshold,
		ThresholdSet: true,
		LumaOnly:     false,
		Tileable:     true,
		TileableSet:  true,
	}
}

// TexSharpenReport summarizes a completed texture sharpening or high-pass pass.
type TexSharpenReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Mode           string  `json:"mode"`
	Radius         int     `json:"radius"`
	Amount         float64 `json:"amount"`
	Threshold      float64 `json:"threshold"`
	LumaOnly       bool    `json:"lumaOnly"`
	Tileable       bool    `json:"tileable"`
	MeanEdgeBefore float64 `json:"meanEdgeBefore"`
	MeanEdgeAfter  float64 `json:"meanEdgeAfter"`
}

type tshpResolved struct {
	mode      string
	radius    int
	amount    float64
	threshold float64
	lumaOnly  bool
	tileable  bool
}

// SharpenTex applies deterministic Gaussian unsharp masking, neutral-gray
// high-pass detail extraction, or 3x3 8-neighbor Laplacian sharpening to src
// while preserving the input alpha channel.
func SharpenTex(src image.Image, opts TexSharpenOptions) (*image.NRGBA, TexSharpenReport, error) {
	if src == nil {
		return nil, TexSharpenReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexSharpenReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tshpResolveOptions(opts)
	if err != nil {
		return nil, TexSharpenReport{}, err
	}

	n := w * h
	inR := make([]float64, n)
	inG := make([]float64, n)
	inB := make([]float64, n)
	inLuma := make([]float64, n)
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			idx := row + x
			inR[idx] = r
			inG[idx] = g
			inB[idx] = b
			inLuma[idx] = tshpLuma(r, g, b)
		}
	}

	meanEdgeBefore := tshpMeanEdgeEnergy(inLuma, w, h, cfg.tileable)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	if cfg.lumaOnly {
		refLuma := tshpReferenceChannel(inLuma, w, h, cfg)
		for y := range h {
			sRow := y * in.Stride
			dRow := y * out.Stride
			row := y * w
			for x := range w {
				idx := row + x
				diff := tshpGateDiff(inLuma[idx]-refLuma[idx], cfg.threshold)

				var outR, outG, outB float64
				if cfg.mode == TexSharpenModeHighPass {
					v := mediatexpack.Clamp01(0.5 + cfg.amount*diff)
					outR, outG, outB = v, v, v
				} else {
					y0 := inLuma[idx]
					y1 := mediatexpack.Clamp01(y0 + cfg.amount*diff)
					if y0 > 1e-6 {
						scale := y1 / y0
						outR = mediatexpack.Clamp01(inR[idx] * scale)
						outG = mediatexpack.Clamp01(inG[idx] * scale)
						outB = mediatexpack.Clamp01(inB[idx] * scale)
					} else {
						outR, outG, outB = y1, y1, y1
					}
				}

				dOff := dRow + x*4
				out.Pix[dOff+0] = mediatexpack.QuantizeU8(outR)
				out.Pix[dOff+1] = mediatexpack.QuantizeU8(outG)
				out.Pix[dOff+2] = mediatexpack.QuantizeU8(outB)
				out.Pix[dOff+3] = in.Pix[sRow+x*4+3]
			}
		}
	} else {
		refR := tshpReferenceChannel(inR, w, h, cfg)
		refG := tshpReferenceChannel(inG, w, h, cfg)
		refB := tshpReferenceChannel(inB, w, h, cfg)
		for y := range h {
			sRow := y * in.Stride
			dRow := y * out.Stride
			row := y * w
			for x := range w {
				idx := row + x
				dR := tshpGateDiff(inR[idx]-refR[idx], cfg.threshold)
				dG := tshpGateDiff(inG[idx]-refG[idx], cfg.threshold)
				dB := tshpGateDiff(inB[idx]-refB[idx], cfg.threshold)

				var outR, outG, outB float64
				if cfg.mode == TexSharpenModeHighPass {
					outR = mediatexpack.Clamp01(0.5 + cfg.amount*dR)
					outG = mediatexpack.Clamp01(0.5 + cfg.amount*dG)
					outB = mediatexpack.Clamp01(0.5 + cfg.amount*dB)
				} else {
					outR = mediatexpack.Clamp01(inR[idx] + cfg.amount*dR)
					outG = mediatexpack.Clamp01(inG[idx] + cfg.amount*dG)
					outB = mediatexpack.Clamp01(inB[idx] + cfg.amount*dB)
				}

				dOff := dRow + x*4
				out.Pix[dOff+0] = mediatexpack.QuantizeU8(outR)
				out.Pix[dOff+1] = mediatexpack.QuantizeU8(outG)
				out.Pix[dOff+2] = mediatexpack.QuantizeU8(outB)
				out.Pix[dOff+3] = in.Pix[sRow+x*4+3]
			}
		}
	}

	outLuma := make([]float64, n)
	for y := range h {
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			po := dRow + x*4
			r := float64(out.Pix[po+0]) / 255.0
			g := float64(out.Pix[po+1]) / 255.0
			b := float64(out.Pix[po+2]) / 255.0
			outLuma[row+x] = tshpLuma(r, g, b)
		}
	}
	meanEdgeAfter := tshpMeanEdgeEnergy(outLuma, w, h, cfg.tileable)

	report := TexSharpenReport{
		Width:          w,
		Height:         h,
		Mode:           cfg.mode,
		Radius:         cfg.radius,
		Amount:         cfg.amount,
		Threshold:      cfg.threshold,
		LumaOnly:       cfg.lumaOnly,
		Tileable:       cfg.tileable,
		MeanEdgeBefore: tshpRound6(meanEdgeBefore),
		MeanEdgeAfter:  tshpRound6(meanEdgeAfter),
	}
	return out, report, nil
}

// SharpenTexFile reads an input image from inPath, applies SharpenTex, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func SharpenTexFile(inPath, outPath string, opts TexSharpenOptions) (TexSharpenReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexSharpenReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexSharpenReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tshpResolveOptions(opts); err != nil {
		return TexSharpenReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexSharpenReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexSharpenReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexSharpenReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := SharpenTex(src, opts)
	if err != nil {
		return TexSharpenReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexSharpenReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexSharpenReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tshpResolveOptions(opts TexSharpenOptions) (tshpResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexSharpenModeUnsharp
	}
	switch mode {
	case TexSharpenModeUnsharp, TexSharpenModeHighPass, TexSharpenModeLaplacian:
	default:
		return tshpResolved{}, fmt.Errorf("media: mode must be %q, %q, or %q, got %q",
			TexSharpenModeUnsharp, TexSharpenModeHighPass, TexSharpenModeLaplacian, opts.Mode)
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = tshpDefaultRadius
	}
	if radius < tshpMinRadius || radius > tshpMaxRadius {
		return tshpResolved{}, fmt.Errorf("media: radius must be between %d and %d, got %d",
			tshpMinRadius, tshpMaxRadius, radius)
	}

	amount := opts.Amount
	if !opts.AmountSet && amount == 0 {
		amount = tshpDefaultAmount
	}
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 {
		return tshpResolved{}, fmt.Errorf("media: amount must be >= 0, got %v", amount)
	}

	threshold := opts.Threshold
	if !opts.ThresholdSet && threshold == 0 {
		threshold = tshpDefaultThreshold
	}
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
		return tshpResolved{}, fmt.Errorf("media: threshold must be between 0 and 1, got %v", threshold)
	}

	tileable := opts.Tileable
	if !opts.TileableSet {
		tileable = true
	}

	return tshpResolved{
		mode:      mode,
		radius:    radius,
		amount:    amount,
		threshold: threshold,
		lumaOnly:  opts.LumaOnly,
		tileable:  tileable,
	}, nil
}

func tshpReferenceChannel(ch []float64, w, h int, cfg tshpResolved) []float64 {
	if cfg.mode == TexSharpenModeLaplacian {
		return tshpNeighborAvg8(ch, w, h, cfg.tileable)
	}
	kernel := tshpGaussianKernel(cfg.radius)
	return tshpGaussianBlur(ch, w, h, cfg.radius, kernel, cfg.tileable)
}

func tshpGaussianKernel(radius int) []float64 {
	sigma := math.Max(0.8, float64(radius)*0.5)
	denom := 2.0 * sigma * sigma
	k := make([]float64, 2*radius+1)
	sum := 0.0
	for i := -radius; i <= radius; i++ {
		w := math.Exp(-float64(i*i) / denom)
		k[i+radius] = w
		sum += w
	}
	inv := 1.0 / sum
	for i := range k {
		k[i] *= inv
	}
	return k
}

func tshpGaussianBlur(src []float64, w, h, radius int, kernel []float64, tileable bool) []float64 {
	n := w * h
	horiz := make([]float64, n)
	for y := range h {
		row := y * w
		for x := range w {
			s := 0.0
			for dx := -radius; dx <= radius; dx++ {
				nx := tshpCoord(x+dx, w, tileable)
				s += src[row+nx] * kernel[dx+radius]
			}
			horiz[row+x] = s
		}
	}

	out := make([]float64, n)
	for y := range h {
		row := y * w
		for x := range w {
			s := 0.0
			for dy := -radius; dy <= radius; dy++ {
				ny := tshpCoord(y+dy, h, tileable)
				s += horiz[ny*w+x] * kernel[dy+radius]
			}
			out[row+x] = s
		}
	}
	return out
}

func tshpNeighborAvg8(src []float64, w, h int, tileable bool) []float64 {
	out := make([]float64, w*h)
	for y := range h {
		ym := tshpCoord(y-1, h, tileable) * w
		y0 := y * w
		yp := tshpCoord(y+1, h, tileable) * w
		for x := range w {
			xm := tshpCoord(x-1, w, tileable)
			xp := tshpCoord(x+1, w, tileable)
			sum := src[ym+xm] + src[ym+x] + src[ym+xp] +
				src[y0+xm] + src[y0+xp] +
				src[yp+xm] + src[yp+x] + src[yp+xp]
			out[y0+x] = sum * 0.125
		}
	}
	return out
}

func tshpMeanEdgeEnergy(luma []float64, w, h int, tileable bool) float64 {
	sum := 0.0
	for y := range h {
		ym := tshpCoord(y-1, h, tileable) * w
		y0 := y * w
		yp := tshpCoord(y+1, h, tileable) * w
		for x := range w {
			xm := tshpCoord(x-1, w, tileable)
			xp := tshpCoord(x+1, w, tileable)

			l00 := luma[ym+xm]
			l10 := luma[ym+x]
			l20 := luma[ym+xp]
			l01 := luma[y0+xm]
			l21 := luma[y0+xp]
			l02 := luma[yp+xm]
			l12 := luma[yp+x]
			l22 := luma[yp+xp]

			gx := ((l20 + 2.0*l21 + l22) - (l00 + 2.0*l01 + l02)) * 0.25
			gy := ((l00 + 2.0*l10 + l20) - (l02 + 2.0*l12 + l22)) * 0.25
			sum += math.Hypot(gx, gy)
		}
	}
	return sum / float64(w*h)
}

func tshpGateDiff(diff, threshold float64) float64 {
	if threshold > 0 && math.Abs(diff) <= threshold {
		return 0
	}
	return diff
}

func tshpLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func tshpCoord(i, n int, tileable bool) int {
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

func tshpRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
