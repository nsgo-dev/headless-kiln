package mediatexsandstone

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

const (
	// TexQuantizePresetMedianCut computes an optimal N-color palette via deterministic median-cut.
	TexQuantizePresetMedianCut = "median-cut"
	// TexQuantizePresetGameBoy maps pixels to the classic 4-color DMG GameBoy palette.
	TexQuantizePresetGameBoy = "gameboy"
	// TexQuantizePresetPico8 maps pixels to the 16-color PICO-8 fantasy console palette.
	TexQuantizePresetPico8 = "pico8"
	// TexQuantizePresetCGA maps pixels to the 4-color CGA magenta/cyan/white/black palette.
	TexQuantizePresetCGA = "cga"
	// TexQuantizePresetGrayscale builds an evenly spaced N-level grayscale palette.
	TexQuantizePresetGrayscale = "grayscale"
	// TexQuantizePresetCustom maps pixels to a caller-supplied comma-separated #RRGGBB palette.
	TexQuantizePresetCustom = "custom"

	// TexQuantizeDitherNone disables dithering and maps directly to the nearest palette color.
	TexQuantizeDitherNone = "none"
	// TexQuantizeDitherBayer4 applies 4x4 ordered Bayer matrix dithering.
	TexQuantizeDitherBayer4 = "bayer4"
	// TexQuantizeDitherFloyd applies serpentine Floyd-Steinberg error diffusion dithering.
	TexQuantizeDitherFloyd = "floyd"

	tqntzDefaultColors         = 16
	tqntzMinColors             = 2
	tqntzMaxColors             = 256
	tqntzDefaultDitherStrength = 0.5
	tqntzDefaultAlphaThreshold = 128
)

// TexQuantizeOptions configures TexQuantize and TexQuantizeFile.
// Use DefaultTexQuantizeOptions when overriding non-zero defaults to zero
// (such as DitherStrength: 0 or AlphaThreshold: 0); a zero-value
// TexQuantizeOptions{} applies all defaults (Colors=16, Preset="median-cut",
// Dither="none", DitherStrength=0.5, AlphaThreshold=128, BinaryAlpha=false).
type TexQuantizeOptions struct {
	Colors            int
	ColorsSet         bool
	Preset            string
	Palette           string
	Dither            string
	DitherStrength    float64
	DitherStrengthSet bool
	AlphaThreshold    int
	AlphaThresholdSet bool
	BinaryAlpha       bool
}

// DefaultTexQuantizeOptions returns quantizer options with all defaults explicitly set.
func DefaultTexQuantizeOptions() TexQuantizeOptions {
	return TexQuantizeOptions{
		Colors:            tqntzDefaultColors,
		ColorsSet:         true,
		Preset:            TexQuantizePresetMedianCut,
		Dither:            TexQuantizeDitherNone,
		DitherStrength:    tqntzDefaultDitherStrength,
		DitherStrengthSet: true,
		AlphaThreshold:    tqntzDefaultAlphaThreshold,
		AlphaThresholdSet: true,
		BinaryAlpha:       false,
	}
}

// TexQuantizeReport summarizes a completed palette quantization and dithering pass.
type TexQuantizeReport struct {
	Input              string   `json:"input,omitempty"`
	Output             string   `json:"output,omitempty"`
	Width              int      `json:"width"`
	Height             int      `json:"height"`
	Preset             string   `json:"preset"`
	Dither             string   `json:"dither"`
	RequestedColors    int      `json:"requestedColors"`
	UniqueColorsBefore int      `json:"uniqueColorsBefore"`
	UniqueColorsAfter  int      `json:"uniqueColorsAfter"`
	Palette            []string `json:"palette"`
	MeanRGBError       float64  `json:"meanRGBError"`
}

type tqntzRGB struct {
	r, g, b uint8
}

func (c tqntzRGB) key() uint32 {
	return (uint32(c.r) << 16) | (uint32(c.g) << 8) | uint32(c.b)
}

func (c tqntzRGB) hex() string {
	return fmt.Sprintf("#%02x%02x%02x", c.r, c.g, c.b)
}

type tqntzColorCount struct {
	rgb   tqntzRGB
	count int
}

type tqntzBucket struct {
	entries []tqntzColorCount
	count   int
	minR    uint8
	maxR    uint8
	minG    uint8
	maxG    uint8
	minB    uint8
	maxB    uint8
}

