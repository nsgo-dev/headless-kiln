package mediatexfoam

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

// Supported dithering methods for ApplyTexDither.
const (
	TexDitherMethodFloydSteinberg = "floyd-steinberg"
	TexDitherMethodAtkinson       = "atkinson"
	TexDitherMethodStucki         = "stucki"
	TexDitherMethodSierraLite     = "sierra-lite"
	TexDitherMethodBayer4         = "bayer4"
	TexDitherMethodBayer8         = "bayer8"
)

// Supported palettes for ApplyTexDither.
const (
	TexDitherPaletteUniform = "uniform"
	TexDitherPalette1Bit    = "1bit"
	TexDitherPaletteGameBoy = "gameboy"
	TexDitherPalettePico8   = "pico8"
	TexDitherPaletteCGA     = "cga"
	TexDitherPaletteC64     = "c64"
)

const (
	tdthDefaultLevels   = 4
	tdthMinLevels       = 2
	tdthMaxLevels       = 64
	tdthDefaultStrength = 1.0
)

type tdthRGB struct {
	r, g, b    uint8
	rf, gf, bf float64
}

func tdthMakeRGB(r, g, b uint8) tdthRGB {
	return tdthRGB{
		r:  r,
		g:  g,
		b:  b,
		rf: float64(r) / 255.0,
		gf: float64(g) / 255.0,
		bf: float64(b) / 255.0,
	}
}

var tdthPalette1Bit = []tdthRGB{
	tdthMakeRGB(0x14, 0x12, 0x18),
	tdthMakeRGB(0xf2, 0xef, 0xe6),
}

var tdthPaletteGameBoy = []tdthRGB{
	tdthMakeRGB(0x0f, 0x38, 0x0f),
	tdthMakeRGB(0x30, 0x62, 0x30),
	tdthMakeRGB(0x8b, 0xac, 0x0f),
	tdthMakeRGB(0x9b, 0xbc, 0x0f),
}

var tdthPalettePico8 = []tdthRGB{
	tdthMakeRGB(0x00, 0x00, 0x00),
	tdthMakeRGB(0x1d, 0x2b, 0x53),
	tdthMakeRGB(0x7e, 0x25, 0x53),
	tdthMakeRGB(0x00, 0x87, 0x51),
	tdthMakeRGB(0xab, 0x52, 0x36),
	tdthMakeRGB(0x5f, 0x57, 0x4f),
	tdthMakeRGB(0xc2, 0xc3, 0xc7),
	tdthMakeRGB(0xff, 0xf1, 0xe8),
	tdthMakeRGB(0xff, 0x00, 0x4d),
	tdthMakeRGB(0xff, 0xa3, 0x00),
	tdthMakeRGB(0xff, 0xec, 0x27),
	tdthMakeRGB(0x00, 0xe4, 0x36),
	tdthMakeRGB(0x29, 0xad, 0xff),
	tdthMakeRGB(0x83, 0x76, 0x9c),
	tdthMakeRGB(0xff, 0x77, 0xa8),
	tdthMakeRGB(0xff, 0xcc, 0xaa),
}

var tdthPaletteCGA = []tdthRGB{
	tdthMakeRGB(0x00, 0x00, 0x00),
	tdthMakeRGB(0x55, 0xff, 0xff),
	tdthMakeRGB(0xff, 0x55, 0xff),
	tdthMakeRGB(0xff, 0xff, 0xff),
}

var tdthPaletteC64 = []tdthRGB{
	tdthMakeRGB(0x00, 0x00, 0x00),
	tdthMakeRGB(0xff, 0xff, 0xff),
	tdthMakeRGB(0x88, 0x39, 0x32),
	tdthMakeRGB(0x67, 0xb6, 0xbd),
	tdthMakeRGB(0x8b, 0x3f, 0x96),
	tdthMakeRGB(0x55, 0xa0, 0x49),
	tdthMakeRGB(0x40, 0x31, 0x8d),
	tdthMakeRGB(0xbf, 0xce, 0x72),
	tdthMakeRGB(0x8b, 0x54, 0x29),
	tdthMakeRGB(0x57, 0x42, 0x00),
	tdthMakeRGB(0xb8, 0x69, 0x62),
	tdthMakeRGB(0x50, 0x50, 0x50),
	tdthMakeRGB(0x78, 0x78, 0x78),
	tdthMakeRGB(0x94, 0xe0, 0x89),
	tdthMakeRGB(0x78, 0x69, 0xc4),
	tdthMakeRGB(0x9f, 0x9f, 0x9f),
}

