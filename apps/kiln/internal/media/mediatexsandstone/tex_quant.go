package mediatexsandstone

import (
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexQuantPalette names a texture color quantization palette mode.
type TexQuantPalette string

const (
	TexQuantPaletteMedianCut TexQuantPalette = "median-cut"
	TexQuantPaletteGameBoy   TexQuantPalette = "gameboy"
	TexQuantPalettePico8     TexQuantPalette = "pico8"
	TexQuantPaletteNES       TexQuantPalette = "nes"
	TexQuantPaletteCGA       TexQuantPalette = "cga"
	TexQuantPaletteC64       TexQuantPalette = "c64"
	TexQuantPalettePS15Bit   TexQuantPalette = "ps1-5bit"
)

// TexQuantDither names a dithering algorithm applied during texture quantization.
type TexQuantDither string

const (
	TexQuantDitherNone   TexQuantDither = "none"
	TexQuantDitherBayer4 TexQuantDither = "bayer4"
	TexQuantDitherBayer8 TexQuantDither = "bayer8"
	TexQuantDitherFloyd  TexQuantDither = "floyd"
)

// ListTexQuantPalettes returns all supported quantization palettes in deterministic order.
func ListTexQuantPalettes() []TexQuantPalette {
	return []TexQuantPalette{
		TexQuantPaletteMedianCut,
		TexQuantPaletteGameBoy,
		TexQuantPalettePico8,
		TexQuantPaletteNES,
		TexQuantPaletteCGA,
		TexQuantPaletteC64,
		TexQuantPalettePS15Bit,
	}
}

// ParseTexQuantPalette parses a quantization palette name.
func ParseTexQuantPalette(s string) (TexQuantPalette, error) {
	p := TexQuantPalette(strings.ToLower(strings.TrimSpace(s)))
	switch p {
	case TexQuantPaletteMedianCut,
		TexQuantPaletteGameBoy,
		TexQuantPalettePico8,
		TexQuantPaletteNES,
		TexQuantPaletteCGA,
		TexQuantPaletteC64,
		TexQuantPalettePS15Bit:
		return p, nil
	default:
		return "", fmt.Errorf("unknown palette %q (want median-cut, gameboy, pico8, nes, cga, c64 or ps1-5bit)", s)
	}
}

// ListTexQuantDithers returns all supported dithering modes in deterministic order.
func ListTexQuantDithers() []TexQuantDither {
	return []TexQuantDither{
		TexQuantDitherNone,
		TexQuantDitherBayer4,
		TexQuantDitherBayer8,
		TexQuantDitherFloyd,
	}
}

// ParseTexQuantDither parses a dithering mode name.
func ParseTexQuantDither(s string) (TexQuantDither, error) {
	d := TexQuantDither(strings.ToLower(strings.TrimSpace(s)))
	switch d {
	case TexQuantDitherNone, TexQuantDitherBayer4, TexQuantDitherBayer8, TexQuantDitherFloyd:
		return d, nil
	default:
		return "", fmt.Errorf("unknown dither %q (want none, bayer4, bayer8 or floyd)", s)
	}
}

// TexQuantOptions configures QuantizeTextureImage and QuantizeTextureFile.
// Use DefaultTexQuantOptions when overriding boolean or float defaults to zero
// (such as Strength: 0 or PreserveAlpha: false); a bare zero-value TexQuantOptions{}
// defaults to median-cut (16 colors), bayer4 dithering at strength 1.0, with alpha preserved.
type TexQuantOptions struct {
	Palette          TexQuantPalette
	Colors           int
	Dither           TexQuantDither
	Strength         float64
	StrengthSet      bool
	PreserveAlpha    bool
	PreserveAlphaSet bool
}

// DefaultTexQuantOptions returns quantization options with all defaults explicitly set.
func DefaultTexQuantOptions() TexQuantOptions {
	return TexQuantOptions{
		Palette:          TexQuantPaletteMedianCut,
		Colors:           16,
		Dither:           TexQuantDitherBayer4,
		Strength:         1.0,
		StrengthSet:      true,
		PreserveAlpha:    true,
		PreserveAlphaSet: true,
	}
}

// TexQuantReport summarizes a texture quantization pass.
type TexQuantReport struct {
	Input              string   `json:"input,omitempty"`
	Output             string   `json:"output,omitempty"`
	Palette            string   `json:"palette"`
	Dither             string   `json:"dither"`
	Width              int      `json:"width"`
	Height             int      `json:"height"`
	UniqueColorsBefore int      `json:"uniqueColorsBefore"`
	UniqueColorsAfter  int      `json:"uniqueColorsAfter"`
	PaletteHex         []string `json:"paletteHex"`
}

type tqntRGB struct {
	r, g, b uint8
}

type tqntColorCount struct {
	c     tqntRGB
	count int
}

type tqntResolved struct {
	palette       TexQuantPalette
	colors        int
	dither        TexQuantDither
	strength      float64
	preserveAlpha bool
}

var tqntPresetPalettes = map[TexQuantPalette][]tqntRGB{
	TexQuantPaletteGameBoy: {
		{15, 56, 15},   // #0F380F
		{48, 98, 48},   // #306230
		{139, 172, 15}, // #8BAC0F
		{155, 188, 15}, // #9BBC0F
	},
	TexQuantPalettePico8: {
		{0, 0, 0},       // #000000
		{29, 43, 83},    // #1D2B53
		{126, 37, 83},   // #7E2553
		{0, 135, 81},    // #008751
		{171, 82, 54},   // #AB5236
		{95, 87, 79},    // #5F574F
		{194, 195, 199}, // #C2C3C7
		{255, 241, 232}, // #FFF1E8
		{255, 0, 77},    // #FF004D
		{255, 163, 0},   // #FFA300
		{255, 236, 39},  // #FFEC27
		{0, 228, 54},    // #00E436
		{41, 173, 255},  // #29ADFF
		{131, 118, 156}, // #83769C
		{255, 119, 168}, // #FF77A8
		{255, 204, 170}, // #FFCCAA
	},
	TexQuantPaletteNES: {
		{0, 0, 0},       // #000000
		{252, 252, 252}, // #FCFCFC
		{124, 124, 124}, // #7C7C7C
		{188, 188, 188}, // #BCBCBC
		{168, 16, 0},    // #A81000
		{248, 56, 0},    // #F83800
		{228, 92, 16},   // #E45C10
		{248, 184, 0},   // #F8B800
		{0, 168, 0},     // #00A800
		{88, 216, 84},   // #58D854
		{0, 120, 248},   // #0078F8
		{60, 188, 252},  // #3CBCFC
		{0, 0, 188},     // #0000BC
		{104, 68, 252},  // #6844FC
		{216, 0, 204},   // #D800CC
		{248, 120, 248}, // #F878F8
	},
	TexQuantPaletteCGA: {
		{0, 0, 0},       // #000000
		{85, 255, 255},  // #55FFFF
		{255, 85, 255},  // #FF55FF
		{255, 255, 255}, // #FFFFFF
	},
	TexQuantPaletteC64: {
		{0, 0, 0},       // #000000
		{255, 255, 255}, // #FFFFFF
		{136, 57, 50},   // #883932
		{103, 182, 189}, // #67B6BD
		{139, 63, 150},  // #8B3F96
		{85, 160, 73},   // #55A049
		{64, 49, 141},   // #40318D
		{191, 206, 114}, // #BFCE72
		{139, 84, 41},   // #8B5429
		{87, 66, 0},     // #574200
		{184, 105, 98},  // #B86962
		{80, 80, 80},    // #505050
		{120, 120, 120}, // #787878
		{148, 224, 137}, // #94E089
		{120, 105, 196}, // #7869C4
		{159, 159, 159}, // #9F9F9F
	},
}

var tqntBayer4 = [4][4]int{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

var tqntBayer8 = [8][8]int{
	{0, 32, 8, 40, 2, 34, 10, 42},
	{48, 16, 56, 24, 50, 18, 58, 26},
	{12, 44, 4, 36, 14, 46, 6, 38},
	{60, 28, 52, 20, 62, 30, 54, 22},
	{3, 35, 11, 43, 1, 33, 9, 41},
	{51, 19, 59, 27, 49, 17, 57, 25},
	{15, 47, 7, 39, 13, 45, 5, 37},
	{63, 31, 55, 23, 61, 29, 53, 21},
}

// QuantizeTextureImage quantizes src to a reduced or retro console palette with optional
// ordered Bayer or Floyd-Steinberg dithering using deterministic CPU math.
func QuantizeTextureImage(src image.Image, opts TexQuantOptions) (*image.NRGBA, TexQuantReport, error) {
	if src == nil {
		return nil, TexQuantReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexQuantReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tqntResolveOptions(opts)
	if err != nil {
		return nil, TexQuantReport{}, err
	}

	uniqueBefore := tqntCountUniqueRGB(in)

	var palette []tqntRGB
	isPS1 := cfg.palette == TexQuantPalettePS15Bit
	if !isPS1 {
		if cfg.palette == TexQuantPaletteMedianCut {
			palette = tqntMedianCut(in, cfg.colors)
		} else {
			srcPal := tqntPresetPalettes[cfg.palette]
			palette = make([]tqntRGB, len(srcPal))
			copy(palette, srcPal)
		}
	}

	out := tqntApplyQuantize(in, palette, isPS1, cfg)
	uniqueAfter := tqntCountUniqueRGB(out)

	var paletteHex []string
	if isPS1 {
		paletteHex = tqntUniqueRGBHex(out, 256)
	} else {
		paletteHex = make([]string, len(palette))
		for i, c := range palette {
			paletteHex[i] = tqntFormatHex(c)
		}
	}

	report := TexQuantReport{
		Palette:            string(cfg.palette),
		Dither:             string(cfg.dither),
		Width:              w,
		Height:             h,
		UniqueColorsBefore: uniqueBefore,
		UniqueColorsAfter:  uniqueAfter,
		PaletteHex:         paletteHex,
	}
	return out, report, nil
}

// QuantizeTextureFile reads a PNG or JPEG texture from inPath, applies QuantizeTextureImage,
// and atomically writes the quantized result as PNG or JPEG (based on outPath extension) to outPath.
func QuantizeTextureFile(inPath, outPath string, opts TexQuantOptions) (TexQuantReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexQuantReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexQuantReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tqntResolveOptions(opts); err != nil {
		return TexQuantReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexQuantReport{}, fmt.Errorf("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexQuantReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexQuantReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := QuantizeTextureImage(src, opts)
	if err != nil {
		return TexQuantReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexQuantReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}

	switch ext {
	case ".jpg", ".jpeg":
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, outImg, &jpeg.Options{Quality: 92})
		})
	default:
		err = mediaexr.WritePNG(outPath, outImg)
	}
	if err != nil {
		return TexQuantReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tqntResolveOptions(opts TexQuantOptions) (tqntResolved, error) {
	pal := opts.Palette
	if strings.TrimSpace(string(pal)) == "" {
		pal = TexQuantPaletteMedianCut
	} else {
		var err error
		pal, err = ParseTexQuantPalette(string(pal))
		if err != nil {
			return tqntResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	colors := opts.Colors
	if colors == 0 {
		colors = 16
	}
	if colors < 2 || colors > 256 {
		return tqntResolved{}, fmt.Errorf("media: colors must be between 2 and 256, got %d", colors)
	}

	dither := opts.Dither
	if strings.TrimSpace(string(dither)) == "" {
		dither = TexQuantDitherBayer4
	} else {
		var err error
		dither, err = ParseTexQuantDither(string(dither))
		if err != nil {
			return tqntResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = 1.0
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
		return tqntResolved{}, fmt.Errorf("media: strength must be between 0 and 1, got %v", strength)
	}

	preserveAlpha := opts.PreserveAlpha
	if !opts.PreserveAlphaSet && !preserveAlpha {
		preserveAlpha = true
	}

	return tqntResolved{
		palette:       pal,
		colors:        colors,
		dither:        dither,
		strength:      strength,
		preserveAlpha: preserveAlpha,
	}, nil
}

func tqntCountUniqueRGB(img *image.NRGBA) int {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	seen := make(map[uint32]struct{}, 256)
	for y := range h {
		row := y * img.Stride
		for x := range w {
			po := row + x*4
			key := uint32(img.Pix[po+0])<<16 | uint32(img.Pix[po+1])<<8 | uint32(img.Pix[po+2])
			seen[key] = struct{}{}
		}
	}
	return len(seen)
}

func tqntUniqueRGBHex(img *image.NRGBA, limit int) []string {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	seen := make(map[uint32]struct{}, 256)
	for y := range h {
		row := y * img.Stride
		for x := range w {
			po := row + x*4
			key := uint32(img.Pix[po+0])<<16 | uint32(img.Pix[po+1])<<8 | uint32(img.Pix[po+2])
			seen[key] = struct{}{}
		}
	}
	keys := make([]uint32, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	if limit > 0 && len(keys) > limit {
		keys = keys[:limit]
	}
	hexes := make([]string, len(keys))
	for i, k := range keys {
		hexes[i] = tqntFormatHex(tqntRGB{
			r: uint8((k >> 16) & 0xff),
			g: uint8((k >> 8) & 0xff),
			b: uint8(k & 0xff),
		})
	}
	return hexes
}

func tqntFormatHex(c tqntRGB) string {
	return fmt.Sprintf("#%02X%02X%02X", c.r, c.g, c.b)
}

type tqntBucket struct {
	entries    []tqntColorCount
	totalCount int
	minR, maxR uint8
	minG, maxG uint8
	minB, maxB uint8
}

func tqntMakeBucket(entries []tqntColorCount) tqntBucket {
	b := tqntBucket{
		entries: entries,
		minR:    255,
		minG:    255,
		minB:    255,
	}
	for _, e := range entries {
		b.totalCount += e.count
		if e.c.r < b.minR {
			b.minR = e.c.r
		}
		if e.c.r > b.maxR {
			b.maxR = e.c.r
		}
		if e.c.g < b.minG {
			b.minG = e.c.g
		}
		if e.c.g > b.maxG {
			b.maxG = e.c.g
		}
		if e.c.b < b.minB {
			b.minB = e.c.b
		}
		if e.c.b > b.maxB {
			b.maxB = e.c.b
		}
	}
	return b
}

func (b tqntBucket) maxRange() int {
	dr := int(b.maxR) - int(b.minR)
	dg := int(b.maxG) - int(b.minG)
	db := int(b.maxB) - int(b.minB)
	m := dr
	if dg > m {
		m = dg
	}
	if db > m {
		m = db
	}
	return m
}

func (b tqntBucket) widestChannel() int {
	dr := int(b.maxR) - int(b.minR)
	dg := int(b.maxG) - int(b.minG)
	db := int(b.maxB) - int(b.minB)
	// Prefer G, then R, then B on ties for perceptual priority.
	if dg >= dr && dg >= db {
		return 1
	}
	if dr >= db {
		return 0
	}
	return 2
}

func tqntMedianCut(img *image.NRGBA, target int) []tqntRGB {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	histOpaque := make(map[uint32]int, 256)
	histAll := make(map[uint32]int, 256)
	for y := range h {
		row := y * img.Stride
		for x := range w {
			po := row + x*4
			key := uint32(img.Pix[po+0])<<16 | uint32(img.Pix[po+1])<<8 | uint32(img.Pix[po+2])
			histAll[key]++
			if img.Pix[po+3] > 0 {
				histOpaque[key]++
			}
		}
	}
	hist := histOpaque
	if len(hist) == 0 {
		hist = histAll
	}

	entries := make([]tqntColorCount, 0, len(hist))
	for k, cnt := range hist {
		entries = append(entries, tqntColorCount{
			c: tqntRGB{
				r: uint8((k >> 16) & 0xff),
				g: uint8((k >> 8) & 0xff),
				b: uint8(k & 0xff),
			},
			count: cnt,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return tqntLessRGB(entries[i].c, entries[j].c)
	})

	if len(entries) <= target {
		pal := make([]tqntRGB, len(entries))
		for i, e := range entries {
			pal[i] = e.c
		}
		return pal
	}

	buckets := []tqntBucket{tqntMakeBucket(entries)}
	for len(buckets) < target {
		bestIdx := -1
		bestRange := -1
		for i, b := range buckets {
			if len(b.entries) <= 1 {
				continue
			}
			rng := b.maxRange()
			if bestIdx < 0 || rng > bestRange ||
				(rng == bestRange && b.totalCount > buckets[bestIdx].totalCount) ||
				(rng == bestRange && b.totalCount == buckets[bestIdx].totalCount &&
					tqntLessRGB(tqntRGB{b.minR, b.minG, b.minB}, tqntRGB{buckets[bestIdx].minR, buckets[bestIdx].minG, buckets[bestIdx].minB})) {
				bestIdx = i
				bestRange = rng
			}
		}
		if bestIdx < 0 {
			break
		}

		b := buckets[bestIdx]
		ch := b.widestChannel()
		sort.Slice(b.entries, func(i, j int) bool {
			a, c := b.entries[i].c, b.entries[j].c
			switch ch {
			case 0:
				if a.r != c.r {
					return a.r < c.r
				}
			case 1:
				if a.g != c.g {
					return a.g < c.g
				}
			default:
				if a.b != c.b {
					return a.b < c.b
				}
			}
			return tqntLessRGB(a, c)
		})

		half := b.totalCount / 2
		acc := 0
		split := 1
		for i, e := range b.entries {
			acc += e.count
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

		left := tqntMakeBucket(b.entries[:split])
		right := tqntMakeBucket(b.entries[split:])
		buckets[bestIdx] = left
		buckets = append(buckets, right)
	}

	seen := make(map[uint32]struct{}, len(buckets))
	pal := make([]tqntRGB, 0, len(buckets))
	for _, b := range buckets {
		var sumR, sumG, sumB int64
		for _, e := range b.entries {
			cnt := int64(e.count)
			sumR += int64(e.c.r) * cnt
			sumG += int64(e.c.g) * cnt
			sumB += int64(e.c.b) * cnt
		}
		tot := float64(b.totalCount)
		c := tqntRGB{
			r: tqntClampByte(math.Round(float64(sumR) / tot)),
			g: tqntClampByte(math.Round(float64(sumG) / tot)),
			b: tqntClampByte(math.Round(float64(sumB) / tot)),
		}
		key := uint32(c.r)<<16 | uint32(c.g)<<8 | uint32(c.b)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		pal = append(pal, c)
	}

	sort.Slice(pal, func(i, j int) bool {
		return tqntLessRGB(pal[i], pal[j])
	})
	return pal
}

func tqntLessRGB(a, b tqntRGB) bool {
	if a.r != b.r {
		return a.r < b.r
	}
	if a.g != b.g {
		return a.g < b.g
	}
	return a.b < b.b
}

func tqntClampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

func tqntClamp255(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// tqntExpand5Bit expands a 5-bit channel value (0..31) to 8 bits using PS1 bit replication.
func tqntExpand5Bit(q5 int) uint8 {
	if q5 < 0 {
		q5 = 0
	} else if q5 > 31 {
		q5 = 31
	}
	return uint8((q5 << 3) | (q5 >> 2))
}

func tqntQuantize5Bit(r, g, b float64) tqntRGB {
	qr := int(math.Round(tqntClamp255(r) * 31.0 / 255.0))
	qg := int(math.Round(tqntClamp255(g) * 31.0 / 255.0))
	qb := int(math.Round(tqntClamp255(b) * 31.0 / 255.0))
	return tqntRGB{
		r: tqntExpand5Bit(qr),
		g: tqntExpand5Bit(qg),
		b: tqntExpand5Bit(qb),
	}
}

func tqntNearestPalette(r, g, b float64, palette []tqntRGB) tqntRGB {
	bestIdx := 0
	bestDist := math.MaxFloat64
	for i, c := range palette {
		dr := r - float64(c.r)
		dg := g - float64(c.g)
		db := b - float64(c.b)
		// Perceptual RGB weights (2, 4, 3) keep luminance and green fidelity accurate.
		dist := 2.0*dr*dr + 4.0*dg*dg + 3.0*db*db
		if dist < bestDist {
			bestDist = dist
			bestIdx = i
		}
	}
	return palette[bestIdx]
}

func tqntOrderedSpread(paletteLen int, isPS1 bool) float64 {
	if isPS1 {
		return 255.0 / 31.0
	}
	if paletteLen < 2 {
		return 0
	}
	spread := (255.0 / math.Cbrt(float64(paletteLen))) * 0.5
	if spread < 16.0 {
		return 16.0
	}
	if spread > 96.0 {
		return 96.0
	}
	return spread
}

func tqntApplyQuantize(in *image.NRGBA, palette []tqntRGB, isPS1 bool, cfg tqntResolved) *image.NRGBA {
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	if cfg.dither == TexQuantDitherFloyd && cfg.strength > 0 {
		buf := make([]float64, w*h*3)
		for y := range h {
			so := y * in.Stride
			rowOff := y * w * 3
			for x := range w {
				po := so + x*4
				bi := rowOff + x*3
				buf[bi+0] = float64(in.Pix[po+0])
				buf[bi+1] = float64(in.Pix[po+1])
				buf[bi+2] = float64(in.Pix[po+2])
			}
		}

		for y := range h {
			so := y * in.Stride
			do := y * out.Stride
			rowOff := y * w * 3
			for x := range w {
				bi := rowOff + x*3
				r := tqntClamp255(buf[bi+0])
				g := tqntClamp255(buf[bi+1])
				b := tqntClamp255(buf[bi+2])

				var q tqntRGB
				if isPS1 {
					q = tqntQuantize5Bit(r, g, b)
				} else {
					q = tqntNearestPalette(r, g, b, palette)
				}

				qo := do + x*4
				out.Pix[qo+0] = q.r
				out.Pix[qo+1] = q.g
				out.Pix[qo+2] = q.b
				if cfg.preserveAlpha {
					out.Pix[qo+3] = in.Pix[so+x*4+3]
				} else {
					out.Pix[qo+3] = 255
				}

				er := (r - float64(q.r)) * cfg.strength
				eg := (g - float64(q.g)) * cfg.strength
				eb := (b - float64(q.b)) * cfg.strength

				if x+1 < w {
					ni := bi + 3
					buf[ni+0] += er * (7.0 / 16.0)
					buf[ni+1] += eg * (7.0 / 16.0)
					buf[ni+2] += eb * (7.0 / 16.0)
				}
				if y+1 < h {
					nextRow := (y + 1) * w * 3
					if x > 0 {
						ni := nextRow + (x-1)*3
						buf[ni+0] += er * (3.0 / 16.0)
						buf[ni+1] += eg * (3.0 / 16.0)
						buf[ni+2] += eb * (3.0 / 16.0)
					}
					ni := nextRow + x*3
					buf[ni+0] += er * (5.0 / 16.0)
					buf[ni+1] += eg * (5.0 / 16.0)
					buf[ni+2] += eb * (5.0 / 16.0)
					if x+1 < w {
						ni2 := nextRow + (x+1)*3
						buf[ni2+0] += er * (1.0 / 16.0)
						buf[ni2+1] += eg * (1.0 / 16.0)
						buf[ni2+2] += eb * (1.0 / 16.0)
					}
				}
			}
		}
		return out
	}

	spread := tqntOrderedSpread(len(palette), isPS1) * cfg.strength
	for y := range h {
		so := y * in.Stride
		do := y * out.Stride
		for x := range w {
			po := so + x*4
			r := float64(in.Pix[po+0])
			g := float64(in.Pix[po+1])
			b := float64(in.Pix[po+2])

			if cfg.strength > 0 {
				var threshold float64
				switch cfg.dither {
				case TexQuantDitherBayer4:
					threshold = (float64(tqntBayer4[y&3][x&3])+0.5)/16.0 - 0.5
				case TexQuantDitherBayer8:
					threshold = (float64(tqntBayer8[y&7][x&7])+0.5)/64.0 - 0.5
				}
				if threshold != 0 {
					delta := threshold * spread
					r = tqntClamp255(r + delta)
					g = tqntClamp255(g + delta)
					b = tqntClamp255(b + delta)
				}
			}

			var q tqntRGB
			if isPS1 {
				q = tqntQuantize5Bit(r, g, b)
			} else {
				q = tqntNearestPalette(r, g, b, palette)
			}

			qo := do + x*4
			out.Pix[qo+0] = q.r
			out.Pix[qo+1] = q.g
			out.Pix[qo+2] = q.b
			if cfg.preserveAlpha {
				out.Pix[qo+3] = in.Pix[po+3]
			} else {
				out.Pix[qo+3] = 255
			}
		}
	}
	return out
}