type tqntzResolved struct {
	colors         int
	preset         string
	dither         string
	ditherStrength float64
	alphaThreshold uint8
	binaryAlpha    bool
	customPalette  []tqntzRGB
}

var tqntzBayer4 = [4][4]int{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

var tqntzPaletteGameBoy = []tqntzRGB{
	{0x0f, 0x38, 0x0f},
	{0x30, 0x62, 0x30},
	{0x8b, 0xac, 0x0f},
	{0x9b, 0xbc, 0x0f},
}

var tqntzPalettePico8 = []tqntzRGB{
	{0x00, 0x00, 0x00},
	{0x1d, 0x2b, 0x53},
	{0x7e, 0x25, 0x53},
	{0x00, 0x87, 0x51},
	{0xab, 0x52, 0x36},
	{0x5f, 0x57, 0x4f},
	{0xc2, 0xc3, 0xc7},
	{0xff, 0xf1, 0xe8},
	{0xff, 0x00, 0x4d},
	{0xff, 0xa3, 0x00},
	{0xff, 0xec, 0x27},
	{0x00, 0xe4, 0x36},
	{0x29, 0xad, 0xff},
	{0x83, 0x76, 0x9c},
	{0xff, 0x77, 0xa8},
	{0xff, 0xcc, 0xaa},
}

var tqntzPaletteCGA = []tqntzRGB{
	{0x00, 0x00, 0x00},
	{0x55, 0xff, 0xff},
	{0xff, 0x55, 0xff},
	{0xff, 0xff, 0xff},
}

// TexQuantize reduces img to an optimal N-color palette via deterministic
// median-cut quantization or maps it to a preset/custom retro palette with
// optional ordered Bayer or Floyd-Steinberg dithering, preserving transparency.
func TexQuantize(img image.Image, opts TexQuantizeOptions) (*image.NRGBA, TexQuantizeReport, error) {
	if img == nil {
		return nil, TexQuantizeReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexQuantizeReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tqntzResolveOptions(opts)
	if err != nil {
		return nil, TexQuantizeReport{}, err
	}

	// Build frequency histogram of opaque pixels (alpha >= alphaThreshold).
	hist := make(map[uint32]int)
	for y := range h {
		row := y * in.Stride
		for x := range w {
			off := row + x*4
			if in.Pix[off+3] >= cfg.alphaThreshold {
				c := tqntzRGB{r: in.Pix[off+0], g: in.Pix[off+1], b: in.Pix[off+2]}
				hist[c.key()]++
			}
		}
	}
	uniqueBefore := len(hist)

	palette, requestedColors := tqntzBuildPalette(cfg, hist)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	switch cfg.dither {
	case TexQuantizeDitherNone:
		tqntzApplyNone(in, out, w, h, palette, cfg)
	case TexQuantizeDitherBayer4:
		tqntzApplyBayer4(in, out, w, h, palette, cfg)
	case TexQuantizeDitherFloyd:
		tqntzApplyFloyd(in, out, w, h, palette, cfg)
	}

	uniqueAfterMap := make(map[uint32]struct{})
	errSum := 0.0
	activeCount := 0
	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4
			if in.Pix[sOff+3] < cfg.alphaThreshold {
				continue
			}
			activeCount++
			outC := tqntzRGB{r: out.Pix[dOff+0], g: out.Pix[dOff+1], b: out.Pix[dOff+2]}
			uniqueAfterMap[outC.key()] = struct{}{}

			dr := (float64(out.Pix[dOff+0]) - float64(in.Pix[sOff+0])) / 255.0
			dg := (float64(out.Pix[dOff+1]) - float64(in.Pix[sOff+1])) / 255.0
			db := (float64(out.Pix[dOff+2]) - float64(in.Pix[sOff+2])) / 255.0
			errSum += math.Sqrt((dr*dr + dg*dg + db*db) / 3.0)
		}
	}

	meanErr := 0.0
	if activeCount > 0 {
		meanErr = tqntzRound6(errSum / float64(activeCount))
	}

	hexPalette := make([]string, len(palette))
	for i, c := range palette {
		hexPalette[i] = c.hex()
	}

	report := TexQuantizeReport{
		Width:              w,
		Height:             h,
		Preset:             cfg.preset,
		Dither:             cfg.dither,
		RequestedColors:    requestedColors,
		UniqueColorsBefore: uniqueBefore,
		UniqueColorsAfter:  len(uniqueAfterMap),
		Palette:            hexPalette,
		MeanRGBError:       meanErr,
	}
	return out, report, nil
}

