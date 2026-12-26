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
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

const (
	toutInf             = 1e20
	toutMaxOutlineWidth = 512.0
	toutMaxFeather      = 16.0
	// TexOutlineMaxShadowBlur and TexOutlineMaxShadowSpread bound the drop shadow, in pixels.
	TexOutlineMaxShadowBlur   = 256.0
	TexOutlineMaxShadowSpread = 128
)

// Where TexOutlineOptions.Mode draws the outline and how it measures its width.
const (
	// TexOutlineRound draws around the sprite by Euclidean distance, under its partly transparent edge.
	TexOutlineRound = "round"
	// TexOutlinePixel4 draws hard whole pixels around the sprite, stepping sideways and up and down only.
	TexOutlinePixel4 = "pixel4"
	// TexOutlinePixel8 draws hard whole pixels around the sprite, stepping diagonally too.
	TexOutlinePixel8 = "pixel8"
	// TexOutlineInner draws a rim inside the sprite, over it, by Euclidean distance; the canvas edge counts as outside.
	TexOutlineInner = "inner"
)

// ParseTexOutlineMode validates and normalizes an outline mode; empty means round.
func ParseTexOutlineMode(s string) (string, error) {
	switch m := strings.ToLower(strings.TrimSpace(s)); m {
	case "":
		return TexOutlineRound, nil
	case TexOutlineRound, TexOutlinePixel4, TexOutlinePixel8, TexOutlineInner:
		return m, nil
	default:
		return "", fmt.Errorf("mode must be %s, %s, %s or %s, got %q", TexOutlineRound, TexOutlinePixel4, TexOutlinePixel8, TexOutlineInner, s)
	}
}

// TexOutlineOptions configures ApplyTextureOutline and ApplyTextureOutlineFile.
// Use DefaultTexOutlineOptions when overriding fields to zero (such as
// OutlineWidth: 0 or AlphaCutoff: 0); a bare zero-value TexOutlineOptions{}
// applies a 2px black outline with AlphaCutoff=128 unless glow or shadow
// parameters are explicitly set.
type TexOutlineOptions struct {
	AlphaCutoff     uint8
	AlphaCutoffSet  bool
	OutlineWidth    float64
	OutlineWidthSet bool
	OutlineColor    string
	// Mode is one of the TexOutline modes, round when empty.
	Mode string
	// Feather is how many pixels the edge of a round or inner outline fades over, centred on OutlineWidth: 0 is a hard edge, and 1, the default, antialiases it. FeatherSet keeps a 0.
	Feather    float64
	FeatherSet bool
	// OutlineOnly leaves out the sprite, so the output holds the outline alone; glow and shadow cannot be combined with it.
	OutlineOnly      bool
	GlowRadius       float64
	GlowColor        string
	GlowIntensity    float64
	GlowIntensitySet bool
	ShadowDX         int
	ShadowDY         int
	ShadowBlur       float64
	ShadowColor      string
	ShadowOpacity    float64
	ShadowOpacitySet bool
	// ShadowSpread grows the shadow by this many pixels, in a circle around each of the sprite's, before the blur.
	ShadowSpread int
	// ShadowOnly leaves out the sprite and the outline, so the output holds the shadow alone, also one with no offset; a glow cannot be combined with it.
	ShadowOnly bool
	Expand     bool
}

// DefaultTexOutlineOptions returns outline, outer glow and drop-shadow options
// with all defaults explicitly populated.
func DefaultTexOutlineOptions() TexOutlineOptions {
	return TexOutlineOptions{
		AlphaCutoff:      128,
		AlphaCutoffSet:   true,
		OutlineWidth:     2.0,
		OutlineWidthSet:  true,
		OutlineColor:     "#000000",
		Mode:             TexOutlineRound,
		Feather:          1,
		FeatherSet:       true,
		GlowRadius:       0.0,
		GlowColor:        "#ffdd44",
		GlowIntensity:    0.8,
		GlowIntensitySet: true,
		ShadowDX:         0,
		ShadowDY:         0,
		ShadowBlur:       0.0,
		ShadowColor:      "#000000",
		ShadowOpacity:    0.5,
		ShadowOpacitySet: true,
		Expand:           false,
	}
}

