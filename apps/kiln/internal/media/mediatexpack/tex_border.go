package mediatexpack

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
)

// Supported border styles for TexBorder and TexBorderFile.
const (
	TexBorderStyleSolid  = "solid"
	TexBorderStyleBevel  = "bevel"
	TexBorderStyleDouble = "double"
	TexBorderStyleGlow   = "glow"
)

// Supported rarity color presets for TexBorder and TexBorderFile.
const (
	TexBorderRarityCustom    = "custom"
	TexBorderRarityCommon    = "common"
	TexBorderRarityUncommon  = "uncommon"
	TexBorderRarityRare      = "rare"
	TexBorderRarityEpic      = "epic"
	TexBorderRarityLegendary = "legendary"
	TexBorderRarityMythic    = "mythic"
)

const (
	tbrdDefaultThickness = 4
	tbrdDefaultColor     = "#d4af37"
)

var tbrdRarityColors = map[string]string{
	TexBorderRarityCommon:    "#9aa0a6",
	TexBorderRarityUncommon:  "#2ecc71",
	TexBorderRarityRare:      "#3498db",
	TexBorderRarityEpic:      "#9b59b6",
	TexBorderRarityLegendary: "#f39c12",
	TexBorderRarityMythic:    "#e74c3c",
}

// TexBorderOptions configures RPG icon frame, rarity border, and bevel decoration.
type TexBorderOptions struct {
	Style     string
	Rarity    string
	Color     string
	Thickness int
	Radius    int
	Inset     bool
	BgColor   string
}

// DefaultTexBorderOptions returns border options with standard defaults.
func DefaultTexBorderOptions() TexBorderOptions {
	return TexBorderOptions{
		Style:     TexBorderStyleBevel,
		Rarity:    TexBorderRarityCustom,
		Color:     "",
		Thickness: tbrdDefaultThickness,
		Radius:    0,
		Inset:     true,
		BgColor:   "",
	}
}

// TexBorderReport summarizes a completed icon border decoration pass.
type TexBorderReport struct {
	Input        string `json:"input,omitempty"`
	Output       string `json:"output,omitempty"`
	SrcWidth     int    `json:"srcWidth"`
	SrcHeight    int    `json:"srcHeight"`
	OutWidth     int    `json:"outWidth"`
	OutHeight    int    `json:"outHeight"`
	Style        string `json:"style"`
	Rarity       string `json:"rarity"`
	Color        string `json:"color"`
	Thickness    int    `json:"thickness"`
	Radius       int    `json:"radius"`
	Inset        bool   `json:"inset"`
	BorderPixels int    `json:"borderPixels"`
}

type tbrdRGB struct {
	r, g, b float64
}

type tbrdResolved struct {
	style     string
	rarity    string
	colorHex  string
	colorRGB  tbrdRGB
	thickness int
	radius    int
	inset     bool
	hasBg     bool
	bgRGB     tbrdRGB
}

// ParseTexBorderStyle validates and normalizes a border style name.
func ParseTexBorderStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return TexBorderStyleBevel, nil
	}
	switch s {
	case TexBorderStyleSolid, TexBorderStyleBevel, TexBorderStyleDouble, TexBorderStyleGlow:
		return s, nil
	default:
		return "", fmt.Errorf("media: style must be %q, %q, %q, or %q, got %q",
			TexBorderStyleSolid, TexBorderStyleBevel, TexBorderStyleDouble, TexBorderStyleGlow, raw)
	}
}

// ParseTexBorderRarity validates and normalizes a rarity preset name.
func ParseTexBorderRarity(raw string) (string, error) {
	r := strings.ToLower(strings.TrimSpace(raw))
	if r == "" {
		return TexBorderRarityCustom, nil
	}
	switch r {
	case TexBorderRarityCustom,
		TexBorderRarityCommon,
		TexBorderRarityUncommon,
		TexBorderRarityRare,
		TexBorderRarityEpic,
		TexBorderRarityLegendary,
		TexBorderRarityMythic:
		return r, nil
	default:
		return "", fmt.Errorf("media: rarity must be custom, common, uncommon, rare, epic, legendary, or mythic, got %q", raw)
	}
}

// TexBorderRarityColor returns the canonical #rrggbb hex color for a named rarity preset.
func TexBorderRarityColor(rarity string) (string, bool) {
	c, ok := tbrdRarityColors[strings.ToLower(strings.TrimSpace(rarity))]
	return c, ok
}