// TexQuantizeFile reads an input image from inPath, applies TexQuantize, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func TexQuantizeFile(inPath, outPath string, opts TexQuantizeOptions) (TexQuantizeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexQuantizeReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexQuantizeReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tqntzResolveOptions(opts); err != nil {
		return TexQuantizeReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexQuantizeReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexQuantizeReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexQuantizeReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexQuantize(src, opts)
	if err != nil {
		return TexQuantizeReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexQuantizeReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexQuantizeReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tqntzResolveOptions(opts TexQuantizeOptions) (tqntzResolved, error) {
	colors := opts.Colors
	if !opts.ColorsSet && colors == 0 {
		colors = tqntzDefaultColors
	}
	if colors < tqntzMinColors || colors > tqntzMaxColors {
		return tqntzResolved{}, fmt.Errorf("media: colors must be between %d and %d, got %d", tqntzMinColors, tqntzMaxColors, colors)
	}

	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = TexQuantizePresetMedianCut
	}
	switch preset {
	case TexQuantizePresetMedianCut,
		TexQuantizePresetGameBoy,
		TexQuantizePresetPico8,
		TexQuantizePresetCGA,
		TexQuantizePresetGrayscale,
		TexQuantizePresetCustom:
	default:
		return tqntzResolved{}, fmt.Errorf("media: unknown preset %q (want median-cut, gameboy, pico8, cga, grayscale, or custom)", opts.Preset)
	}

	var customPalette []tqntzRGB
	if preset == TexQuantizePresetCustom {
		parsed, err := tqntzParsePalette(opts.Palette)
		if err != nil {
			return tqntzResolved{}, err
		}
		customPalette = parsed
	}

	dither := strings.ToLower(strings.TrimSpace(opts.Dither))
	if dither == "" {
		dither = TexQuantizeDitherNone
	}
	switch dither {
	case TexQuantizeDitherNone, TexQuantizeDitherBayer4, TexQuantizeDitherFloyd:
	default:
		return tqntzResolved{}, fmt.Errorf("media: unknown dither %q (want none, bayer4, or floyd)", opts.Dither)
	}

	ditherStrength := opts.DitherStrength
	if !opts.DitherStrengthSet && ditherStrength == 0 {
		ditherStrength = tqntzDefaultDitherStrength
	}
	if math.IsNaN(ditherStrength) || math.IsInf(ditherStrength, 0) || ditherStrength < 0 || ditherStrength > 1 {
		return tqntzResolved{}, fmt.Errorf("media: dither-strength must be in [0, 1], got %v", ditherStrength)
	}

	alphaThreshold := opts.AlphaThreshold
	if !opts.AlphaThresholdSet && alphaThreshold == 0 {
		alphaThreshold = tqntzDefaultAlphaThreshold
	}
	if alphaThreshold < 0 || alphaThreshold > 255 {
		return tqntzResolved{}, fmt.Errorf("media: alpha-threshold must be between 0 and 255, got %d", alphaThreshold)
	}

	return tqntzResolved{
		colors:         colors,
		preset:         preset,
		dither:         dither,
		ditherStrength: ditherStrength,
		alphaThreshold: uint8(alphaThreshold),
		binaryAlpha:    opts.BinaryAlpha,
		customPalette:  customPalette,
	}, nil
}

func tqntzParsePalette(raw string) ([]tqntzRGB, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("media: custom preset requires a non-empty comma-separated #RRGGBB palette")
	}
	parts := strings.Split(trimmed, ",")
	if len(parts) > tqntzMaxColors {
		return nil, fmt.Errorf("media: custom palette has %d colors (max %d)", len(parts), tqntzMaxColors)
	}
	entries := make([]tqntzRGB, 0, len(parts))
	for _, p := range parts {
		token := strings.TrimSpace(p)
		if len(token) != 7 || token[0] != '#' {
			return nil, fmt.Errorf("media: invalid hex color %q (want #RRGGBB)", token)
		}
		v, err := strconv.ParseUint(token[1:], 16, 32)
		if err != nil {
			return nil, fmt.Errorf("media: invalid hex color %q (want #RRGGBB)", token)
		}
		entries = append(entries, tqntzRGB{
			r: uint8((v >> 16) & 0xff),
			g: uint8((v >> 8) & 0xff),
			b: uint8(v & 0xff),
		})
	}
	return tqntzSortUnique(entries), nil
}

