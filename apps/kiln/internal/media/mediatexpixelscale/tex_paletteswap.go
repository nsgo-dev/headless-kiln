package mediatexpixelscale

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported modes and bounds for TexPaletteSwap and TexPaletteSwapFile.
const (
	TexPaletteSwapModeExact        = "exact"
	TexPaletteSwapModeNearest      = "nearest"
	TexPaletteSwapModePreserveLuma = "preserve-luma"

	TexPaletteSwapMaxTolerance = 1.74
)

const (
	tpswDefaultTolerance = 0.05
	tpswDefaultSoftness  = 0.0
	tpswDefaultStrength  = 1.0
)

// TexPaletteSwapPair maps one source hex color to one target hex color.
type TexPaletteSwapPair struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// TexPaletteSwapOptions configures TexPaletteSwap and TexPaletteSwapFile.
type TexPaletteSwapOptions struct {
	Pairs       []TexPaletteSwapPair
	FromPalette []string
	ToPalette   []string
	Mode        string
	Tolerance   float64
	Softness    float64
	Strength    float64
}

// DefaultTexPaletteSwapOptions returns palette-swap options with all defaults set.
func DefaultTexPaletteSwapOptions() TexPaletteSwapOptions {
	return TexPaletteSwapOptions{
		Mode:      TexPaletteSwapModeExact,
		Tolerance: tpswDefaultTolerance,
		Softness:  tpswDefaultSoftness,
		Strength:  tpswDefaultStrength,
	}
}