// TexBorder decorates img with an RPG inventory icon frame, optional rounded
// corners, and optional radial-vignette backing behind transparent pixels.
func TexBorder(img image.Image, opts TexBorderOptions) (*image.NRGBA, TexBorderReport, error) {
	if img == nil {
		return nil, TexBorderReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := tbrdResolveOptions(opts)
	if err != nil {
		return nil, TexBorderReport{}, err
	}

	in := InternalToNRGBA(img)
	srcW, srcH := in.Bounds().Dx(), in.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, TexBorderReport{}, fmt.Errorf("media: input image is empty")
	}

	outW, outH := srcW, srcH
	offsetX, offsetY := 0, 0
	if !cfg.inset {
		outW = srcW + 2*cfg.thickness
		outH = srcH + 2*cfg.thickness
		offsetX = cfg.thickness
		offsetY = cfg.thickness
	}

	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	cx := float64(outW) * 0.5
	cy := float64(outH) * 0.5
	hx := float64(outW) * 0.5
	hy := float64(outH) * 0.5
	radius := math.Min(float64(cfg.radius), math.Min(hx, hy))
	thick := float64(cfg.thickness)
	glowWidth := math.Max(thick*2.0, 4.0)

	borderPixels := 0

	for y := range outH {
		py := float64(y) + 0.5
		doRow := y * out.Stride
		for x := range outW {
			px := float64(x) + 0.5
			sdf := tbrdRoundedBoxSDF(px, py, cx, cy, hx, hy, radius)

			var outerCov float64
			if radius <= 0 {
				outerCov = 1.0
			} else {
				outerCov = tbrdClamp01(0.5 - sdf)
			}
			if outerCov <= 0 {
				continue
			}

			// Sample source pixel if within placed image bounds.
			var curR, curG, curB, curA float64
			sx := x - offsetX
			sy := y - offsetY
			if sx >= 0 && sx < srcW && sy >= 0 && sy < srcH {
				si := sy*in.Stride + sx*4
				curR = float64(in.Pix[si+0]) / 255.0
				curG = float64(in.Pix[si+1]) / 255.0
				curB = float64(in.Pix[si+2]) / 255.0
				curA = float64(in.Pix[si+3]) / 255.0
			}

			// Optional radial-vignette backing composited behind transparent pixels.
			if cfg.hasBg {
				bg := tbrdVignetteColor(cfg.bgRGB, px, py, cx, cy, hx, hy)
				curR = curR*curA + bg.r*(1.0-curA)
				curG = curG*curA + bg.g*(1.0-curA)
				curB = curB*curA + bg.b*(1.0-curA)
				curA = 1.0
			}

			// Distance inward from outer edge.
			d := -sdf
			borderCov := tbrdClamp01(thick - d + 0.5)

			if borderCov > 0 {
				borderPixels++
				frameCol := tbrdStyleColor(cfg, px, py, cx, cy, hx, hy, radius, d, thick)
				if borderCov >= 1.0 {
					curR, curG, curB, curA = frameCol.r, frameCol.g, frameCol.b, 1.0
				} else {
					curR, curG, curB, curA = tbrdBlendOver(frameCol.r, frameCol.g, frameCol.b, borderCov, curR, curG, curB, curA)
				}
			} else if cfg.style == TexBorderStyleGlow && d >= thick && d < thick+glowWidth {
				g := 1.0 - (d-thick)/glowWidth
				glowA := 0.55 * g * g
				if glowA > 0 {
					glowCol := tbrdMixRGB(cfg.colorRGB, tbrdRGB{1, 1, 1}, 0.25*g)
					curR, curG, curB, curA = tbrdBlendOver(glowCol.r, glowCol.g, glowCol.b, glowA, curR, curG, curB, curA)
				}
			}

			finalA := curA * outerCov
			if finalA <= 0 {
				continue
			}

			di := doRow + x*4
			a8 := tbrdToU8(finalA)
			if a8 == 0 {
				continue
			}
			out.Pix[di+0] = tbrdToU8(curR)
			out.Pix[di+1] = tbrdToU8(curG)
			out.Pix[di+2] = tbrdToU8(curB)
			out.Pix[di+3] = a8
		}
	}

	report := TexBorderReport{
		SrcWidth:     srcW,
		SrcHeight:    srcH,
		OutWidth:     outW,
		OutHeight:    outH,
		Style:        cfg.style,
		Rarity:       cfg.rarity,
		Color:        cfg.colorHex,
		Thickness:    cfg.thickness,
		Radius:       cfg.radius,
		Inset:        cfg.inset,
		BorderPixels: borderPixels,
	}
	return out, report, nil
}