func tqntzBuildPalette(cfg tqntzResolved, hist map[uint32]int) ([]tqntzRGB, int) {
	switch cfg.preset {
	case TexQuantizePresetGameBoy:
		pal := tqntzSortUnique(tqntzPaletteGameBoy)
		return pal, len(pal)
	case TexQuantizePresetPico8:
		pal := tqntzSortUnique(tqntzPalettePico8)
		return pal, len(pal)
	case TexQuantizePresetCGA:
		pal := tqntzSortUnique(tqntzPaletteCGA)
		return pal, len(pal)
	case TexQuantizePresetGrayscale:
		pal := make([]tqntzRGB, cfg.colors)
		for i := range cfg.colors {
			v := uint8(math.Round(float64(i) * 255.0 / float64(cfg.colors-1)))
			pal[i] = tqntzRGB{r: v, g: v, b: v}
		}
		return tqntzSortUnique(pal), cfg.colors
	case TexQuantizePresetCustom:
		return cfg.customPalette, len(cfg.customPalette)
	default:
		// Median-Cut quantization over pixels with alpha >= alphaThreshold.
		pal := tqntzMedianCut(hist, cfg.colors)
		return pal, cfg.colors
	}
}

func tqntzMedianCut(hist map[uint32]int, target int) []tqntzRGB {
	if len(hist) == 0 {
		return []tqntzRGB{{0, 0, 0}}
	}

	entries := make([]tqntzColorCount, 0, len(hist))
	for k, cnt := range hist {
		entries = append(entries, tqntzColorCount{
			rgb: tqntzRGB{
				r: uint8((k >> 16) & 0xff),
				g: uint8((k >> 8) & 0xff),
				b: uint8(k & 0xff),
			},
			count: cnt,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].rgb.key() < entries[j].rgb.key()
	})

	if len(entries) <= target {
		pal := make([]tqntzRGB, len(entries))
		for i, e := range entries {
			pal[i] = e.rgb
		}
		return pal
	}

	buckets := []tqntzBucket{tqntzMakeBucket(entries)}
	for len(buckets) < target {
		bestIdx := -1
		bestSpan := 0
		bestCount := -1
		bestKey := uint32(0xffffffff)

		for i, b := range buckets {
			if len(b.entries) <= 1 {
				continue
			}
			span := b.maxSpan()
			if span == 0 {
				continue
			}
			firstKey := b.entries[0].rgb.key()
			if span > bestSpan ||
				(span == bestSpan && b.count > bestCount) ||
				(span == bestSpan && b.count == bestCount && firstKey < bestKey) {
				bestIdx = i
				bestSpan = span
				bestCount = b.count
				bestKey = firstKey
			}
		}
		if bestIdx < 0 {
			break
		}

		b := buckets[bestIdx]
		ch := b.widestChannel()
		sort.Slice(b.entries, func(i, j int) bool {
			var vi, vj uint8
			switch ch {
			case 0:
				vi, vj = b.entries[i].rgb.r, b.entries[j].rgb.r
			case 1:
				vi, vj = b.entries[i].rgb.g, b.entries[j].rgb.g
			default:
				vi, vj = b.entries[i].rgb.b, b.entries[j].rgb.b
			}
			if vi != vj {
				return vi < vj
			}
			return b.entries[i].rgb.key() < b.entries[j].rgb.key()
		})

		half := b.count / 2
		acc := 0
		split := 1
		for i := range b.entries {
			acc += b.entries[i].count
			if acc >= half {
				split = i + 1
				break
			}
		}
		if split < 1 {
			split = 1
		}
		if split >= len(b.entries) {
			split = len(b.entries) - 1
		}

		left := tqntzMakeBucket(b.entries[:split])
		right := tqntzMakeBucket(b.entries[split:])
		buckets[bestIdx] = left
		buckets = append(buckets, right)
	}

	pal := make([]tqntzRGB, 0, len(buckets))
	for _, b := range buckets {
		var sumR, sumG, sumB int64
		for _, e := range b.entries {
			c := int64(e.count)
			sumR += int64(e.rgb.r) * c
			sumG += int64(e.rgb.g) * c
			sumB += int64(e.rgb.b) * c
		}
		denom := float64(b.count)
		pal = append(pal, tqntzRGB{
			r: tqntzClampU8(math.Round(float64(sumR) / denom)),
			g: tqntzClampU8(math.Round(float64(sumG) / denom)),
			b: tqntzClampU8(math.Round(float64(sumB) / denom)),
		})
	}
	return tqntzSortUnique(pal)
}