// TexOutlineReport summarizes a completed outline, glow and drop-shadow pass.
type TexOutlineReport struct {
	Input        string  `json:"input,omitempty"`
	Output       string  `json:"output,omitempty"`
	WidthBefore  int     `json:"widthBefore"`
	HeightBefore int     `json:"heightBefore"`
	WidthAfter   int     `json:"widthAfter"`
	HeightAfter  int     `json:"heightAfter"`
	Mode         string  `json:"mode"`
	OutlineWidth float64 `json:"outlineWidth"`
	Feather      float64 `json:"feather"`
	OutlineOnly  bool    `json:"outlineOnly"`
	GlowRadius   float64 `json:"glowRadius"`
	HasShadow    bool    `json:"hasShadow"`
	PixelsAdded  int     `json:"pixelsAdded"`
	// OutlinePixels counts the pixels the outline colors, those behind the sprite's opaque pixels left out.
	OutlinePixels int `json:"outlinePixels"`
}

type toutResolved struct {
	alphaCutoff   uint8
	outlineWidth  float64
	outlineColor  color.NRGBA
	mode          string
	feather       float64
	outlineOnly   bool
	glowRadius    float64
	glowColor     color.NRGBA
	glowIntensity float64
	shadowDX      int
	shadowDY      int
	shadowBlur    float64
	shadowColor   color.NRGBA
	shadowOpacity float64
	shadowSpread  int
	shadowOnly    bool
	hasShadow     bool
	expand        bool
}

// ParseTexOutlineColor parses a #RRGGBB or #RRGGBBAA hex color string.
func ParseTexOutlineColor(s string) (color.NRGBA, error) {
	raw := strings.TrimSpace(s)
	if !strings.HasPrefix(raw, "#") {
		return color.NRGBA{}, fmt.Errorf("color %q must start with '#' (want #RRGGBB or #RRGGBBAA)", s)
	}
	hex := raw[1:]
	if len(hex) != 6 && len(hex) != 8 {
		return color.NRGBA{}, fmt.Errorf("color %q must be #RRGGBB or #RRGGBBAA", s)
	}
	r, err := strconv.ParseUint(hex[0:2], 16, 8)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("invalid hex color %q", s)
	}
	g, err := strconv.ParseUint(hex[2:4], 16, 8)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("invalid hex color %q", s)
	}
	b, err := strconv.ParseUint(hex[4:6], 16, 8)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("invalid hex color %q", s)
	}
	a := uint64(255)
	if len(hex) == 8 {
		a, err = strconv.ParseUint(hex[6:8], 16, 8)
		if err != nil {
			return color.NRGBA{}, fmt.Errorf("invalid hex color %q", s)
		}
	}
	return color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: uint8(a)}, nil
}