// TexPaletteSwapReport summarizes a completed palette swap pass.
type TexPaletteSwapReport struct {
	Input           string  `json:"input,omitempty"`
	Output          string  `json:"output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Mode            string  `json:"mode"`
	PairCount       int     `json:"pairCount"`
	SwappedPixels   int     `json:"swappedPixels"`
	TotalPixels     int     `json:"totalPixels"`
	SwappedFraction float64 `json:"swappedFraction"`
}

type tpswPairRGB struct {
	fromR, fromG, fromB float64
	fromLuma            float64
	toR, toG, toB       float64
	toLuma              float64
}

type tpswResolved struct {
	pairs     []tpswPairRGB
	mode      string
	tolerance float64
	softness  float64
	strength  float64
}

// ParseTexPaletteSwapMode validates and normalizes a palette-swap mode string.
func ParseTexPaletteSwapMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexPaletteSwapModeExact, nil
	}
	switch m {
	case TexPaletteSwapModeExact, TexPaletteSwapModeNearest, TexPaletteSwapModePreserveLuma:
		return m, nil
	default:
		return "", fmt.Errorf("media: mode must be %q, %q, or %q, got %q",
			TexPaletteSwapModeExact, TexPaletteSwapModeNearest, TexPaletteSwapModePreserveLuma, raw)
	}
}

// ParseTexPaletteSwapMap parses comma-separated "src=dst" hex color pairs.
func ParseTexPaletteSwapMap(raw string) ([]TexPaletteSwapPair, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("media: empty palette swap map")
	}
	parts := strings.Split(trimmed, ",")
	pairs := make([]TexPaletteSwapPair, 0, len(parts))
	for _, part := range parts {
		entry := strings.TrimSpace(part)
		if entry == "" {
			return nil, fmt.Errorf("media: empty pair in palette swap map %q", raw)
		}
		fromStr, toStr, ok := strings.Cut(entry, "=")
		if !ok || strings.Contains(toStr, "=") {
			return nil, fmt.Errorf("media: invalid pair %q (want #RRGGBB=#RRGGBB)", entry)
		}
		fromStr = strings.TrimSpace(fromStr)
		toStr = strings.TrimSpace(toStr)
		if _, err := tpswParseHexColor(fromStr); err != nil {
			return nil, fmt.Errorf("media: invalid source color in %q: %w", entry, err)
		}
		if _, err := tpswParseHexColor(toStr); err != nil {
			return nil, fmt.Errorf("media: invalid target color in %q: %w", entry, err)
		}
		pairs = append(pairs, TexPaletteSwapPair{From: fromStr, To: toStr})
	}
	return pairs, nil
}

// ParseTexPaletteSwapPalette parses a comma-separated list of hex colors.
func ParseTexPaletteSwapPalette(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("media: empty palette list")
	}
	parts := strings.Split(trimmed, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		tok := strings.TrimSpace(part)
		if _, err := tpswParseHexColor(tok); err != nil {
			return nil, fmt.Errorf("media: invalid palette color %q: %w", part, err)
		}
		out = append(out, tok)
	}
	return out, nil
}

// TexPaletteSwap recolors img according to opts, preserving original alpha values
// and returning an 8-bit NRGBA image and swap statistics.
func TexPaletteSwap(img image.Image, opts TexPaletteSwapOptions) (*image.NRGBA, TexPaletteSwapReport, error) {
	if img == nil {
		return nil, TexPaletteSwapReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexPaletteSwapReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tpswResolveOptions(opts)
	if err != nil {
		return nil, TexPaletteSwapReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	totalPixels := w * h
	swappedPixels := 0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4

			r8 := in.Pix[sOff+0]
			g8 := in.Pix[sOff+1]
			b8 := in.Pix[sOff+2]
			a8 := in.Pix[sOff+3]

			if a8 == 0 {
				out.Pix[dOff+0] = r8
				out.Pix[dOff+1] = g8
				out.Pix[dOff+2] = b8
				out.Pix[dOff+3] = 0
				continue
			}

			pr := float64(r8) / 255.0
			pg := float64(g8) / 255.0
			pb := float64(b8) / 255.0

			bestIdx := 0
			bestDistSq := math.MaxFloat64
			for i, pair := range cfg.pairs {
				dr := pr - pair.fromR
				dg := pg - pair.fromG
				db := pb - pair.fromB
				dSq := dr*dr + dg*dg + db*db
				if dSq < bestDistSq {
					bestDistSq = dSq
					bestIdx = i
				}
			}

			weight := 0.0
			switch cfg.mode {
			case TexPaletteSwapModeNearest:
				weight = 1.0
			case TexPaletteSwapModeExact, TexPaletteSwapModePreserveLuma:
				dist := math.Sqrt(bestDistSq)
				if dist <= cfg.tolerance {
					weight = 1.0
				} else if cfg.softness > 0 && dist < cfg.tolerance+cfg.softness {
					t := (dist - cfg.tolerance) / cfg.softness
					weight = 1.0 - t*t*(3.0-2.0*t)
				}
			}

			blend := weight * cfg.strength
			if blend <= 0 {
				out.Pix[dOff+0] = r8
				out.Pix[dOff+1] = g8
				out.Pix[dOff+2] = b8
				out.Pix[dOff+3] = a8
				continue
			}

			pair := cfg.pairs[bestIdx]
			tr, tg, tb := pair.toR, pair.toG, pair.toB
			if cfg.mode == TexPaletteSwapModePreserveLuma {
				tr, tg, tb = tpswPreserveLumaColor(pr, pg, pb, pair)
			}

			inv := 1.0 - blend
			out.Pix[dOff+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(pr*inv + tr*blend))
			out.Pix[dOff+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(pg*inv + tg*blend))
			out.Pix[dOff+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(pb*inv + tb*blend))
			out.Pix[dOff+3] = a8
			swappedPixels++
		}
	}

	report := TexPaletteSwapReport{
		Width:           w,
		Height:          h,
		Mode:            cfg.mode,
		PairCount:       len(cfg.pairs),
		SwappedPixels:   swappedPixels,
		TotalPixels:     totalPixels,
		SwappedFraction: tpswRound6(float64(swappedPixels) / float64(totalPixels)),
	}
	return out, report, nil
}

// TexPaletteSwapFile reads an input image from inPath, applies TexPaletteSwap,
// and writes the 8-bit RGBA PNG result to outPath.
func TexPaletteSwapFile(inPath, outPath string, opts TexPaletteSwapOptions) (TexPaletteSwapReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexPaletteSwapReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexPaletteSwapReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tpswResolveOptions(opts); err != nil {
		return TexPaletteSwapReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexPaletteSwapReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexPaletteSwapReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexPaletteSwapReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexPaletteSwap(src, opts)
	if err != nil {
		return TexPaletteSwapReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexPaletteSwapReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexPaletteSwapReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tpswResolveOptions(opts TexPaletteSwapOptions) (tpswResolved, error) {
	mode, err := ParseTexPaletteSwapMode(opts.Mode)
	if err != nil {
		return tpswResolved{}, err
	}

	if math.IsNaN(opts.Tolerance) || math.IsInf(opts.Tolerance, 0) || opts.Tolerance < 0 || opts.Tolerance > TexPaletteSwapMaxTolerance {
		return tpswResolved{}, fmt.Errorf("media: tolerance must be in [0, %.2f], got %v", TexPaletteSwapMaxTolerance, opts.Tolerance)
	}
	if math.IsNaN(opts.Softness) || math.IsInf(opts.Softness, 0) || opts.Softness < 0 || opts.Softness > 1.0 {
		return tpswResolved{}, fmt.Errorf("media: softness must be in [0, 1], got %v", opts.Softness)
	}
	if math.IsNaN(opts.Strength) || math.IsInf(opts.Strength, 0) || opts.Strength < 0 || opts.Strength > 1.0 {
		return tpswResolved{}, fmt.Errorf("media: strength must be in [0, 1], got %v", opts.Strength)
	}

	hasPairs := len(opts.Pairs) > 0
	hasPalettes := len(opts.FromPalette) > 0 || len(opts.ToPalette) > 0
	if hasPairs && hasPalettes {
		return tpswResolved{}, fmt.Errorf("media: specify either pairs or from-palette/to-palette, not both")
	}

	var rawPairs []TexPaletteSwapPair
	if hasPairs {
		rawPairs = opts.Pairs
	} else if hasPalettes {
		if len(opts.FromPalette) != len(opts.ToPalette) {
			return tpswResolved{}, fmt.Errorf("media: from-palette length (%d) must match to-palette length (%d)",
				len(opts.FromPalette), len(opts.ToPalette))
		}
		rawPairs = make([]TexPaletteSwapPair, len(opts.FromPalette))
		for i := range opts.FromPalette {
			rawPairs[i] = TexPaletteSwapPair{
				From: opts.FromPalette[i],
				To:   opts.ToPalette[i],
			}
		}
	}

	if len(rawPairs) == 0 {
		return tpswResolved{}, fmt.Errorf("media: at least one color mapping pair is required")
	}

	resolvedPairs := make([]tpswPairRGB, len(rawPairs))
	for i, p := range rawPairs {
		fc, err := tpswParseHexColor(p.From)
		if err != nil {
			return tpswResolved{}, fmt.Errorf("media: pair %d source color %q: %w", i, p.From, err)
		}
		tc, err := tpswParseHexColor(p.To)
		if err != nil {
			return tpswResolved{}, fmt.Errorf("media: pair %d target color %q: %w", i, p.To, err)
		}
		fr, fg, fb := float64(fc.R)/255.0, float64(fc.G)/255.0, float64(fc.B)/255.0
		tr, tg, tb := float64(tc.R)/255.0, float64(tc.G)/255.0, float64(tc.B)/255.0
		resolvedPairs[i] = tpswPairRGB{
			fromR:    fr,
			fromG:    fg,
			fromB:    fb,
			fromLuma: tpswLuma(fr, fg, fb),
			toR:      tr,
			toG:      tg,
			toB:      tb,
			toLuma:   tpswLuma(tr, tg, tb),
		}
	}

	return tpswResolved{
		pairs:     resolvedPairs,
		mode:      mode,
		tolerance: opts.Tolerance,
		softness:  opts.Softness,
		strength:  opts.Strength,
	}, nil
}

// tpswPreserveLumaColor shifts pixel (pr, pg, pb) to the target color's hue and
// saturation while preserving the relative luminance ratio luma(pixel)/luma(src).
func tpswPreserveLumaColor(pr, pg, pb float64, pair tpswPairRGB) (float64, float64, float64) {
	if pair.fromLuma < 1e-6 || pair.toLuma < 1e-6 {
		return pair.toR, pair.toG, pair.toB
	}
	ratio := tpswLuma(pr, pg, pb) / pair.fromLuma
	targetLuma := mediatexpack.Clamp01(pair.toLuma * ratio)
	if targetLuma <= pair.toLuma {
		scale := targetLuma / pair.toLuma
		return pair.toR * scale, pair.toG * scale, pair.toB * scale
	}
	denom := 1.0 - pair.toLuma
	if denom < 1e-6 {
		return 1.0, 1.0, 1.0
	}
	t := (targetLuma - pair.toLuma) / denom
	return pair.toR + t*(1.0-pair.toR),
		pair.toG + t*(1.0-pair.toG),
		pair.toB + t*(1.0-pair.toB)
}

func tpswLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func tpswParseHexColor(raw string) (color.NRGBA, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return color.NRGBA{}, fmt.Errorf("expected 6-digit hex color #RRGGBB, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("invalid hex color %q", raw)
	}
	return color.NRGBA{
		R: uint8((v >> 16) & 0xff),
		G: uint8((v >> 8) & 0xff),
		B: uint8(v & 0xff),
		A: 255,
	}, nil
}

func tpswRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