func tqntzMakeBucket(entries []tqntzColorCount) tqntzBucket {
	b := tqntzBucket{
		entries: entries,
		minR:    255,
		minG:    255,
		minB:    255,
	}
	for _, e := range entries {
		b.count += e.count
		if e.rgb.r < b.minR {
			b.minR = e.rgb.r
		}
		if e.rgb.r > b.maxR {
			b.maxR = e.rgb.r
		}
		if e.rgb.g < b.minG {
			b.minG = e.rgb.g
		}
		if e.rgb.g > b.maxG {
			b.maxG = e.rgb.g
		}
		if e.rgb.b < b.minB {
			b.minB = e.rgb.b
		}
		if e.rgb.b > b.maxB {
			b.maxB = e.rgb.b
		}
	}
	return b
}

func (b tqntzBucket) maxSpan() int {
	sr := int(b.maxR) - int(b.minR)
	sg := int(b.maxG) - int(b.minG)
	sb := int(b.maxB) - int(b.minB)
	m := sr
	if sg > m {
		m = sg
	}
	if sb > m {
		m = sb
	}
	return m
}

// widestChannel returns 0 for R, 1 for G, 2 for B, breaking ties G > R > B.
func (b tqntzBucket) widestChannel() int {
	sr := int(b.maxR) - int(b.minR)
	sg := int(b.maxG) - int(b.minG)
	sb := int(b.maxB) - int(b.minB)
	if sg >= sr && sg >= sb {
		return 1
	}
	if sr >= sb {
		return 0
	}
	return 2
}

func tqntzSortUnique(in []tqntzRGB) []tqntzRGB {
	out := make([]tqntzRGB, len(in))
	copy(out, in)
	sort.Slice(out, func(i, j int) bool {
		return out[i].key() < out[j].key()
	})
	uniq := out[:0]
	for i, c := range out {
		if i == 0 || c != out[i-1] {
			uniq = append(uniq, c)
		}
	}
	return uniq
}

func tqntzNearest(r, g, b float64, palette []tqntzRGB) tqntzRGB {
	best := palette[0]
	bestDist := math.MaxFloat64
	for _, c := range palette {
		dr := r - float64(c.r)
		dg := g - float64(c.g)
		db := b - float64(c.b)
		// Perceptually weighted RGB distance with deterministic tie-breaking by sorted palette order.
		d := 2.0*dr*dr + 4.0*dg*dg + 3.0*db*db
		if d < bestDist {
			bestDist = d
			best = c
			if d == 0 {
				break
			}
		}
	}
	return best
}

func tqntzResolveAlpha(a uint8, cfg tqntzResolved) (uint8, bool) {
	if cfg.binaryAlpha {
		if a >= cfg.alphaThreshold {
			return 255, false
		}
		return 0, true
	}
	if a == 0 {
		return 0, true
	}
	return a, false
}

func tqntzApplyNone(in, out *image.NRGBA, w, h int, palette []tqntzRGB, cfg tqntzResolved) {
	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4
			outA, transparent := tqntzResolveAlpha(in.Pix[sOff+3], cfg)
			if transparent {
				out.Pix[dOff+0] = 0
				out.Pix[dOff+1] = 0
				out.Pix[dOff+2] = 0
				out.Pix[dOff+3] = 0
				continue
			}
			c := tqntzNearest(float64(in.Pix[sOff+0]), float64(in.Pix[sOff+1]), float64(in.Pix[sOff+2]), palette)
			out.Pix[dOff+0] = c.r
			out.Pix[dOff+1] = c.g
			out.Pix[dOff+2] = c.b
			out.Pix[dOff+3] = outA
		}
	}
}