var tdthBayer4 = [4][4]int{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

var tdthBayer8 = [8][8]int{
	{0, 32, 8, 40, 2, 34, 10, 42},
	{48, 16, 56, 24, 50, 18, 58, 26},
	{12, 44, 4, 36, 14, 46, 6, 38},
	{60, 28, 52, 20, 62, 30, 54, 22},
	{3, 35, 11, 43, 1, 33, 9, 41},
	{51, 19, 59, 27, 49, 17, 57, 25},
	{15, 47, 7, 39, 13, 45, 5, 37},
	{63, 31, 55, 23, 61, 29, 53, 21},
}

type tdthTap struct {
	dx, dy int
	weight float64
}

var tdthKernelFloydSteinberg = []tdthTap{
	{dx: 1, dy: 0, weight: 7.0 / 16.0},
	{dx: -1, dy: 1, weight: 3.0 / 16.0},
	{dx: 0, dy: 1, weight: 5.0 / 16.0},
	{dx: 1, dy: 1, weight: 1.0 / 16.0},
}

var tdthKernelAtkinson = []tdthTap{
	{dx: 1, dy: 0, weight: 1.0 / 8.0},
	{dx: 2, dy: 0, weight: 1.0 / 8.0},
	{dx: -1, dy: 1, weight: 1.0 / 8.0},
	{dx: 0, dy: 1, weight: 1.0 / 8.0},
	{dx: 1, dy: 1, weight: 1.0 / 8.0},
	{dx: 0, dy: 2, weight: 1.0 / 8.0},
}

var tdthKernelStucki = []tdthTap{
	{dx: 1, dy: 0, weight: 8.0 / 42.0},
	{dx: 2, dy: 0, weight: 4.0 / 42.0},
	{dx: -2, dy: 1, weight: 2.0 / 42.0},
	{dx: -1, dy: 1, weight: 4.0 / 42.0},
	{dx: 0, dy: 1, weight: 8.0 / 42.0},
	{dx: 1, dy: 1, weight: 4.0 / 42.0},
	{dx: 2, dy: 1, weight: 2.0 / 42.0},
	{dx: -2, dy: 2, weight: 1.0 / 42.0},
	{dx: -1, dy: 2, weight: 2.0 / 42.0},
	{dx: 0, dy: 2, weight: 4.0 / 42.0},
	{dx: 1, dy: 2, weight: 2.0 / 42.0},
	{dx: 2, dy: 2, weight: 1.0 / 42.0},
}

var tdthKernelSierraLite = []tdthTap{
	{dx: 1, dy: 0, weight: 2.0 / 4.0},
	{dx: -1, dy: 1, weight: 1.0 / 4.0},
	{dx: 0, dy: 1, weight: 1.0 / 4.0},
}

// TexDitherOptions configures ApplyTexDither and ApplyTexDitherFile.
// Use DefaultTexDitherOptions when overriding non-zero defaults to zero
// (such as Strength: 0 or Serpentine: false); a bare zero-value
// TexDitherOptions{} applies all defaults (Method="floyd-steinberg",
// Palette="uniform", Levels=4, Strength=1.0, Serpentine=true,
// AlphaDither=false).
type TexDitherOptions struct {
	Method        string
	Palette       string
	Levels        int
	LevelsSet     bool
	Strength      float64
	StrengthSet   bool
	Serpentine    bool
	SerpentineSet bool
	AlphaDither   bool
}

// DefaultTexDitherOptions returns dithering options with all defaults explicitly set.
func DefaultTexDitherOptions() TexDitherOptions {
	return TexDitherOptions{
		Method:        TexDitherMethodFloydSteinberg,
		Palette:       TexDitherPaletteUniform,
		Levels:        tdthDefaultLevels,
		LevelsSet:     true,
		Strength:      tdthDefaultStrength,
		StrengthSet:   true,
		Serpentine:    true,
		SerpentineSet: true,
		AlphaDither:   false,
	}
}

// TexDitherReport summarizes a completed error-diffusion or ordered dithering pass.
type TexDitherReport struct {
	Input        string  `json:"input,omitempty"`
	Output       string  `json:"output,omitempty"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Method       string  `json:"method"`
	Palette      string  `json:"palette"`
	UniqueColors int     `json:"uniqueColors"`
	MeanError    float64 `json:"meanError"`
	Serpentine   bool    `json:"serpentine"`
}

type tdthResolved struct {
	method      string
	kernel      []tdthTap
	palette     string
	entries     []tdthRGB
	levels      int
	strength    float64
	serpentine  bool
	alphaDither bool
}

// ApplyTexDither applies deterministic error-diffusion (Floyd-Steinberg,
// Atkinson, Stucki, Sierra-Lite) or ordered Bayer dithering with uniform
// per-channel quantization or a retro palette to src.
func ApplyTexDither(src image.Image, opts TexDitherOptions) (*image.NRGBA, TexDitherReport, error) {
	if src == nil {
		return nil, TexDitherReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexDitherReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tdthResolveOptions(opts)
	if err != nil {
		return nil, TexDitherReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	unique := make(map[uint32]struct{}, 64)
	errSum := 0.0

	if len(cfg.kernel) > 0 {
		errSum = tdthRunErrorDiffusion(in, out, w, h, cfg, unique)
	} else {
		errSum = tdthRunOrdered(in, out, w, h, cfg, unique)
	}

	report := TexDitherReport{
		Width:        w,
		Height:       h,
		Method:       cfg.method,
		Palette:      cfg.palette,
		UniqueColors: len(unique),
		MeanError:    tdthRound6(errSum / float64(w*h)),
		Serpentine:   cfg.serpentine,
	}
	return out, report, nil
}

// ApplyTexDitherFile reads an input image from inPath, applies ApplyTexDither,
// and atomically writes the 8-bit RGBA PNG result to outPath.
func ApplyTexDitherFile(inPath, outPath string, opts TexDitherOptions) (TexDitherReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexDitherReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexDitherReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tdthResolveOptions(opts); err != nil {
		return TexDitherReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexDitherReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexDitherReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexDitherReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ApplyTexDither(src, opts)
	if err != nil {
		return TexDitherReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexDitherReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexDitherReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tdthRunErrorDiffusion(in, out *image.NRGBA, w, h int, cfg tdthResolved, unique map[uint32]struct{}) float64 {
	n := w * h
	bufR := make([]float64, n)
	bufG := make([]float64, n)
	bufB := make([]float64, n)
	var bufA []float64
	if cfg.alphaDither {
		bufA = make([]float64, n)
	}

	for y := range h {
		sRow := y * in.Stride
		rowIdx := y * w
		for x := range w {
			po := sRow + x*4
			idx := rowIdx + x
			bufR[idx] = float64(in.Pix[po+0]) / 255.0
			bufG[idx] = float64(in.Pix[po+1]) / 255.0
			bufB[idx] = float64(in.Pix[po+2]) / 255.0
			if cfg.alphaDither {
				bufA[idx] = float64(in.Pix[po+3]) / 255.0
			}
		}
	}

	errSum := 0.0
	for y := range h {
		reverse := cfg.serpentine && (y&1) == 1
		xStart, xEnd, dir := 0, w, 1
		if reverse {
			xStart, xEnd, dir = w-1, -1, -1
		}

		sRow := y * in.Stride
		dRow := y * out.Stride
		rowIdx := y * w

		for x := xStart; x != xEnd; x += dir {
			idx := rowIdx + x
			r := mediatexpack.Clamp01(bufR[idx])
			g := mediatexpack.Clamp01(bufG[idx])
			b := mediatexpack.Clamp01(bufB[idx])

			outR, outG, outB := tdthQuantizeRGB(r, g, b, cfg)
			orF := float64(outR) / 255.0
			ogF := float64(outG) / 255.0
			obF := float64(outB) / 255.0

			er := (r - orF) * cfg.strength
			eg := (g - ogF) * cfg.strength
			eb := (b - obF) * cfg.strength

			var outA uint8
			var ea float64
			if cfg.alphaDither {
				a := mediatexpack.Clamp01(bufA[idx])
				if a >= 0.5 {
					outA = 255
					ea = (a - 1.0) * cfg.strength
				} else {
					outA = 0
					ea = a * cfg.strength
				}
			} else {
				outA = in.Pix[sRow+x*4+3]
			}

			for _, tap := range cfg.kernel {
				nx := x + tap.dx*dir
				ny := y + tap.dy
				if nx < 0 || nx >= w || ny < 0 || ny >= h {
					continue
				}
				nIdx := ny*w + nx
				bufR[nIdx] += er * tap.weight
				bufG[nIdx] += eg * tap.weight
				bufB[nIdx] += eb * tap.weight
				if cfg.alphaDither {
					bufA[nIdx] += ea * tap.weight
				}
			}

			dOff := dRow + x*4
			out.Pix[dOff+0] = outR
			out.Pix[dOff+1] = outG
			out.Pix[dOff+2] = outB
			out.Pix[dOff+3] = outA

			key := uint32(outR)<<16 | uint32(outG)<<8 | uint32(outB)
			unique[key] = struct{}{}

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
	return errSum
}

func tdthRunOrdered(in, out *image.NRGBA, w, h int, cfg tdthResolved, unique map[uint32]struct{}) float64 {
	errSum := 0.0
	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			ir := float64(in.Pix[sOff+0]) / 255.0
			ig := float64(in.Pix[sOff+1]) / 255.0
			ib := float64(in.Pix[sOff+2]) / 255.0
			ia := float64(in.Pix[sOff+3]) / 255.0

			bias := tdthBayerBias(cfg.method, x, y)
			var delta float64
			if cfg.palette == TexDitherPaletteUniform {
				delta = bias * cfg.strength / float64(cfg.levels-1)
			} else {
				delta = bias * cfg.strength
			}

			outR, outG, outB := tdthQuantizeRGB(mediatexpack.Clamp01(ir+delta), mediatexpack.Clamp01(ig+delta), mediatexpack.Clamp01(ib+delta), cfg)
			var outA uint8
			if cfg.alphaDither {
				if ia+bias*cfg.strength >= 0.5 {
					outA = 255
				} else {
					outA = 0
				}
			} else {
				outA = in.Pix[sOff+3]
			}

			dOff := dRow + x*4
			out.Pix[dOff+0] = outR
			out.Pix[dOff+1] = outG
			out.Pix[dOff+2] = outB
			out.Pix[dOff+3] = outA

			key := uint32(outR)<<16 | uint32(outG)<<8 | uint32(outB)
			unique[key] = struct{}{}

			dr := float64(outR)/255.0 - ir
			dg := float64(outG)/255.0 - ig
			db := float64(outB)/255.0 - ib
			errSum += math.Sqrt((dr*dr + dg*dg + db*db) / 3.0)
		}
	}
	return errSum
}

func tdthResolveOptions(opts TexDitherOptions) (tdthResolved, error) {
	method := strings.ToLower(strings.TrimSpace(opts.Method))
	if method == "" {
		method = TexDitherMethodFloydSteinberg
	}
	var kernel []tdthTap
	switch method {
	case TexDitherMethodFloydSteinberg:
		kernel = tdthKernelFloydSteinberg
	case TexDitherMethodAtkinson:
		kernel = tdthKernelAtkinson
	case TexDitherMethodStucki:
		kernel = tdthKernelStucki
	case TexDitherMethodSierraLite:
		kernel = tdthKernelSierraLite
	case TexDitherMethodBayer4, TexDitherMethodBayer8:
	default:
		return tdthResolved{}, fmt.Errorf("media: unsupported dither method %q", opts.Method)
	}

	palette := strings.ToLower(strings.TrimSpace(opts.Palette))
	if palette == "" {
		palette = TexDitherPaletteUniform
	}
	var entries []tdthRGB
	switch palette {
	case TexDitherPaletteUniform:
	case TexDitherPalette1Bit:
		entries = tdthPalette1Bit
	case TexDitherPaletteGameBoy:
		entries = tdthPaletteGameBoy
	case TexDitherPalettePico8:
		entries = tdthPalettePico8
	case TexDitherPaletteCGA:
		entries = tdthPaletteCGA
	case TexDitherPaletteC64:
		entries = tdthPaletteC64
	default:
		return tdthResolved{}, fmt.Errorf("media: unsupported dither palette %q", opts.Palette)
	}

	levels := opts.Levels
	if !opts.LevelsSet && levels == 0 {
		levels = tdthDefaultLevels
	}
	if levels < tdthMinLevels || levels > tdthMaxLevels {
		return tdthResolved{}, fmt.Errorf("media: levels must be between %d and %d, got %d",
			tdthMinLevels, tdthMaxLevels, levels)
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = tdthDefaultStrength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
		return tdthResolved{}, fmt.Errorf("media: strength must be between 0 and 1, got %v", strength)
	}

	serpentine := opts.Serpentine
	if !opts.SerpentineSet && !serpentine {
		serpentine = true
	}

	return tdthResolved{
		method:      method,
		kernel:      kernel,
		palette:     palette,
		entries:     entries,
		levels:      levels,
		strength:    strength,
		serpentine:  serpentine,
		alphaDither: opts.AlphaDither,
	}, nil
}

func tdthQuantizeRGB(r, g, b float64, cfg tdthResolved) (uint8, uint8, uint8) {
	if cfg.palette == TexDitherPaletteUniform {
		return tdthQuantizeLevel(r, cfg.levels),
			tdthQuantizeLevel(g, cfg.levels),
			tdthQuantizeLevel(b, cfg.levels)
	}
	matched := tdthNearestPalette(r, g, b, cfg.entries)
	return matched.r, matched.g, matched.b
}

func tdthQuantizeLevel(v float64, levels int) uint8 {
	steps := float64(levels - 1)
	q := math.Round(v*steps) / steps
	return mediatexpack.QuantizeU8(q)
}

func tdthNearestPalette(r, g, b float64, entries []tdthRGB) tdthRGB {
	best := entries[0]
	bestDist := tdthRedmeanDistSq(r, g, b, best.rf, best.gf, best.bf)
	for i := 1; i < len(entries); i++ {
		e := entries[i]
		d := tdthRedmeanDistSq(r, g, b, e.rf, e.gf, e.bf)
		if d < bestDist {
			bestDist = d
			best = e
		}
	}
	return best
}

func tdthRedmeanDistSq(r1, g1, b1, r2, g2, b2 float64) float64 {
	rMean := 0.5 * (r1 + r2)
	dr := r1 - r2
	dg := g1 - g2
	db := b1 - b2
	return (2.0+rMean)*dr*dr + 4.0*dg*dg + (3.0-rMean)*db*db
}

func tdthBayerBias(method string, x, y int) float64 {
	switch method {
	case TexDitherMethodBayer4:
		return (float64(tdthBayer4[y&3][x&3])+0.5)/16.0 - 0.5
	case TexDitherMethodBayer8:
		return (float64(tdthBayer8[y&7][x&7])+0.5)/64.0 - 0.5
	default:
		return 0
	}
}

func tdthRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