// TexBorderFile reads an input image from inPath, applies the configured icon
// border, and writes the deterministic 8-bit NRGBA PNG result to outPath.
func TexBorderFile(inPath, outPath string, opts TexBorderOptions) (TexBorderReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexBorderReport{}, fmt.Errorf("media: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexBorderReport{}, fmt.Errorf("media: output path is required")
	}
	if _, err := tbrdResolveOptions(opts); err != nil {
		return TexBorderReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexBorderReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexBorderReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexBorder(src, opts)
	if err != nil {
		return TexBorderReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexBorderReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexBorderReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tbrdResolveOptions(opts TexBorderOptions) (tbrdResolved, error) {
	style, err := ParseTexBorderStyle(opts.Style)
	if err != nil {
		return tbrdResolved{}, err
	}
	rarity, err := ParseTexBorderRarity(opts.Rarity)
	if err != nil {
		return tbrdResolved{}, err
	}
	if opts.Thickness < 1 {
		return tbrdResolved{}, fmt.Errorf("media: thickness must be >= 1, got %d", opts.Thickness)
	}
	if opts.Radius < 0 {
		return tbrdResolved{}, fmt.Errorf("media: radius must be >= 0, got %d", opts.Radius)
	}

	rawColor := strings.TrimSpace(opts.Color)
	if rawColor == "" {
		if preset, ok := tbrdRarityColors[rarity]; ok {
			rawColor = preset
		} else {
			rawColor = tbrdDefaultColor
		}
	}
	col, normHex, err := tbrdParseHexColor(rawColor)
	if err != nil {
		return tbrdResolved{}, diag.Usagef("-color: %v", err)
	}

	var bgRGB tbrdRGB
	hasBg := false
	if rawBg := strings.TrimSpace(opts.BgColor); rawBg != "" {
		bgCol, _, err := tbrdParseHexColor(rawBg)
		if err != nil {
			return tbrdResolved{}, diag.Usagef("-bg-color: %v", err)
		}
		bgRGB = tbrdColorToRGB(bgCol)
		hasBg = true
	}

	return tbrdResolved{
		style:     style,
		rarity:    rarity,
		colorHex:  normHex,
		colorRGB:  tbrdColorToRGB(col),
		thickness: opts.Thickness,
		radius:    opts.Radius,
		inset:     opts.Inset,
		hasBg:     hasBg,
		bgRGB:     bgRGB,
	}, nil
}

func tbrdParseHexColor(raw string) (color.NRGBA, string, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return color.NRGBA{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return color.NRGBA{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	r := uint8((v >> 16) & 0xff)
	g := uint8((v >> 8) & 0xff)
	b := uint8(v & 0xff)
	return color.NRGBA{R: r, G: g, B: b, A: 255}, fmt.Sprintf("#%02x%02x%02x", r, g, b), nil
}

func tbrdColorToRGB(c color.NRGBA) tbrdRGB {
	return tbrdRGB{
		r: float64(c.R) / 255.0,
		g: float64(c.G) / 255.0,
		b: float64(c.B) / 255.0,
	}
}

func tbrdRoundedBoxSDF(px, py, cx, cy, hx, hy, r float64) float64 {
	qx := math.Abs(px-cx) - (hx - r)
	qy := math.Abs(py-cy) - (hy - r)
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - r
}

func tbrdRoundedBoxNormal(px, py, cx, cy, hx, hy, r float64) (float64, float64) {
	const eps = 0.25
	gx := tbrdRoundedBoxSDF(px+eps, py, cx, cy, hx, hy, r) - tbrdRoundedBoxSDF(px-eps, py, cx, cy, hx, hy, r)
	gy := tbrdRoundedBoxSDF(px, py+eps, cx, cy, hx, hy, r) - tbrdRoundedBoxSDF(px, py-eps, cx, cy, hx, hy, r)
	lenG := math.Hypot(gx, gy)
	if lenG < 1e-9 {
		return 0, -1
	}
	return gx / lenG, gy / lenG
}

func tbrdStyleColor(cfg tbrdResolved, px, py, cx, cy, hx, hy, radius, d, thick float64) tbrdRGB {
	base := cfg.colorRGB
	u := tbrdClamp01(d / math.Max(thick, 1.0))

	switch cfg.style {
	case TexBorderStyleSolid:
		return base

	case TexBorderStyleBevel:
		nx, ny := tbrdRoundedBoxNormal(px, py, cx, cy, hx, hy, radius)
		// Top-left key light direction (-1, -1) normalized.
		const invSqrt2 = 0.7071067811865476
		sideDot := -(nx + ny) * invSqrt2

		// Outer slope catches top-left light; inner slope catches opposite accent.
		var slope float64
		if u < 0.55 {
			slope = 1.0
		} else {
			slope = -0.55
		}
		lit := sideDot * slope
		col := tbrdShadeBevel(base, lit)

		// Subtle metallic ridge sheen near the bevel crest.
		ridge := 1.0 - math.Abs(u-0.45)/0.45
		if ridge > 0 {
			col = tbrdMixRGB(col, tbrdRGB{1, 1, 1}, 0.12*ridge*ridge)
		}
		return col

	case TexBorderStyleDouble:
		if cfg.thickness == 1 {
			return base
		}
		if cfg.thickness == 2 {
			if d < 1.0 {
				return base
			}
			return tbrdScaleRGB(base, 0.28)
		}
		switch {
		case u < 0.40:
			return tbrdMixRGB(base, tbrdRGB{1, 1, 1}, 0.08)
		case u < 0.72:
			return tbrdScaleRGB(base, 0.22)
		default:
			return tbrdMixRGB(base, tbrdRGB{1, 1, 1}, 0.28)
		}

	case TexBorderStyleGlow:
		// Crisp luminous rim that brightens slightly toward the inner glow edge.
		return tbrdMixRGB(base, tbrdRGB{1, 1, 1}, 0.15+0.25*u)

	default:
		return base
	}
}

func tbrdShadeBevel(base tbrdRGB, lit float64) tbrdRGB {
	if lit >= 0 {
		return tbrdMixRGB(base, tbrdRGB{1, 1, 1}, tbrdClamp01(lit*0.48))
	}
	return tbrdScaleRGB(base, tbrdClamp01(1.0+lit*0.58))
}

func tbrdVignetteColor(bg tbrdRGB, px, py, cx, cy, hx, hy float64) tbrdRGB {
	nx := (px - cx) / math.Max(hx, 1.0)
	ny := (py - cy) / math.Max(hy, 1.0)
	rad := math.Hypot(nx, ny)
	v := tbrdClamp01(rad / 1.25)
	factor := 1.10 - 0.38*v*v
	return tbrdScaleRGB(bg, factor)
}

func tbrdBlendOver(srcR, srcG, srcB, srcA, dstR, dstG, dstB, dstA float64) (float64, float64, float64, float64) {
	outA := srcA + dstA*(1.0-srcA)
	if outA <= 1e-9 {
		return 0, 0, 0, 0
	}
	inv := 1.0 / outA
	outR := (srcR*srcA + dstR*dstA*(1.0-srcA)) * inv
	outG := (srcG*srcA + dstG*dstA*(1.0-srcA)) * inv
	outB := (srcB*srcA + dstB*dstA*(1.0-srcA)) * inv
	return tbrdClamp01(outR), tbrdClamp01(outG), tbrdClamp01(outB), tbrdClamp01(outA)
}

func tbrdMixRGB(a, b tbrdRGB, t float64) tbrdRGB {
	t = tbrdClamp01(t)
	return tbrdRGB{
		r: tbrdClamp01(a.r + (b.r-a.r)*t),
		g: tbrdClamp01(a.g + (b.g-a.g)*t),
		b: tbrdClamp01(a.b + (b.b-a.b)*t),
	}
}

func tbrdScaleRGB(c tbrdRGB, s float64) tbrdRGB {
	return tbrdRGB{
		r: tbrdClamp01(c.r * s),
		g: tbrdClamp01(c.g * s),
		b: tbrdClamp01(c.b * s),
	}
}

func tbrdClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tbrdToU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}
