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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

const toutInf = 1e20

// TexOutlineOptions configures ApplyTextureOutline and ApplyTextureOutlineFile.
// Use DefaultTexOutlineOptions when overriding fields to zero (such as
// OutlineWidth: 0 or AlphaCutoff: 0); a bare zero-value TexOutlineOptions{}
// applies a 2px black outline with AlphaCutoff=128 unless glow or shadow
// parameters are explicitly set.
type TexOutlineOptions struct {
	AlphaCutoff      uint8
	AlphaCutoffSet   bool
	OutlineWidth     float64
	OutlineWidthSet  bool
	OutlineColor     string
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
	Expand           bool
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
	OutlineWidth float64 `json:"outlineWidth"`
	GlowRadius   float64 `json:"glowRadius"`
	HasShadow    bool    `json:"hasShadow"`
	PixelsAdded  int     `json:"pixelsAdded"`
}

type toutResolved struct {
	alphaCutoff   uint8
	outlineWidth  float64
	outlineColor  color.NRGBA
	glowRadius    float64
	glowColor     color.NRGBA
	glowIntensity float64
	shadowDX      int
	shadowDY      int
	shadowBlur    float64
	shadowColor   color.NRGBA
	shadowOpacity float64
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
	needEDT := cfg.outlineWidth > 0 || (cfg.glowRadius > 0 && cfg.glowIntensity > 0)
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

	// Build offset + Gaussian-blurred drop shadow alpha field.
	var shadowAlpha []float64
	if cfg.hasShadow {
		shadowAlpha = make([]float64, n)
		for y := range outH {
			sy := y - cfg.shadowDY
			if sy < 0 || sy >= outH {
				continue
			}
			srcRowOff := sy * canvas.Stride
			dstRowOff := y * outW
			for x := range outW {
				sx := x - cfg.shadowDX
				if sx < 0 || sx >= outW {
					continue
				}
				shadowAlpha[dstRowOff+x] = float64(canvas.Pix[srcRowOff+sx*4+3]) / 255.0
			}
		}
		if cfg.shadowBlur > 0 {
			shadowAlpha = toutGaussianBlur2D(shadowAlpha, outW, outH, cfg.shadowBlur)
		}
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
	var pixelsAdded int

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
			if cfg.outlineWidth > 0 {
				d := dist[idx]
				cov := mediatexpack.Clamp01(cfg.outlineWidth + 0.5 - d)
				oa := cov * outColorA
				if oa > 0 {
					pr, pg, pb, pa = toutSourceOverPremul(pr, pg, pb, pa, outR, outG, outB, oa)
				}
			}

			// 4. Original Foreground Sprite
			co := cRow + x*4
			srcA8 := canvas.Pix[co+3]
			if srcA8 > 0 {
				sr := float64(canvas.Pix[co+0]) / 255.0
				sg := float64(canvas.Pix[co+1]) / 255.0
				sb := float64(canvas.Pix[co+2]) / 255.0
				sa := float64(srcA8) / 255.0
				pr, pg, pb, pa = toutSourceOverPremul(pr, pg, pb, pa, sr, sg, sb, sa)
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
		WidthBefore:  w,
		HeightBefore: h,
		WidthAfter:   outW,
		HeightAfter:  outH,
		OutlineWidth: cfg.outlineWidth,
		GlowRadius:   cfg.glowRadius,
		HasShadow:    cfg.hasShadow,
		PixelsAdded:  pixelsAdded,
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
		return TexOutlineReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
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
	hasOtherEffects := opts.GlowRadius != 0 || opts.ShadowDX != 0 || opts.ShadowDY != 0 || opts.ShadowBlur != 0
	if !opts.OutlineWidthSet && outlineWidth == 0 && !hasOtherEffects {
		outlineWidth = 2.0
	}
	if err := toutCheckRange("outline-width", outlineWidth, 0.0, 64.0); err != nil {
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

	if err := toutCheckRange("shadow-blur", opts.ShadowBlur, 0.0, 32.0); err != nil {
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

	hasShadow := shadowOpacity > 0 && shadowColor.A > 0 && (opts.ShadowDX != 0 || opts.ShadowDY != 0 || opts.ShadowBlur > 0)

	return toutResolved{
		alphaCutoff:   alphaCutoff,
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
	effectPad := int(math.Ceil(cfg.outlineWidth))
	if cfg.glowRadius > 0 && cfg.glowIntensity > 0 {
		if gPad := int(math.Ceil(cfg.glowRadius)); gPad > effectPad {
			effectPad = gPad
		}
	}
	left, right, top, bottom = effectPad, effectPad, effectPad, effectPad
	if cfg.hasShadow {
		sRad := int(math.Ceil(cfg.shadowBlur))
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
