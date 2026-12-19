package mediatexsandstone

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported palette modes for PosterTex.
const (
	TexPosterPaletteLevels    = "levels"
	TexPosterPaletteGameBoy   = "gameboy"
	TexPosterPalettePico8     = "pico8"
	TexPosterPaletteSweetie16 = "sweetie16"
	TexPosterPaletteCGA       = "cga"
	TexPosterPaletteSepia     = "sepia"
	TexPosterPaletteCustom    = "custom"
)

// Supported ordered dithering modes for PosterTex.
const (
	TexPosterDitherNone   = "none"
	TexPosterDitherBayer2 = "bayer2"
	TexPosterDitherBayer4 = "bayer4"
	TexPosterDitherBayer8 = "bayer8"
)

const (
	tpstDefaultLevels         = 6
	tpstMinLevels             = 2
	tpstMaxLevels             = 64
	tpstDefaultDitherStrength = 0.35
	tpstDefaultPixelSize      = 1
	tpstDefaultAlphaCut       = 0.0
)

type tpstRGB struct {
	r, g, b uint8
	rf      float64
	gf      float64
	bf      float64
}

func tpstMakeRGB(r, g, b uint8) tpstRGB {
	return tpstRGB{
		r:  r,
		g:  g,
		b:  b,
		rf: float64(r) / 255.0,
		gf: float64(g) / 255.0,
		bf: float64(b) / 255.0,
	}
}

var tpstPaletteGameBoy = []tpstRGB{
	tpstMakeRGB(0x0f, 0x38, 0x0f),
	tpstMakeRGB(0x30, 0x62, 0x30),
	tpstMakeRGB(0x8b, 0xac, 0x0f),
	tpstMakeRGB(0x9b, 0xbc, 0x0f),
}

var tpstPalettePico8 = []tpstRGB{
	tpstMakeRGB(0x00, 0x00, 0x00),
	tpstMakeRGB(0x1d, 0x2b, 0x53),
	tpstMakeRGB(0x7e, 0x25, 0x53),
	tpstMakeRGB(0x00, 0x87, 0x51),
	tpstMakeRGB(0xab, 0x52, 0x36),
	tpstMakeRGB(0x5f, 0x57, 0x4f),
	tpstMakeRGB(0xc2, 0xc3, 0xc7),
	tpstMakeRGB(0xff, 0xf1, 0xe8),
	tpstMakeRGB(0xff, 0x00, 0x4d),
	tpstMakeRGB(0xff, 0xa3, 0x00),
	tpstMakeRGB(0xff, 0xec, 0x27),
	tpstMakeRGB(0x00, 0xe4, 0x36),
	tpstMakeRGB(0x29, 0xad, 0xff),
	tpstMakeRGB(0x83, 0x76, 0x9c),
	tpstMakeRGB(0xff, 0x77, 0xa8),
	tpstMakeRGB(0xff, 0xcc, 0xaa),
}

var tpstPaletteSweetie16 = []tpstRGB{
	tpstMakeRGB(0x1a, 0x1c, 0x2c),
	tpstMakeRGB(0x5d, 0x27, 0x5d),
	tpstMakeRGB(0xb1, 0x3e, 0x53),
	tpstMakeRGB(0xef, 0x7d, 0x57),
	tpstMakeRGB(0xff, 0xcd, 0x75),
	tpstMakeRGB(0xa7, 0xf0, 0x70),
	tpstMakeRGB(0x38, 0xb7, 0x64),
	tpstMakeRGB(0x25, 0x71, 0x79),
	tpstMakeRGB(0x29, 0x36, 0x6f),
	tpstMakeRGB(0x3b, 0x5d, 0xc9),
	tpstMakeRGB(0x41, 0xa6, 0xf6),
	tpstMakeRGB(0x73, 0xef, 0xf7),
	tpstMakeRGB(0xf4, 0xf4, 0xf4),
	tpstMakeRGB(0x94, 0xb0, 0xc2),
	tpstMakeRGB(0x56, 0x6c, 0x86),
	tpstMakeRGB(0x33, 0x3c, 0x57),
}

var tpstPaletteCGA = []tpstRGB{
	tpstMakeRGB(0x00, 0x00, 0x00),
	tpstMakeRGB(0x55, 0xff, 0xff),
	tpstMakeRGB(0xff, 0x55, 0xff),
	tpstMakeRGB(0xff, 0xff, 0xff),
}

var tpstPaletteSepia = []tpstRGB{
	tpstMakeRGB(0x1f, 0x14, 0x0c),
	tpstMakeRGB(0x42, 0x2b, 0x1a),
	tpstMakeRGB(0x6e, 0x4b, 0x30),
	tpstMakeRGB(0x9e, 0x72, 0x4d),
	tpstMakeRGB(0xcf, 0xa5, 0x7a),
	tpstMakeRGB(0xf2, 0xde, 0xc1),
}