func tqntzApplyBayer4(in, out *image.NRGBA, w, h int, palette []tqntzRGB, cfg tqntzResolved) {
	spread := (255.0 / math.Max(1.0, math.Cbrt(float64(len(palette))))) * cfg.ditherStrength
	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		by := y & 3
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4
			outA, transparent := tqntzResolveAlpha(in.Pix[sOff+3], cfg)
			if transparent {
				out.Pix[dOff+0] = 0
				out.Pix[dOff+1] = 0
				out.Pix[dOff+2] = 0
				out.Pix[dOff+3] = 0
				continue
			}
			bias := ((float64(tqntzBayer4[by][x&3])+0.5)/16.0 - 0.5) * spread
			r := tqntzClamp255(float64(in.Pix[sOff+0]) + bias)
			g := tqntzClamp255(float64(in.Pix[sOff+1]) + bias)
			b := tqntzClamp255(float64(in.Pix[sOff+2]) + bias)
			c := tqntzNearest(r, g, b, palette)
			out.Pix[dOff+0] = c.r
			out.Pix[dOff+1] = c.g
			out.Pix[dOff+2] = c.b
			out.Pix[dOff+3] = outA
		}
	}
}

func tqntzApplyFloyd(in, out *image.NRGBA, w, h int, palette []tqntzRGB, cfg tqntzResolved) {
	n := w * h
	bufR := make([]float64, n)
	bufG := make([]float64, n)
	bufB := make([]float64, n)
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			sOff := sRow + x*4
			idx := row + x
			bufR[idx] = float64(in.Pix[sOff+0])
			bufG[idx] = float64(in.Pix[sOff+1])
			bufB[idx] = float64(in.Pix[sOff+2])
		}
	}

	strength := cfg.ditherStrength
	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w

		xStart, xEnd, step := 0, w, 1
		if y%2 == 1 {
			xStart, xEnd, step = w-1, -1, -1
		}

		for x := xStart; x != xEnd; x += step {
			sOff := sRow + x*4
			dOff := dRow + x*4
			outA, transparent := tqntzResolveAlpha(in.Pix[sOff+3], cfg)
			if transparent {
				out.Pix[dOff+0] = 0
				out.Pix[dOff+1] = 0
				out.Pix[dOff+2] = 0
				out.Pix[dOff+3] = 0
				continue
			}

			idx := row + x
			oldR := tqntzClamp255(bufR[idx])
			oldG := tqntzClamp255(bufG[idx])
			oldB := tqntzClamp255(bufB[idx])
			c := tqntzNearest(oldR, oldG, oldB, palette)

			out.Pix[dOff+0] = c.r
			out.Pix[dOff+1] = c.g
			out.Pix[dOff+2] = c.b
			out.Pix[dOff+3] = outA

			if strength == 0 || in.Pix[sOff+3] < cfg.alphaThreshold {
				continue
			}

			errR := (oldR - float64(c.r)) * strength
			errG := (oldG - float64(c.g)) * strength
			errB := (oldB - float64(c.b)) * strength

			// Serpentine Floyd-Steinberg weights:
			//       *    7/16
			// 3/16 5/16  1/16  (mirrored horizontally on odd rows)
			nx := x + step
			if nx >= 0 && nx < w {
				ni := row + nx
				bufR[ni] += errR * (7.0 / 16.0)
				bufG[ni] += errG * (7.0 / 16.0)
				bufB[ni] += errB * (7.0 / 16.0)
			}
			if y+1 < h {
				nextRow := (y + 1) * w
				px := x - step
				if px >= 0 && px < w {
					ni := nextRow + px
					bufR[ni] += errR * (3.0 / 16.0)
					bufG[ni] += errG * (3.0 / 16.0)
					bufB[ni] += errB * (3.0 / 16.0)
				}
				{
					ni := nextRow + x
					bufR[ni] += errR * (5.0 / 16.0)
					bufG[ni] += errG * (5.0 / 16.0)
					bufB[ni] += errB * (5.0 / 16.0)
				}
				if nx >= 0 && nx < w {
					ni := nextRow + nx
					bufR[ni] += errR * (1.0 / 16.0)
					bufG[ni] += errG * (1.0 / 16.0)
					bufB[ni] += errB * (1.0 / 16.0)
				}
			}
		}
	}
}

func tqntzClamp255(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func tqntzClampU8(v float64) uint8 {
	return uint8(tqntzClamp255(v))
}

func tqntzRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
