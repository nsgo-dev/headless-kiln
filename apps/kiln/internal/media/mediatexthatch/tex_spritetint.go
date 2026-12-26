package mediatexthatch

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexSpriteTintOptions configures TexSpriteTint and TexSpriteTintFile.
//
// When Preset is a named status-effect preset (anything other than "" or
// "custom"), empty Blend/Color and unset Strength/AlphaScale inherit the
// preset's defaults. Set StrengthSet or AlphaScaleSet to explicitly override
// those fields to 0.
type TexSpriteTintOptions struct {
	Preset        string
	Blend         string
	Color         string
	Strength      float64
	StrengthSet   bool
	AlphaScale    float64
	AlphaScaleSet bool
}

// DefaultTexSpriteTintOptions returns custom sprite-tint options with all
// defaults explicitly set.
func DefaultTexSpriteTintOptions() TexSpriteTintOptions {
	return TexSpriteTintOptions{
		Preset:        "custom",
		Blend:         "tint",
		Color:         "#ffffff",
		Strength:      0.75,
		StrengthSet:   true,
		AlphaScale:    1.0,
		AlphaScaleSet: true,
	}
}

// TexSpriteTintReport summarizes a completed sprite status-effect tint pass.
type TexSpriteTintReport struct {
	Input         string     `json:"input,omitempty"`
	Output        string     `json:"output,omitempty"`
	Width         int        `json:"width"`
	Height        int        `json:"height"`
	Preset        string     `json:"preset"`
	Blend         string     `json:"blend"`
	Color         string     `json:"color"`
	Strength      float64    `json:"strength"`
	AlphaScale    float64    `json:"alphaScale"`
	OpaquePixels  int        `json:"opaquePixels"`
	MeanRGBBefore [3]float64 `json:"meanRGBBefore"`
	MeanRGBAfter  [3]float64 `json:"meanRGBAfter"`
}

type tsptPresetSpec struct {
	blend         string
	colorHex      string
	strength      float64
	alphaScale    float64
	saturation    float64
	contrast      float64
	highlightLift float64
	darknessScale float64
	metallicSheen float64
}

type tsptResolved struct {
	preset        string
	blend         string
	colorHex      string
	tr, tg, tb    float64
	strength      float64
	alphaScale    float64
	saturation    float64
	contrast      float64
	highlightLift float64
	darknessScale float64
	metallicSheen float64
}

// TexSpriteTintPresetColor returns the #rrggbb tint colour of the kiln texspritetint preset name, which kiln cues gives a flash of the same name.
func TexSpriteTintPresetColor(name string) (string, bool) {
	p, ok := tsptPresets[name]
	return p.colorHex, ok
}

var tsptPresets = map[string]tsptPresetSpec{
	"custom": {
		blend:         "tint",
		colorHex:      "#ffffff",
		strength:      0.75,
		alphaScale:    1.0,
		saturation:    1.0,
		contrast:      1.0,
		highlightLift: 0.0,
		darknessScale: 1.0,
		metallicSheen: 0.0,
	},
	"hit-flash": {
		blend:         "flash",
		colorHex:      "#ffffff",
		strength:      0.85,
		alphaScale:    1.0,
		saturation:    1.0,
		contrast:      1.0,
		highlightLift: 0.0,
		darknessScale: 1.0,
		metallicSheen: 0.0,
	},
	"poison": {
		blend:         "tint",
		colorHex:      "#4cd936",
		strength:      0.75,
		alphaScale:    1.0,
		saturation:    1.25,
		contrast:      1.0,
		highlightLift: 0.0,
		darknessScale: 1.0,
		metallicSheen: 0.0,
	},
	"frozen": {
		blend:         "tint",
		colorHex:      "#66d9ff",
		strength:      0.78,
		alphaScale:    1.0,
		saturation:    1.0,
		contrast:      1.10,
		highlightLift: 0.18,
		darknessScale: 1.0,
		metallicSheen: 0.0,
	},
	"burn": {
		blend:         "screen",
		colorHex:      "#ff5511",
		strength:      0.75,
		alphaScale:    1.0,
		saturation:    1.15,
		contrast:      1.0,
		highlightLift: 0.0,
		darknessScale: 1.0,
		metallicSheen: 0.0,
	},
	"petrified": {
		blend:         "tint",
		colorHex:      "#8e9196",
		strength:      0.85,
		alphaScale:    1.0,
		saturation:    0.0,
		contrast:      1.15,
		highlightLift: 0.0,
		darknessScale: 1.0,
		metallicSheen: 0.0,
	},
	"ghost": {
		blend:         "screen",
		colorHex:      "#99eeff",
		strength:      0.65,
		alphaScale:    0.55,
		saturation:    0.85,
		contrast:      1.0,
		highlightLift: 0.12,
		darknessScale: 1.0,
		metallicSheen: 0.0,
	},
	"gold": {
		blend:         "tint",
		colorHex:      "#f5c542",
		strength:      0.90,
		alphaScale:    1.0,
		saturation:    1.10,
		contrast:      1.25,
		highlightLift: 0.0,
		darknessScale: 1.0,
		metallicSheen: 0.25,
	},
	"shadow": {
		blend:         "multiply",
		colorHex:      "#3b1d5e",
		strength:      0.85,
		alphaScale:    1.0,
		saturation:    1.0,
		contrast:      1.0,
		highlightLift: 0.0,
		darknessScale: 0.55,
		metallicSheen: 0.0,
	},
	"silhouette": {
		blend:         "silhouette",
		colorHex:      "#000000",
		strength:      1.0,
		alphaScale:    1.0,
		saturation:    1.0,
		contrast:      1.0,
		highlightLift: 0.0,
		darknessScale: 1.0,
		metallicSheen: 0.0,
	},
}