var tpstBayer2 = [2][2]int{
	{0, 2},
	{3, 1},
}

var tpstBayer4 = [4][4]int{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

var tpstBayer8 = [8][8]int{
	{0, 32, 8, 40, 2, 34, 10, 42},
	{48, 16, 56, 24, 50, 18, 58, 26},
	{12, 44, 4, 36, 14, 46, 6, 38},
	{60, 28, 52, 20, 62, 30, 54, 22},
	{3, 35, 11, 43, 1, 33, 9, 41},
	{51, 19, 59, 27, 49, 17, 57, 25},
	{15, 47, 7, 39, 13, 45, 5, 37},
	{63, 31, 55, 23, 61, 29, 53, 21},
}

// TexPosterOptions configures PosterTex and PosterTexFile.
// Use DefaultTexPosterOptions when overriding non-zero defaults to zero
// (such as DitherStrength: 0); a bare zero-value TexPosterOptions{} applies
// all defaults (Palette="levels", Levels=6, Dither="bayer4",
// DitherStrength=0.35, PixelSize=1, AlphaCut=0).
type TexPosterOptions struct {
	Palette           string
	Colors            string
	Levels            int
	LevelsSet         bool
	Dither            string
	DitherStrength    float64
	DitherStrengthSet bool
	PixelSize         int
	PixelSizeSet      bool
	AlphaCut          float64
	AlphaCutSet       bool
}

// DefaultTexPosterOptions returns posterization options with all defaults explicitly set.
func DefaultTexPosterOptions() TexPosterOptions {
	return TexPosterOptions{
		Palette:           TexPosterPaletteLevels,
		Levels:            tpstDefaultLevels,
		LevelsSet:         true,
		Dither:            TexPosterDitherBayer4,
		DitherStrength:    tpstDefaultDitherStrength,
		DitherStrengthSet: true,
		PixelSize:         tpstDefaultPixelSize,
		PixelSizeSet:      true,
		AlphaCut:          tpstDefaultAlphaCut,
		AlphaCutSet:       true,
	}
}

// TexPosterReport summarizes a completed palette mapping and ordered dithering pass.
type TexPosterReport struct {
	Input           string  `json:"input,omitempty"`
	Output          string  `json:"output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Palette         string  `json:"palette"`
	Dither          string  `json:"dither"`
	DitherStrength  float64 `json:"ditherStrength"`
	Levels          int     `json:"levels"`
	PixelSize       int     `json:"pixelSize"`
	AlphaCut        float64 `json:"alphaCut"`
	PaletteSize     int     `json:"paletteSize"`
	UniqueColorsOut int     `json:"uniqueColorsOut"`
	MeanRGBError    float64 `json:"meanRGBError"`
}

type tpstResolved struct {
	palette        string
	entries        []tpstRGB
	levels         int
	dither         string
	ditherStrength float64
	pixelSize      int
	alphaCut       float64
	paletteSize    int
}

// PosterTex applies deterministic retro palette mapping, uniform channel
// quantization, ordered Bayer dithering, optional macro-pixelation, and
// optional alpha cutout to src.
func PosterTex(src image.Image, opts TexPosterOptions) (*image.NRGBA, TexPosterReport, error) {
	if src == nil {
		return nil, TexPosterReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexPosterReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tpstResolveOptions(opts)
	if err != nil {
		return nil, TexPosterReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	ps := cfg.pixelSize
	bw := (w + ps - 1) / ps
	bh := (h + ps - 1) / ps

	unique := make(map[uint32]struct{}, 64)
	errSum := 0.0

	for by := range bh {
		y0 := by * ps
		y1 := y0 + ps
		if y1 > h {
			y1 = h
		}
		for bx := range bw {
			x0 := bx * ps
			x1 := x0 + ps
			if x1 > w {
				x1 = w
			}

			var sumR, sumG, sumB, sumA float64
			count := 0
			for y := y0; y < y1; y++ {
				sRow := y * in.Stride
				for x := x0; x < x1; x++ {
					po := sRow + x*4
					sumR += float64(in.Pix[po+0]) / 255.0
					sumG += float64(in.Pix[po+1]) / 255.0
					sumB += float64(in.Pix[po+2]) / 255.0
					sumA += float64(in.Pix[po+3]) / 255.0
					count++
				}
			}
			inv := 1.0 / float64(count)
			r := sumR * inv
			g := sumG * inv
			b := sumB * inv
			a := sumA * inv

			bias := tpstBayerBias(cfg.dither, bx, by)
			var outR, outG, outB uint8
			if cfg.palette == TexPosterPaletteLevels {
				step := 1.0 / float64(cfg.levels-1)
				delta := bias * cfg.ditherStrength * step
				outR = tpstQuantizeLevel(mediatexpack.Clamp01(r+delta), cfg.levels)
				outG = tpstQuantizeLevel(mediatexpack.Clamp01(g+delta), cfg.levels)
				outB = tpstQuantizeLevel(mediatexpack.Clamp01(b+delta), cfg.levels)
			} else {
				delta := bias * cfg.ditherStrength
				dr := mediatexpack.Clamp01(r + delta)
				dg := mediatexpack.Clamp01(g + delta)
				db := mediatexpack.Clamp01(b + delta)
				matched := tpstNearestPalette(dr, dg, db, cfg.entries)
				outR, outG, outB = matched.r, matched.g, matched.b
			}

			var outA uint8
			if cfg.alphaCut > 0 {
				if a >= cfg.alphaCut {
					outA = 255
				} else {
					outA = 0
				}
			} else if ps == 1 {
				outA = in.Pix[y0*in.Stride+x0*4+3]
			} else {
				outA = mediatexpack.QuantizeU8(a)
			}

			key := uint32(outR)<<16 | uint32(outG)<<8 | uint32(outB)
			unique[key] = struct{}{}

			orF := float64(outR) / 255.0
			ogF := float64(outG) / 255.0
			obF := float64(outB) / 255.0

			for y := y0; y < y1; y++ {
				sRow := y * in.Stride
				dRow := y * out.Stride
				for x := x0; x < x1; x++ {
					dOff := dRow + x*4
					out.Pix[dOff+0] = outR
					out.Pix[dOff+1] = outG
					out.Pix[dOff+2] = outB
					out.Pix[dOff+3] = outA

					sOff := sRow + x*4
					ir := float64(in.Pix[sOff+0]) / 255.0
					ig := float64(in.Pix[sOff+1]) / 255.0
					ib := float64(in.Pix[sOff+2]) / 255.0
					dr := orF - ir
					dg := ogF - ig
					db := obF - ib
					errSum += math.Sqrt((dr*dr + dg*dg + db*db) / 3.0)
				}
			}
		}
	}

	report := TexPosterReport{
		Width:           w,
		Height:          h,
		Palette:         cfg.palette,
		Dither:          cfg.dither,
		DitherStrength:  cfg.ditherStrength,
		Levels:          cfg.levels,
		PixelSize:       cfg.pixelSize,
		AlphaCut:        cfg.alphaCut,
		PaletteSize:     cfg.paletteSize,
		UniqueColorsOut: len(unique),
		MeanRGBError:    tpstRound6(errSum / float64(w*h)),
	}
	return out, report, nil
}

// PosterTexFile reads an input image from inPath, applies PosterTex, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func PosterTexFile(inPath, outPath string, opts TexPosterOptions) (TexPosterReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexPosterReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexPosterReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tpstResolveOptions(opts); err != nil {
		return TexPosterReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexPosterReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexPosterReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexPosterReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := PosterTex(src, opts)
	if err != nil {
		return TexPosterReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexPosterReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexPosterReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tpstResolveOptions(opts TexPosterOptions) (tpstResolved, error) {
	palette := strings.ToLower(strings.TrimSpace(opts.Palette))
	if palette == "" {
		palette = TexPosterPaletteLevels
	}

	levels := opts.Levels
	if !opts.LevelsSet && levels == 0 {
		levels = tpstDefaultLevels
	}
	if levels < tpstMinLevels || levels > tpstMaxLevels {
		return tpstResolved{}, fmt.Errorf("media: levels must be between %d and %d, got %d",
			tpstMinLevels, tpstMaxLevels, levels)
	}

	var entries []tpstRGB
	var paletteSize int
	switch palette {
	case TexPosterPaletteLevels:
		paletteSize = levels * levels * levels
	case TexPosterPaletteGameBoy:
		entries = tpstPaletteGameBoy
		paletteSize = len(entries)
	case TexPosterPalettePico8:
		entries = tpstPalettePico8
		paletteSize = len(entries)
	case TexPosterPaletteSweetie16:
		entries = tpstPaletteSweetie16
		paletteSize = len(entries)
	case TexPosterPaletteCGA:
		entries = tpstPaletteCGA
		paletteSize = len(entries)
	case TexPosterPaletteSepia:
		entries = tpstPaletteSepia
		paletteSize = len(entries)
	case TexPosterPaletteCustom:
		var err error
		entries, err = tpstParseColors(opts.Colors)
		if err != nil {
			return tpstResolved{}, err
		}
		paletteSize = len(entries)
	default:
		return tpstResolved{}, fmt.Errorf("media: unsupported palette %q", opts.Palette)
	}

	dither := strings.ToLower(strings.TrimSpace(opts.Dither))
	if dither == "" {
		dither = TexPosterDitherBayer4
	}
	switch dither {
	case TexPosterDitherNone, TexPosterDitherBayer2, TexPosterDitherBayer4, TexPosterDitherBayer8:
	default:
		return tpstResolved{}, fmt.Errorf("media: dither must be %q, %q, %q, or %q, got %q",
			TexPosterDitherNone, TexPosterDitherBayer2, TexPosterDitherBayer4, TexPosterDitherBayer8, opts.Dither)
	}

	ditherStrength := opts.DitherStrength
	if !opts.DitherStrengthSet && ditherStrength == 0 {
		ditherStrength = tpstDefaultDitherStrength
	}
	if math.IsNaN(ditherStrength) || math.IsInf(ditherStrength, 0) || ditherStrength < 0 || ditherStrength > 1 {
		return tpstResolved{}, fmt.Errorf("media: ditherStrength must be between 0 and 1, got %v", ditherStrength)
	}

	pixelSize := opts.PixelSize
	if !opts.PixelSizeSet && pixelSize == 0 {
		pixelSize = tpstDefaultPixelSize
	}
	if pixelSize < 1 {
		return tpstResolved{}, fmt.Errorf("media: pixelSize must be >= 1, got %d", pixelSize)
	}

	alphaCut := opts.AlphaCut
	if !opts.AlphaCutSet && alphaCut == 0 {
		alphaCut = tpstDefaultAlphaCut
	}
	if math.IsNaN(alphaCut) || math.IsInf(alphaCut, 0) || alphaCut < 0 || alphaCut > 1 {
		return tpstResolved{}, fmt.Errorf("media: alphaCut must be between 0 and 1, got %v", alphaCut)
	}

	return tpstResolved{
		palette:        palette,
		entries:        entries,
		levels:         levels,
		dither:         dither,
		ditherStrength: ditherStrength,
		pixelSize:      pixelSize,
		alphaCut:       alphaCut,
		paletteSize:    paletteSize,
	}, nil
}

func tpstParseColors(spec string) ([]tpstRGB, error) {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" {
		return nil, fmt.Errorf("media: custom palette requires at least one #RRGGBB color")
	}
	parts := strings.Split(trimmed, ",")
	out := make([]tpstRGB, 0, len(parts))
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			return nil, fmt.Errorf("media: empty color entry in custom palette %q", spec)
		}
		hexStr := strings.TrimPrefix(tok, "#")
		if len(hexStr) != 6 {
			return nil, fmt.Errorf("media: invalid hex color %q (want #RRGGBB)", tok)
		}
		v, err := strconv.ParseUint(hexStr, 16, 32)
		if err != nil {
			return nil, fmt.Errorf("media: invalid hex color %q (want #RRGGBB)", tok)
		}
		out = append(out, tpstMakeRGB(uint8(v>>16), uint8(v>>8), uint8(v)))
	}
	return out, nil
}

func tpstBayerBias(mode string, x, y int) float64 {
	switch mode {
	case TexPosterDitherBayer2:
		return (float64(tpstBayer2[y&1][x&1])+0.5)/4.0 - 0.5
	case TexPosterDitherBayer4:
		return (float64(tpstBayer4[y&3][x&3])+0.5)/16.0 - 0.5
	case TexPosterDitherBayer8:
		return (float64(tpstBayer8[y&7][x&7])+0.5)/64.0 - 0.5
	default:
		return 0
	}
}

func tpstQuantizeLevel(v float64, levels int) uint8 {
	steps := float64(levels - 1)
	q := math.Round(v*steps) / steps
	return mediatexpack.QuantizeU8(q)
}

func tpstNearestPalette(r, g, b float64, entries []tpstRGB) tpstRGB {
	best := entries[0]
	bestDist := tpstRedmeanDistSq(r, g, b, best.rf, best.gf, best.bf)
	for i := 1; i < len(entries); i++ {
		e := entries[i]
		d := tpstRedmeanDistSq(r, g, b, e.rf, e.gf, e.bf)
		if d < bestDist {
			bestDist = d
			best = e
		}
	}
	return best
}

func tpstRedmeanDistSq(r1, g1, b1, r2, g2, b2 float64) float64 {
	rMean := 0.5 * (r1 + r2)
	dr := r1 - r2
	dg := g1 - g2
	db := b1 - b2
	return (2.0+rMean)*dr*dr + 4.0*dg*dg + (3.0-rMean)*db*db
}

func tpstRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