// ApplyTextureOutline applies a deterministic solid antialiased outline, soft
// radial outer glow, and/or blurred offset drop shadow to a transparent sprite
// or icon, compositing in painter order (Drop Shadow -> Outer Glow -> Solid
// Outline -> Original Foreground Sprite) via Porter-Duff Source-Over.
func ApplyTextureOutline(src image.Image, opts TexOutlineOptions) (*image.NRGBA, TexOutlineReport, error) {
	if src == nil {
		return nil, TexOutlineReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexOutlineReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := toutResolveOptions(opts)
	if err != nil {
		return nil, TexOutlineReport{}, err
	}

	padLeft, padRight, padTop, padBottom := toutComputePadding(cfg)
	outW := w + padLeft + padRight
	outH := h + padTop + padBottom
	n := outW * outH

	// Place original sprite onto the working canvas.
	canvas := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for y := range h {
		srcRow := in.Pix[y*in.Stride : y*in.Stride+w*4]
		dstOff := (y+padTop)*canvas.Stride + padLeft*4
		copy(canvas.Pix[dstOff:dstOff+w*4], srcRow)
	}

	// Build foreground binary mask and exact Euclidean distance transform when needed.
	needEDT := (cfg.outlineWidth > 0 && cfg.mode == TexOutlineRound) || (cfg.glowRadius > 0 && cfg.glowIntensity > 0)
	var dist []float64
	if needEDT {
		grid := make([]float64, n)
		for y := range outH {
			so := y * canvas.Stride
			rowOff := y * outW
			for x := range outW {
				a := canvas.Pix[so+x*4+3]
				if a > 0 && a >= cfg.alphaCutoff {
					grid[rowOff+x] = 0
				} else {
					grid[rowOff+x] = toutInf
				}
			}
		}
		dist2 := toutEDT2D(grid, outW, outH)
		dist = make([]float64, n)
		for i, d2 := range dist2 {
			if d2 >= toutInf {
				dist[i] = toutInf
			} else {
				dist[i] = math.Sqrt(d2)
			}
		}
	}

	inside := func(x, y int) bool {
		a := canvas.Pix[y*canvas.Stride+x*4+3]
		return a > 0 && a >= cfg.alphaCutoff
	}
	outlineCov := toutOutlineCoverage(cfg, dist, inside, outW, outH)

	var shadowAlpha []float64
	if cfg.hasShadow {
		shadowAlpha = toutShadowAlpha(in, cfg, padLeft, padTop, outW, outH)
	}

	outR := float64(cfg.outlineColor.R) / 255.0
	outG := float64(cfg.outlineColor.G) / 255.0
	outB := float64(cfg.outlineColor.B) / 255.0
	outColorA := float64(cfg.outlineColor.A) / 255.0

	glowR := float64(cfg.glowColor.R) / 255.0
	glowG := float64(cfg.glowColor.G) / 255.0
	glowB := float64(cfg.glowColor.B) / 255.0
	glowColorA := float64(cfg.glowColor.A) / 255.0

	shadR := float64(cfg.shadowColor.R) / 255.0
	shadG := float64(cfg.shadowColor.G) / 255.0
	shadB := float64(cfg.shadowColor.B) / 255.0
	shadColorA := float64(cfg.shadowColor.A) / 255.0

	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	var pixelsAdded, outlinePixels int

	for y := range outH {
		cRow := y * canvas.Stride
		dRow := y * out.Stride
		idxRow := y * outW
		for x := range outW {
			idx := idxRow + x
			var pr, pg, pb, pa float64

			// 1. Drop Shadow
			if cfg.hasShadow {
				sa := mediatexpack.Clamp01(shadowAlpha[idx]*cfg.shadowOpacity) * shadColorA
				if sa > 0 {
					pr, pg, pb, pa = toutSourceOverPremul(pr, pg, pb, pa, shadR, shadG, shadB, sa)
				}
			}

			// 2. Outer Glow
			if cfg.glowRadius > 0 && cfg.glowIntensity > 0 {
				d := dist[idx]
				if d < cfg.glowRadius {
					u := 1.0 - d/cfg.glowRadius
					ga := mediatexpack.Clamp01(u*u*cfg.glowIntensity) * glowColorA
					if ga > 0 {
						pr, pg, pb, pa = toutSourceOverPremul(pr, pg, pb, pa, glowR, glowG, glowB, ga)
					}
				}
			}

			// 3. Solid Antialiased Outline
			co := cRow + x*4
			srcA8 := canvas.Pix[co+3]
			var oa float64
			if outlineCov != nil {
				oa = outlineCov(x, y) * outColorA
			}
			if oa > 0 {
				if cfg.mode == TexOutlineInner || srcA8 < 255 {
					outlinePixels++
				}
				if cfg.mode != TexOutlineInner {
					pr, pg, pb, pa = toutSourceOverPremul(pr, pg, pb, pa, outR, outG, outB, oa)
				}
			}

			// 4. Original Foreground Sprite
			if srcA8 > 0 && !cfg.outlineOnly && !cfg.shadowOnly {
				sr := float64(canvas.Pix[co+0]) / 255.0
				sg := float64(canvas.Pix[co+1]) / 255.0
				sb := float64(canvas.Pix[co+2]) / 255.0
				sa := float64(srcA8) / 255.0
				pr, pg, pb, pa = toutSourceOverPremul(pr, pg, pb, pa, sr, sg, sb, sa)
			}

			// 5. Inner outline, an 8-bit color over the sprite
			if oa > 0 && cfg.mode == TexOutlineInner {
				oa = float64(mediatexpack.QuantizeU8(oa)) / 255.0
				pr, pg, pb, pa = toutSourceOverPremul(pr, pg, pb, pa, outR, outG, outB, oa)
			}

			qo := dRow + x*4
			if pa > 1e-9 {
				invA := 1.0 / pa
				outA8 := mediatexpack.QuantizeU8(pa)
				if outA8 > 0 {
					out.Pix[qo+0] = mediatexpack.QuantizeU8(pr * invA)
					out.Pix[qo+1] = mediatexpack.QuantizeU8(pg * invA)
					out.Pix[qo+2] = mediatexpack.QuantizeU8(pb * invA)
					out.Pix[qo+3] = outA8
					if srcA8 == 0 {
						pixelsAdded++
					}
				}
			}
		}
	}

	report := TexOutlineReport{
		WidthBefore:   w,
		HeightBefore:  h,
		WidthAfter:    outW,
		HeightAfter:   outH,
		Mode:          cfg.mode,
		OutlineWidth:  cfg.outlineWidth,
		Feather:       cfg.feather,
		OutlineOnly:   cfg.outlineOnly,
		GlowRadius:    cfg.glowRadius,
		HasShadow:     cfg.hasShadow,
		PixelsAdded:   pixelsAdded,
		OutlinePixels: outlinePixels,
	}
	return out, report, nil
}

// ApplyTextureOutlineFile reads an image from inPath, applies
// ApplyTextureOutline, and atomically writes the resulting PNG to outPath.
func ApplyTextureOutlineFile(inPath, outPath string, opts TexOutlineOptions) (TexOutlineReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexOutlineReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexOutlineReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := toutResolveOptions(opts); err != nil {
		return TexOutlineReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	if ext != ".png" {
		return TexOutlineReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexOutlineReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexOutlineReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ApplyTextureOutline(src, opts)
	if err != nil {
		return TexOutlineReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexOutlineReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexOutlineReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func toutResolveOptions(opts TexOutlineOptions) (toutResolved, error) {
	alphaCutoff := opts.AlphaCutoff
	if !opts.AlphaCutoffSet && alphaCutoff == 0 {
		alphaCutoff = 128
	}

	outlineWidth := opts.OutlineWidth
	hasOtherEffects := opts.GlowRadius != 0 || opts.ShadowDX != 0 || opts.ShadowDY != 0 || opts.ShadowBlur != 0 || opts.ShadowSpread != 0
	if !opts.OutlineWidthSet && outlineWidth == 0 && !hasOtherEffects {
		outlineWidth = 2.0
	}
	if err := toutCheckRange("outline-width", outlineWidth, 0.0, toutMaxOutlineWidth); err != nil {
		return toutResolved{}, err
	}

	mode, err := ParseTexOutlineMode(opts.Mode)
	if err != nil {
		return toutResolved{}, fmt.Errorf("media: %w", err)
	}
	feather := opts.Feather
	if !opts.FeatherSet && feather == 0 {
		feather = 1
	}
	if err := toutCheckRange("feather", feather, 0, toutMaxFeather); err != nil {
		return toutResolved{}, err
	}

	outlineColorStr := strings.TrimSpace(opts.OutlineColor)
	if outlineColorStr == "" {
		outlineColorStr = "#000000"
	}
	outlineColor, err := ParseTexOutlineColor(outlineColorStr)
	if err != nil {
		return toutResolved{}, fmt.Errorf("media: outline-color: %w", err)
	}

	if err := toutCheckRange("glow-radius", opts.GlowRadius, 0.0, 64.0); err != nil {
		return toutResolved{}, err
	}
	glowColorStr := strings.TrimSpace(opts.GlowColor)
	if glowColorStr == "" {
		glowColorStr = "#ffdd44"
	}
	glowColor, err := ParseTexOutlineColor(glowColorStr)
	if err != nil {
		return toutResolved{}, fmt.Errorf("media: glow-color: %w", err)
	}

	glowIntensity := opts.GlowIntensity
	if !opts.GlowIntensitySet && glowIntensity == 0 {
		glowIntensity = 0.8
	}
	if err := toutCheckRange("glow-intensity", glowIntensity, 0.0, 2.0); err != nil {
		return toutResolved{}, err
	}

	if err := toutCheckRange("shadow-blur", opts.ShadowBlur, 0.0, TexOutlineMaxShadowBlur); err != nil {
		return toutResolved{}, err
	}
	if err := toutCheckRange("shadow-spread", float64(opts.ShadowSpread), 0, TexOutlineMaxShadowSpread); err != nil {
		return toutResolved{}, err
	}
	shadowColorStr := strings.TrimSpace(opts.ShadowColor)
	if shadowColorStr == "" {
		shadowColorStr = "#000000"
	}
	shadowColor, err := ParseTexOutlineColor(shadowColorStr)
	if err != nil {
		return toutResolved{}, fmt.Errorf("media: shadow-color: %w", err)
	}

	shadowOpacity := opts.ShadowOpacity
	if !opts.ShadowOpacitySet && shadowOpacity == 0 {
		shadowOpacity = 0.5
	}
	if err := toutCheckRange("shadow-opacity", shadowOpacity, 0.0, 1.0); err != nil {
		return toutResolved{}, err
	}

	hasShadow := shadowOpacity > 0 && shadowColor.A > 0 && (opts.ShadowDX != 0 || opts.ShadowDY != 0 || opts.ShadowBlur > 0 || opts.ShadowSpread > 0 || opts.ShadowOnly)

	if opts.ShadowOnly {
		if opts.OutlineOnly || opts.GlowRadius > 0 {
			return toutResolved{}, fmt.Errorf("media: shadow-only draws no outline or glow")
		}
		outlineWidth = 0
	}
	if opts.OutlineOnly && (hasShadow || opts.GlowRadius > 0) {
		return toutResolved{}, fmt.Errorf("media: outline-only draws no glow or shadow")
	}

	return toutResolved{
		alphaCutoff:   alphaCutoff,
		mode:          mode,
		feather:       feather,
		outlineOnly:   opts.OutlineOnly,
		outlineWidth:  outlineWidth,
		outlineColor:  outlineColor,
		glowRadius:    opts.GlowRadius,
		glowColor:     glowColor,
		glowIntensity: glowIntensity,
		shadowDX:      opts.ShadowDX,
		shadowDY:      opts.ShadowDY,
		shadowBlur:    opts.ShadowBlur,
		shadowColor:   shadowColor,
		shadowOpacity: shadowOpacity,
		shadowSpread:  opts.ShadowSpread,
		shadowOnly:    opts.ShadowOnly,
		hasShadow:     hasShadow,
		expand:        opts.Expand,
	}, nil
}

func toutCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func toutComputePadding(cfg toutResolved) (left, right, top, bottom int) {
	if !cfg.expand {
		return 0, 0, 0, 0
	}
	var effectPad int
	switch cfg.mode {
	case TexOutlineRound:
		// The outline ends half the feather past its width, and a pixel's distance is measured to its centre.
		effectPad = int(math.Ceil(cfg.outlineWidth + max(0, cfg.feather-1)/2))
	case TexOutlinePixel4, TexOutlinePixel8:
		effectPad = int(math.Ceil(cfg.outlineWidth))
	}
	if cfg.glowRadius > 0 && cfg.glowIntensity > 0 {
		if gPad := int(math.Ceil(cfg.glowRadius)); gPad > effectPad {
			effectPad = gPad
		}
	}
	left, right, top, bottom = effectPad, effectPad, effectPad, effectPad
	if cfg.hasShadow {
		sRad := cfg.shadowSpread + int(math.Ceil(cfg.shadowBlur))
		if p := max(0, -cfg.shadowDX) + sRad; p > left {
			left = p
		}
		if p := max(0, cfg.shadowDX) + sRad; p > right {
			right = p
		}
		if p := max(0, -cfg.shadowDY) + sRad; p > top {
			top = p
		}
		if p := max(0, cfg.shadowDY) + sRad; p > bottom {
			bottom = p
		}
	}
	return left, right, top, bottom
}

// toutOutlineCoverage returns how much of the pixel at x, y the outline covers, or nil without an outline. dist holds each pixel's distance to the sprite's pixels, which inside tells, for the round mode.
func toutOutlineCoverage(cfg toutResolved, dist []float64, inside func(x, y int) bool, w, h int) func(x, y int) float64 {
	if cfg.outlineWidth <= 0 {
		return nil
	}
	fade := func(d float64) float64 {
		if cfg.feather == 0 {
			if d <= cfg.outlineWidth {
				return 1
			}
			return 0
		}
		return mediatexpack.Clamp01((cfg.outlineWidth + cfg.feather/2 - d) / cfg.feather)
	}
	if cfg.mode == TexOutlineRound {
		return func(x, y int) float64 {
			if cfg.outlineOnly && inside(x, y) {
				return 0
			}
			return fade(dist[y*w+x])
		}
	}

	mask := make([]bool, w*h)
	for y := range h {
		for x := range w {
			mask[y*w+x] = inside(x, y)
		}
	}
	if cfg.mode == TexOutlineInner {
		// The distance to the nearest pixel outside, those around the canvas included.
		pw := w + 2
		grid := make([]float64, pw*(h+2))
		for y := range h {
			for x := range w {
				if mask[y*w+x] {
					grid[(y+1)*pw+x+1] = toutInf
				}
			}
		}
		out2 := toutEDT2D(grid, pw, h+2)
		return func(x, y int) float64 {
			if !mask[y*w+x] {
				return 0
			}
			return fade(math.Sqrt(out2[(y+1)*pw+x+1]))
		}
	}
	steps := toutGridDist(mask, w, h, cfg.mode == TexOutlinePixel8)
	reach := min(int(math.Ceil(cfg.outlineWidth)), w+h) // a pixel is more than w+h steps away only when nothing is inside
	return func(x, y int) float64 {
		if d := steps[y*w+x]; d > 0 && d <= reach {
			return 1
		}
		return 0
	}
}

// toutSourceOverPremul composites straight-alpha source (sr, sg, sb, sa) over
// premultiplied destination (dr, dg, db, da) using Porter-Duff Source-Over.
func toutSourceOverPremul(dr, dg, db, da, sr, sg, sb, sa float64) (float64, float64, float64, float64) {
	inv := 1.0 - sa
	return sr*sa + dr*inv, sg*sa + dg*inv, sb*sa + db*inv, sa + da*inv
}

// toutEDT1D computes the exact 1D squared Euclidean distance transform in O(n)
// using the Felzenszwalb-Huttenlocher parabolic lower envelope algorithm.
func toutEDT1D(f, d []float64, v []int, z []float64) {
	n := len(f)
	k := -1
	for q := range n {
		fq := f[q]
		if fq >= toutInf {
			continue
		}
		if k < 0 {
			k = 0
			v[0] = q
			z[0] = math.Inf(-1)
			z[1] = math.Inf(1)
			continue
		}
		qf := float64(q)
		var s float64
		for {
			vk := v[k]
			vkf := float64(vk)
			s = ((fq + qf*qf) - (f[vk] + vkf*vkf)) / (2.0 * (qf - vkf))
			if s <= z[k] {
				k--
				if k < 0 {
					break
				}
			} else {
				break
			}
		}
		k++
		v[k] = q
		if k == 0 {
			z[0] = math.Inf(-1)
		} else {
			z[k] = s
		}
		z[k+1] = math.Inf(1)
	}
	if k < 0 {
		for q := range n {
			d[q] = toutInf
		}
		return
	}
	k = 0
	for q := range n {
		qf := float64(q)
		for z[k+1] < qf {
			k++
		}
		dq := qf - float64(v[k])
		d[q] = dq*dq + f[v[k]]
	}
}

// toutEDT2D computes the exact 2D squared Euclidean distance transform via two
// separable 1D Felzenszwalb-Huttenlocher passes (rows then columns).
func toutEDT2D(grid []float64, w, h int) []float64 {
	maxDim := max(w, h)
	v := make([]int, maxDim)
	z := make([]float64, maxDim+1)
	fBuf := make([]float64, maxDim)
	dBuf := make([]float64, maxDim)

	tmp := make([]float64, w*h)
	for y := range h {
		off := y * w
		toutEDT1D(grid[off:off+w], tmp[off:off+w], v, z)
	}

	out := make([]float64, w*h)
	for x := range w {
		for y := range h {
			fBuf[y] = tmp[y*w+x]
		}
		toutEDT1D(fBuf[:h], dBuf[:h], v, z)
		for y := range h {
			out[y*w+x] = dBuf[y]
		}
	}
	return out
}

// toutShadowAlpha returns the alpha of the drop shadow of in on an outW x outH canvas that has in at padLeft, padTop. The spread and the blur run beyond the canvas, so what the canvas cuts off still darkens what is on it.
func toutShadowAlpha(in *image.NRGBA, cfg toutResolved, padLeft, padTop, outW, outH int) []float64 {
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	halo := cfg.shadowSpread + int(math.Ceil(cfg.shadowBlur))
	workW, workH := w+2*halo, h+2*halo
	work := make([]float64, workW*workH)
	for y := range h {
		for x := range w {
			work[(y+halo)*workW+halo+x] = float64(in.Pix[y*in.Stride+x*4+3]) / 255.0
		}
	}
	if cfg.shadowSpread > 0 {
		work = toutDilateCircle(work, workW, workH, cfg.shadowSpread)
	}
	if cfg.shadowBlur > 0 {
		work = toutGaussianBlur2D(work, workW, workH, cfg.shadowBlur)
	}
	out := make([]float64, outW*outH)
	for y := range outH {
		wy := y - padTop - cfg.shadowDY + halo
		if wy < 0 || wy >= workH {
			continue
		}
		for x := range outW {
			if wx := x - padLeft - cfg.shadowDX + halo; wx >= 0 && wx < workW {
				out[y*outW+x] = work[wy*workW+wx]
			}
		}
	}
	return out
}

// toutDilateCircle returns the highest value within radius pixels of each pixel.
func toutDilateCircle(src []float64, w, h, radius int) []float64 {
	var offsets [][2]int
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			if dx*dx+dy*dy <= radius*radius {
				offsets = append(offsets, [2]int{dx, dy})
			}
		}
	}
	dst := slices.Clone(src)
	for y := range h {
		for x := range w {
			v := src[y*w+x]
			// A pixel whose neighbours are all as high adds nothing: whatever it reaches, the neighbour on the way there reaches too.
			if v == 0 || (x == 0 || src[y*w+x-1] >= v) && (x == w-1 || src[y*w+x+1] >= v) && (y == 0 || src[(y-1)*w+x] >= v) && (y == h-1 || src[(y+1)*w+x] >= v) {
				continue
			}
			for _, o := range offsets {
				if nx, ny := x+o[0], y+o[1]; nx >= 0 && nx < w && ny >= 0 && ny < h {
					dst[ny*w+nx] = max(dst[ny*w+nx], v)
				}
			}
		}
	}
	return dst
}

// toutGaussianKernel builds a normalized 1D Gaussian kernel of half-width ceil(radius).
func toutGaussianKernel(radius float64) ([]float64, int) {
	kRad := int(math.Ceil(radius))
	if kRad < 1 {
		return []float64{1.0}, 0
	}
	sigma := radius / 2.5
	if sigma < 0.25 {
		sigma = 0.25
	}
	invTwoSig2 := 1.0 / (2.0 * sigma * sigma)
	kernel := make([]float64, 2*kRad+1)
	var sum float64
	for i := -kRad; i <= kRad; i++ {
		w := math.Exp(-float64(i*i) * invTwoSig2)
		kernel[i+kRad] = w
		sum += w
	}
	invSum := 1.0 / sum
	for i := range kernel {
		kernel[i] *= invSum
	}
	return kernel, kRad
}

// toutGaussianBlur2D applies a separable 1D Gaussian blur with zero-padded
// boundaries (transparent outside the canvas).
func toutGaussianBlur2D(in []float64, w, h int, radius float64) []float64 {
	kernel, kRad := toutGaussianKernel(radius)
	if kRad == 0 {
		cp := make([]float64, len(in))
		copy(cp, in)
		return cp
	}

	tmp := make([]float64, w*h)
	for y := range h {
		rowOff := y * w
		for x := range w {
			var acc float64
			for k := -kRad; k <= kRad; k++ {
				sx := x + k
				if sx >= 0 && sx < w {
					acc += in[rowOff+sx] * kernel[k+kRad]
				}
			}
			tmp[rowOff+x] = acc
		}
	}

	out := make([]float64, w*h)
	for y := range h {
		rowOff := y * w
		for x := range w {
			var acc float64
			for k := -kRad; k <= kRad; k++ {
				sy := y + k
				if sy >= 0 && sy < h {
					acc += tmp[sy*w+x] * kernel[k+kRad]
				}
			}
			out[rowOff+x] = acc
		}
	}
	return out
}

// toutGridDist computes the exact Manhattan (diag=false) or Chebyshev (diag=true)
// distance transform to foreground pixels (mask == true) in two linear passes.
func toutGridDist(mask []bool, w, h int, diag bool) []int {
	inf := w + h + 1
	dist := make([]int, w*h)
	for i, m := range mask {
		if m {
			dist[i] = 0
		} else {
			dist[i] = inf
		}
	}

	// Forward pass: top-left to bottom-right.
	for y := range h {
		row := y * w
		for x := range w {
			idx := row + x
			d := dist[idx]
			if d == 0 {
				continue
			}
			if y > 0 {
				if v := dist[idx-w] + 1; v < d {
					d = v
				}
				if diag {
					if x > 0 {
						if v := dist[idx-w-1] + 1; v < d {
							d = v
						}
					}
					if x+1 < w {
						if v := dist[idx-w+1] + 1; v < d {
							d = v
						}
					}
				}
			}
			if x > 0 {
				if v := dist[idx-1] + 1; v < d {
					d = v
				}
			}
			dist[idx] = d
		}
	}

	// Backward pass: bottom-right to top-left.
	for y := h - 1; y >= 0; y-- {
		row := y * w
		for x := w - 1; x >= 0; x-- {
			idx := row + x
			d := dist[idx]
			if d == 0 {
				continue
			}
			if y+1 < h {
				if v := dist[idx+w] + 1; v < d {
					d = v
				}
				if diag {
					if x > 0 {
						if v := dist[idx+w-1] + 1; v < d {
							d = v
						}
					}
					if x+1 < w {
						if v := dist[idx+w+1] + 1; v < d {
							d = v
						}
					}
				}
			}
			if x+1 < w {
				if v := dist[idx+1] + 1; v < d {
					d = v
				}
			}
			dist[idx] = d
		}
	}

	return dist
}