// TexSpriteTint generates a status-effect, hit-flash, or silhouette variant of
// a 2D sprite while preserving exact alpha silhouettes. Fully transparent
// pixels (A == 0) remain strictly (0, 0, 0, 0).
func TexSpriteTint(img image.Image, opts TexSpriteTintOptions) (*image.NRGBA, TexSpriteTintReport, error) {
	if img == nil {
		return nil, TexSpriteTintReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexSpriteTintReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tsptResolveOptions(opts)
	if err != nil {
		return nil, TexSpriteTintReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	opaquePixels := 0
	var sumBefore [3]float64
	var sumAfter [3]float64

	for y := range h {
		srcRow := y * in.Stride
		dstRow := y * out.Stride
		for x := range w {
			so := srcRow + x*4
			a := in.Pix[so+3]
			if a == 0 {
				continue
			}

			sr := float64(in.Pix[so+0]) / 255.0
			sg := float64(in.Pix[so+1]) / 255.0
			sb := float64(in.Pix[so+2]) / 255.0

			opaquePixels++
			sumBefore[0] += sr
			sumBefore[1] += sg
			sumBefore[2] += sb

			outA := tsptQuantizeU8(float64(a) * cfg.alphaScale)
			if outA == 0 {
				continue
			}

			r, g, b := tsptApplyBlend(sr, sg, sb, cfg)
			r, g, b = tsptApplyPresetGrading(r, g, b, cfg)

			qr := tsptQuantizeU8(r * 255.0)
			qg := tsptQuantizeU8(g * 255.0)
			qb := tsptQuantizeU8(b * 255.0)

			do := dstRow + x*4
			out.Pix[do+0] = qr
			out.Pix[do+1] = qg
			out.Pix[do+2] = qb
			out.Pix[do+3] = outA

			sumAfter[0] += float64(qr) / 255.0
			sumAfter[1] += float64(qg) / 255.0
			sumAfter[2] += float64(qb) / 255.0
		}
	}

	var meanBefore, meanAfter [3]float64
	if opaquePixels > 0 {
		inv := 1.0 / float64(opaquePixels)
		for i := range 3 {
			meanBefore[i] = tsptRound6(sumBefore[i] * inv)
			meanAfter[i] = tsptRound6(sumAfter[i] * inv)
		}
	}

	report := TexSpriteTintReport{
		Width:         w,
		Height:        h,
		Preset:        cfg.preset,
		Blend:         cfg.blend,
		Color:         cfg.colorHex,
		Strength:      cfg.strength,
		AlphaScale:    cfg.alphaScale,
		OpaquePixels:  opaquePixels,
		MeanRGBBefore: meanBefore,
		MeanRGBAfter:  meanAfter,
	}
	return out, report, nil
}

// TexSpriteTintFile reads an image from inPath, applies TexSpriteTint, and
// writes the resulting PNG to outPath.
func TexSpriteTintFile(inPath, outPath string, opts TexSpriteTintOptions) (TexSpriteTintReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexSpriteTintReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexSpriteTintReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tsptResolveOptions(opts); err != nil {
		return TexSpriteTintReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	if ext != ".png" {
		return TexSpriteTintReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexSpriteTintReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexSpriteTintReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexSpriteTint(src, opts)
	if err != nil {
		return TexSpriteTintReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexSpriteTintReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexSpriteTintReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tsptResolveOptions(opts TexSpriteTintOptions) (tsptResolved, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = "custom"
	}
	spec, ok := tsptPresets[preset]
	if !ok {
		return tsptResolved{}, fmt.Errorf("media: unknown preset %q (want custom, hit-flash, poison, frozen, burn, petrified, ghost, gold, shadow, or silhouette)", opts.Preset)
	}

	blend := strings.ToLower(strings.TrimSpace(opts.Blend))
	if blend == "" {
		blend = spec.blend
	}
	switch blend {
	case "tint", "flash", "multiply", "screen", "silhouette":
	default:
		return tsptResolved{}, fmt.Errorf("media: unknown blend mode %q (want tint, flash, multiply, screen, or silhouette)", opts.Blend)
	}

	colorStr := strings.TrimSpace(opts.Color)
	if colorStr == "" {
		colorStr = spec.colorHex
	}
	r, g, b, normHex, err := tsptParseHexRGB(colorStr)
	if err != nil {
		return tsptResolved{}, err
	}

	if math.IsNaN(opts.Strength) || math.IsInf(opts.Strength, 0) || opts.Strength < 0 || opts.Strength > 1 {
		return tsptResolved{}, fmt.Errorf("media: strength must be between 0 and 1, got %v", opts.Strength)
	}
	strength := spec.strength
	if opts.StrengthSet || opts.Strength != 0 {
		strength = opts.Strength
	}

	if math.IsNaN(opts.AlphaScale) || math.IsInf(opts.AlphaScale, 0) || opts.AlphaScale < 0 || opts.AlphaScale > 1 {
		return tsptResolved{}, fmt.Errorf("media: alpha-scale must be between 0 and 1, got %v", opts.AlphaScale)
	}
	alphaScale := spec.alphaScale
	if opts.AlphaScaleSet || opts.AlphaScale != 0 {
		alphaScale = opts.AlphaScale
	}

	return tsptResolved{
		preset:        preset,
		blend:         blend,
		colorHex:      normHex,
		tr:            float64(r) / 255.0,
		tg:            float64(g) / 255.0,
		tb:            float64(b) / 255.0,
		strength:      strength,
		alphaScale:    alphaScale,
		saturation:    spec.saturation,
		contrast:      spec.contrast,
		highlightLift: spec.highlightLift,
		darknessScale: spec.darknessScale,
		metallicSheen: spec.metallicSheen,
	}, nil
}

func tsptApplyBlend(sr, sg, sb float64, cfg tsptResolved) (float64, float64, float64) {
	s := cfg.strength
	if s <= 0 {
		return sr, sg, sb
	}

	var br, bg, bb float64
	switch cfg.blend {
	case "tint":
		lum := 0.2126*sr + 0.7152*sg + 0.0722*sb
		if lum <= 0.5 {
			k := 2.0 * lum
			br = k * cfg.tr
			bg = k * cfg.tg
			bb = k * cfg.tb
		} else {
			k := 2.0*lum - 1.0
			br = cfg.tr + (1.0-cfg.tr)*k
			bg = cfg.tg + (1.0-cfg.tg)*k
			bb = cfg.tb + (1.0-cfg.tb)*k
		}
	case "flash", "silhouette":
		br = cfg.tr
		bg = cfg.tg
		bb = cfg.tb
	case "multiply":
		br = sr * cfg.tr
		bg = sg * cfg.tg
		bb = sb * cfg.tb
	case "screen":
		br = 1.0 - (1.0-sr)*(1.0-cfg.tr)
		bg = 1.0 - (1.0-sg)*(1.0-cfg.tg)
		bb = 1.0 - (1.0-sb)*(1.0-cfg.tb)
	default:
		br, bg, bb = sr, sg, sb
	}

	r := sr + (br-sr)*s
	g := sg + (bg-sg)*s
	b := sb + (bb-sb)*s
	return tsptClamp01(r), tsptClamp01(g), tsptClamp01(b)
}

func tsptApplyPresetGrading(r, g, b float64, cfg tsptResolved) (float64, float64, float64) {
	s := cfg.strength
	if s <= 0 {
		return r, g, b
	}

	if cfg.saturation != 1.0 {
		sat := 1.0 + (cfg.saturation-1.0)*s
		lum := 0.2126*r + 0.7152*g + 0.0722*b
		r = lum + (r-lum)*sat
		g = lum + (g-lum)*sat
		b = lum + (b-lum)*sat
	}

	if cfg.contrast != 1.0 {
		c := 1.0 + (cfg.contrast-1.0)*s
		r = (r-0.5)*c + 0.5
		g = (g-0.5)*c + 0.5
		b = (b-0.5)*c + 0.5
	}

	if cfg.metallicSheen > 0 {
		lum := tsptClamp01(0.2126*r + 0.7152*g + 0.0722*b)
		// Smooth specular highlight boost for metallic gold sheen.
		sheen := cfg.metallicSheen * s * math.Pow(lum, 2.0)
		r += sheen
		g += sheen * 0.92
		b += sheen * 0.55
	}

	if cfg.highlightLift > 0 {
		lift := cfg.highlightLift * s
		r += (1.0 - r) * lift
		g += (1.0 - g) * lift
		b += (1.0 - b) * lift
	}

	if cfg.darknessScale != 1.0 {
		scale := 1.0 + (cfg.darknessScale-1.0)*s
		r *= scale
		g *= scale
		b *= scale
	}

	return tsptClamp01(r), tsptClamp01(g), tsptClamp01(b)
}

func tsptParseHexRGB(s string) (uint8, uint8, uint8, string, error) {
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, "", fmt.Errorf("media: color must be #RRGGBB, got %q", s)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return 0, 0, 0, "", fmt.Errorf("media: invalid hex color %q", s)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return 0, 0, 0, "", fmt.Errorf("media: invalid hex color %q", s)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return 0, 0, 0, "", fmt.Errorf("media: invalid hex color %q", s)
	}
	r, g, b := uint8(rv), uint8(gv), uint8(bv)
	return r, g, b, fmt.Sprintf("#%02x%02x%02x", r, g, b), nil
}

func tsptClamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func tsptQuantizeU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func tsptRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
