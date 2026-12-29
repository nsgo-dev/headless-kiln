package mediatrimsheet

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// ShaderType names a stylized NPR lookup texture generator mode.
type ShaderType string

const (
	ShaderToonRamp ShaderType = "toon-ramp"
	ShaderMatCap   ShaderType = "matcap"
	ShaderHatch    ShaderType = "hatch"
	ShaderRimLUT   ShaderType = "rim-lut"
	ShaderPack     ShaderType = "pack"
)

// MatCapPreset names a procedural stylized spherical MatCap preset.
type MatCapPreset string

const (
	MatCapClay      MatCapPreset = "clay"
	MatCapAnimeSkin MatCapPreset = "anime-skin"
	MatCapChrome    MatCapPreset = "chrome"
	MatCapJade      MatCapPreset = "jade"
	MatCapGold      MatCapPreset = "gold"
	MatCapRimCyber  MatCapPreset = "rim-cyber"
	MatCapVelvet    MatCapPreset = "velvet"
	MatCapSketch    MatCapPreset = "sketch"
)

// HatchPattern names a seamless tileable 4-level Tonal Art Map (TAM) pattern.
type HatchPattern string

const (
	HatchCrosshatch HatchPattern = "crosshatch"
	HatchHalftone   HatchPattern = "halftone"
	HatchStipple    HatchPattern = "stipple"
	HatchWoodcut    HatchPattern = "woodcut"
)

// Default parameters and bounds for stylized shader LUT generation.
const (
	DefaultShaderType = ShaderPack

	MinShaderTextureSize = 8
	MaxShaderTextureSize = 4096

	DefaultToonRampWidth     = 256
	DefaultToonRampHeight    = 16
	DefaultToonRamp2DHeight  = 256
	DefaultToonBands         = 3
	MinToonBands             = 2
	MaxToonBands             = 8
	DefaultToonSoftness      = 0.08
	DefaultToonShadowColor   = "#2d2444"
	DefaultToonMidColor      = "#8a799e"
	DefaultToonLitColor      = "#f5efe6"
	DefaultToonSpecularColor = "#ffffff"

	DefaultMatCapPreset = MatCapClay
	DefaultMatCapSize   = 512

	DefaultHatchPattern = HatchCrosshatch
	DefaultHatchSize    = 256
	DefaultHatchScale   = 8
	MinHatchScale       = 1
	MaxHatchScale       = 64
	DefaultHatchSeed    = int64(1)

	DefaultRimLUTSize   = 256
	DefaultRimPower     = 3.0
	DefaultRimThreshold = 0.5
	DefaultRimSoftness  = 0.08
	DefaultRimColor     = "#88ddff"
)

// ShaderTypes returns all supported kiln gen tex shader modes in stable order.
func ShaderTypes() []string {
	return []string{
		string(ShaderToonRamp),
		string(ShaderMatCap),
		string(ShaderHatch),
		string(ShaderRimLUT),
		string(ShaderPack),
	}
}

// ParseShaderType validates and normalizes a stylized shader mode name.
func ParseShaderType(raw string) (ShaderType, error) {
	t := ShaderType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case ShaderToonRamp, ShaderMatCap, ShaderHatch, ShaderRimLUT, ShaderPack:
		return t, nil
	default:
		return "", fmt.Errorf("unknown shader type %q (want %s)", raw, strings.Join(ShaderTypes(), ", "))
	}
}

// MatCapPresets returns all 8 stylized MatCap preset names in stable order.
func MatCapPresets() []string {
	return []string{
		string(MatCapClay),
		string(MatCapAnimeSkin),
		string(MatCapChrome),
		string(MatCapJade),
		string(MatCapGold),
		string(MatCapRimCyber),
		string(MatCapVelvet),
		string(MatCapSketch),
	}
}

// ParseMatCapPreset validates and normalizes a MatCap preset name.
func ParseMatCapPreset(raw string) (MatCapPreset, error) {
	p := MatCapPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case MatCapClay, MatCapAnimeSkin, MatCapChrome, MatCapJade,
		MatCapGold, MatCapRimCyber, MatCapVelvet, MatCapSketch:
		return p, nil
	default:
		return "", fmt.Errorf("unknown matcap preset %q (want %s)", raw, strings.Join(MatCapPresets(), ", "))
	}
}

// HatchPatterns returns all 4 seamless TAM hatch/halftone pattern names in stable order.
func HatchPatterns() []string {
	return []string{
		string(HatchCrosshatch),
		string(HatchHalftone),
		string(HatchStipple),
		string(HatchWoodcut),
	}
}

// ParseHatchPattern validates and normalizes a TAM hatch pattern name.
func ParseHatchPattern(raw string) (HatchPattern, error) {
	p := HatchPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case HatchCrosshatch, HatchHalftone, HatchStipple, HatchWoodcut:
		return p, nil
	default:
		return "", fmt.Errorf("unknown hatch pattern %q (want %s)", raw, strings.Join(HatchPatterns(), ", "))
	}
}

type shaderRGB struct {
	r, g, b float64
}

func (c shaderRGB) Add(o shaderRGB) shaderRGB { return shaderRGB{c.r + o.r, c.g + o.g, c.b + o.b} }

func (c shaderRGB) scale(s float64) shaderRGB { return shaderRGB{c.r * s, c.g * s, c.b * s} }

func (c shaderRGB) mul(o shaderRGB) shaderRGB { return shaderRGB{c.r * o.r, c.g * o.g, c.b * o.b} }

func (c shaderRGB) clamp() shaderRGB {
	return shaderRGB{
		r: clampShader01(c.r),
		g: clampShader01(c.g),
		b: clampShader01(c.b),
	}
}

func (c shaderRGB) luma() float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func lerpShaderRGB(a, b shaderRGB, t float64) shaderRGB {
	t = clampShader01(t)
	return shaderRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func parseShaderRGBOrDefault(raw, fallback string) (shaderRGB, string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	r, g, b, err := ParseHexColor(s)
	if err != nil {
		return shaderRGB{}, "", err
	}
	return shaderRGB{r: r, g: g, b: b}, s, nil
}

func clampShader01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func smoothstepShader(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := clampShader01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func shaderToNRGBA(c shaderRGB, a float64) color.NRGBA {
	cc := c.clamp()
	return color.NRGBA{
		R: uint8(math.Round(cc.r * 255)),
		G: uint8(math.Round(cc.g * 255)),
		B: uint8(math.Round(cc.b * 255)),
		A: uint8(math.Round(clampShader01(a) * 255)),
	}
}

func shaderToGray8(v float64) color.Gray {
	return color.Gray{Y: uint8(math.Round(clampShader01(v) * 255))}
}

// ---------------------------------------------------------------------------
// 1. Toon Ramp (1D / 2D Cel-Shading N·L LUT with optional SSS curvature axis)
// ---------------------------------------------------------------------------

// ToonRampOptions configures 1D or 2D cel-shading toon ramp LUT synthesis.
type ToonRampOptions struct {
	Width         int
	Height        int
	Bands         int
	Softness      float64
	ShadowColor   string
	MidColor      string
	LitColor      string
	SpecularColor string
	TwoD          bool
}

// ToonRampResult holds the generated toon ramp image and resolved parameters.
type ToonRampResult struct {
	Image         *image.NRGBA
	Width         int
	Height        int
	Bands         int
	Softness      float64
	TwoD          bool
	ShadowColor   string
	MidColor      string
	LitColor      string
	SpecularColor string
}

// GenerateToonRamp synthesizes a deterministic 1D or 2D cel-shading N·L lookup ramp.
// The horizontal axis maps N·L from 0 (shadow, left) to 1 (lit, right).
// When TwoD is true, the vertical axis maps surface curvature from 0 (flat, top) to 1
// (high curvature, bottom), widening terminator softness and adding a warm subsurface
// scattering shift near the shadow terminator while preserving monotonic luminance.
func GenerateToonRamp(opts ToonRampOptions) (*ToonRampResult, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultToonRampWidth
	}
	h := opts.Height
	if h == 0 {
		if opts.TwoD {
			h = DefaultToonRamp2DHeight
		} else {
			h = DefaultToonRampHeight
		}
	}
	if w < MinShaderTextureSize || w > MaxShaderTextureSize {
		return nil, fmt.Errorf("toon-ramp width must be between %d and %d, got %d", MinShaderTextureSize, MaxShaderTextureSize, w)
	}
	if h < 1 || h > MaxShaderTextureSize {
		return nil, fmt.Errorf("toon-ramp height must be between 1 and %d, got %d", MaxShaderTextureSize, h)
	}
	bands := opts.Bands
	if bands == 0 {
		bands = DefaultToonBands
	}
	if bands < MinToonBands || bands > MaxToonBands {
		return nil, fmt.Errorf("bands must be between %d and %d, got %d", MinToonBands, MaxToonBands, bands)
	}
	softness := opts.Softness
	if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < 0 || softness > 1 {
		return nil, fmt.Errorf("softness must be between 0 and 1, got %v", softness)
	}

	shadowCol, shadowHex, err := parseShaderRGBOrDefault(opts.ShadowColor, DefaultToonShadowColor)
	if err != nil {
		return nil, diag.Usagef("-shadow-color: %v", err)
	}
	midCol, midHex, err := parseShaderRGBOrDefault(opts.MidColor, DefaultToonMidColor)
	if err != nil {
		return nil, diag.Usagef("-mid-color: %v", err)
	}
	litCol, litHex, err := parseShaderRGBOrDefault(opts.LitColor, DefaultToonLitColor)
	if err != nil {
		return nil, diag.Usagef("-lit-color: %v", err)
	}
	specExplicit := strings.TrimSpace(opts.SpecularColor) != ""
	specCol, specHex, err := parseShaderRGBOrDefault(opts.SpecularColor, DefaultToonSpecularColor)
	if err != nil {
		return nil, diag.Usagef("-specular-color: %v", err)
	}

	stops := buildToonStops(bands, shadowCol, midCol, litCol, specCol, specExplicit)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))

	for y := 0; y < h; y++ {
		curvature := 0.0
		if opts.TwoD && h > 1 {
			curvature = float64(y) / float64(h-1)
		}
		// High curvature softens the shadow terminator like pre-integrated skin SSS.
		rowSoftness := clampShader01(softness + curvature*0.42)
		terminator := 1.0 / float64(len(stops))

		prevLuma := -1.0
		for x := 0; x < w; x++ {
			u := 0.0
			if w > 1 {
				u = float64(x) / float64(w-1)
			}
			col := evalToonRamp(u, stops, rowSoftness)

			// Apply optional specular highlight cap when explicitly requested on 2-3 band ramps.
			if specExplicit && bands < 4 {
				specWeight := smoothstepShader(0.90-rowSoftness*0.04, 0.94+rowSoftness*0.04, u)
				col = lerpShaderRGB(col, specCol, specWeight)
			}

			// 2D skin/SSS curvature: iso-luminant warm red-orange shift along the shadow terminator.
			if opts.TwoD && curvature > 0 {
				sigma := 0.05 + 0.08*curvature
				dist := (u - terminator) / sigma
				bell := math.Exp(-0.5 * dist * dist)
				sssAmount := curvature * bell * 0.42
				col = applyWarmTerminatorShift(col, sssAmount)
			}

			// Enforce strict non-decreasing luminance along each row when color stops are monotonic.
			col = col.clamp()
			if prevLuma >= 0 && col.luma() < prevLuma {
				delta := prevLuma - col.luma()
				col = shaderRGB{col.r + delta, col.g + delta, col.b + delta}.clamp()
			}
			prevLuma = col.luma()

			img.SetNRGBA(x, y, shaderToNRGBA(col, 1.0))
		}
	}

	return &ToonRampResult{
		Image:         img,
		Width:         w,
		Height:        h,
		Bands:         bands,
		Softness:      softness,
		TwoD:          opts.TwoD,
		ShadowColor:   shadowHex,
		MidColor:      midHex,
		LitColor:      litHex,
		SpecularColor: specHex,
	}, nil
}

func buildToonStops(bands int, shadow, mid, lit, spec shaderRGB, specExplicit bool) []shaderRGB {
	if bands == 2 {
		return []shaderRGB{shadow, lit}
	}
	if bands == 3 {
		return []shaderRGB{shadow, mid, lit}
	}
	// 4+ bands: span shadow -> mid -> lit -> specular (or shadow -> mid -> lit if specular not distinct).
	anchors := []shaderRGB{shadow, mid, lit, spec}
	if !specExplicit && bands == 4 {
		return anchors
	}
	stops := make([]shaderRGB, bands)
	for i := 0; i < bands; i++ {
		t := float64(i) / float64(bands-1)
		scaled := t * float64(len(anchors)-1)
		idx := int(math.Floor(scaled))
		if idx >= len(anchors)-1 {
			stops[i] = anchors[len(anchors)-1]
			continue
		}
		frac := scaled - float64(idx)
		stops[i] = lerpShaderRGB(anchors[idx], anchors[idx+1], frac)
	}
	return stops
}

func evalToonRamp(u float64, stops []shaderRGB, softness float64) shaderRGB {
	n := len(stops)
	if n == 1 {
		return stops[0]
	}
	// Non-overlapping smoothstep transitions keep the cumulative weight monotonically non-decreasing.
	halfWidth := softness * (0.5 / float64(n))
	s := 0.0
	for i := 1; i < n; i++ {
		thresh := float64(i) / float64(n)
		if halfWidth <= 1e-6 {
			if u >= thresh {
				s += 1.0
			}
		} else {
			s += smoothstepShader(thresh-halfWidth, thresh+halfWidth, u)
		}
	}
	idx := int(math.Floor(s))
	if idx >= n-1 {
		return stops[n-1]
	}
	frac := s - float64(idx)
	return lerpShaderRGB(stops[idx], stops[idx+1], frac)
}

// applyWarmTerminatorShift warms a color toward coral/red-orange near the shadow
// terminator while preserving approximate Rec.709 luminance.
func applyWarmTerminatorShift(c shaderRGB, amount float64) shaderRGB {
	if amount <= 0 {
		return c
	}
	targetLuma := c.luma()
	warm := shaderRGB{
		r: clampShader01(c.r + amount*0.55),
		g: clampShader01(c.g + amount*0.04),
		b: clampShader01(c.b - amount*0.35),
	}
	// Re-balance to keep luminance close to targetLuma so monotonic brightness holds.
	warmLuma := warm.luma()
	if warmLuma > 1e-6 && targetLuma > 1e-6 {
		scale := targetLuma / warmLuma
		warm = shaderRGB{warm.r * scale, warm.g * scale, warm.b * scale}.clamp()
	}
	return warm
}

// ---------------------------------------------------------------------------
// 2. Stylized MatCap Sphere Generator (8 presets, AA + edge padding)
// ---------------------------------------------------------------------------

// MatCapOptions configures procedural stylized spherical MatCap synthesis.
type MatCapOptions struct {
	Preset MatCapPreset
	Size   int
}

// MatCapResult holds the generated MatCap image and resolved metadata.
type MatCapResult struct {
	Image  *image.NRGBA
	Preset MatCapPreset
	Size   int
}

// GenerateMatCap renders a deterministic, antialiased spherical MatCap texture with
// radial edge padding outside the unit circle to prevent dark silhouette fringes under
// GPU bilinear filtering.
func GenerateMatCap(opts MatCapOptions) (*MatCapResult, error) {
	preset := opts.Preset
	if preset == "" {
		preset = DefaultMatCapPreset
	}
	var err error
	preset, err = ParseMatCapPreset(string(preset))
	if err != nil {
		return nil, err
	}
	size := opts.Size
	if size == 0 {
		size = DefaultMatCapSize
	}
	if size < MinShaderTextureSize || size > MaxShaderTextureSize {
		return nil, fmt.Errorf("matcap size must be between %d and %d, got %d", MinShaderTextureSize, MaxShaderTextureSize, size)
	}

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	invSize := 1.0 / float64(size)

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// Pixel center in [-1, 1], Y-up for standard view-space normal mapping.
			cx := (float64(x)+0.5)*2.0*invSize - 1.0
			cy := 1.0 - (float64(y)+0.5)*2.0*invSize
			r2 := cx*cx + cy*cy

			var col shaderRGB
			if r2 > 0.88 && r2 < 1.12 {
				// 4x4 supersampling around the sphere rim for clean antialiasing and smooth edge padding.
				var acc shaderRGB
				const sub = 4
				for sy := 0; sy < sub; sy++ {
					for sx := 0; sx < sub; sx++ {
						ox := (float64(x)+(float64(sx)+0.5)/sub)*2.0*invSize - 1.0
						oy := 1.0 - (float64(y)+(float64(sy)+0.5)/sub)*2.0*invSize
						acc = acc.Add(evalMatCapPoint(preset, ox, oy))
					}
				}
				col = acc.scale(1.0 / (sub * sub))
			} else {
				col = evalMatCapPoint(preset, cx, cy)
			}

			img.SetNRGBA(x, y, shaderToNRGBA(col, 1.0))
		}
	}

	return &MatCapResult{
		Image:  img,
		Preset: preset,
		Size:   size,
	}, nil
}

type shaderVec3 struct {
	x, y, z float64
}

func (v shaderVec3) dot(o shaderVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v shaderVec3) scale(s float64) shaderVec3 {
	return shaderVec3{v.x * s, v.y * s, v.z * s}
}

func (v shaderVec3) Add(o shaderVec3) shaderVec3 { return shaderVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v shaderVec3) norm() shaderVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l <= 1e-12 {
		return shaderVec3{0, 0, 1}
	}
	return shaderVec3{v.x / l, v.y / l, v.z / l}
}

func evalMatCapPoint(preset MatCapPreset, px, py float64) shaderRGB {
	r2 := px*px + py*py
	nx, ny := px, py
	nz := 0.0
	if r2 >= 1.0 {
		// Edge padding: project outside pixels onto the unit silhouette rim.
		invR := 1.0 / math.Sqrt(r2)
		nx *= invR
		ny *= invR
		nz = 0.0
	} else {
		nz = math.Sqrt(1.0 - r2)
	}
	n := shaderVec3{nx, ny, nz}
	v := shaderVec3{0, 0, 1} // Orthographic view vector in MatCap space.
	ndotv := clampShader01(n.z)
	fresnel := math.Pow(1.0-ndotv, 3.0)

	switch preset {
	case MatCapClay:
		// Warm sculpting clay with soft top-front studio key and gentle cool fill (horizontally symmetric).
		keyDir := shaderVec3{0.0, 0.58, 0.81}.norm()
		fillDir := shaderVec3{0.0, -0.75, 0.66}.norm()
		ndl := clampShader01(n.dot(keyDir)*0.5 + 0.5)
		fill := clampShader01(n.dot(fillDir))
		h := keyDir.Add(v).norm()
		spec := math.Pow(clampShader01(n.dot(h)), 18.0)

		shadow := shaderRGB{0.34, 0.16, 0.12}
		mid := shaderRGB{0.68, 0.34, 0.25}
		lit := shaderRGB{0.89, 0.56, 0.44}
		base := lerpShaderRGB(shadow, mid, smoothstepShader(0.15, 0.58, ndl))
		base = lerpShaderRGB(base, lit, smoothstepShader(0.55, 0.96, ndl))
		base = base.Add(shaderRGB{0.08, 0.09, 0.13}.scale(fill * 0.45))
		base = base.Add(shaderRGB{0.96, 0.78, 0.68}.scale(spec * 0.22))
		base = base.Add(shaderRGB{0.55, 0.35, 0.30}.scale(fresnel * 0.18))
		return base.clamp()

	case MatCapAnimeSkin:
		// Stylized cel-shaded anime skin with warm peach lit tone, coral terminator and cool shadow.
		keyDir := shaderVec3{-0.38, 0.52, 0.76}.norm()
		ndl := n.dot(keyDir)*0.5 + 0.5
		h := keyDir.Add(v).norm()
		spec := smoothstepShader(0.92, 0.96, n.dot(h))

		shadow := shaderRGB{0.62, 0.44, 0.54}
		term := shaderRGB{0.92, 0.54, 0.48}
		lit := shaderRGB{0.99, 0.85, 0.76}
		band := smoothstepShader(0.46, 0.54, ndl)
		col := lerpShaderRGB(shadow, lit, band)
		// Warm subsurface coral stripe right on the terminator.
		termDist := (ndl - 0.50) / 0.075
		termBell := math.Exp(-0.5 * termDist * termDist)
		col = lerpShaderRGB(col, term, termBell*0.45)
		col = lerpShaderRGB(col, shaderRGB{1.0, 0.96, 0.93}, spec*0.55)
		// Crisp stylized rim light on the key side.
		rimSide := smoothstepShader(-0.1, 0.6, n.dot(keyDir))
		rim := smoothstepShader(0.42, 0.58, math.Pow(1.0-ndotv, 2.5)) * rimSide
		col = col.Add(shaderRGB{1.0, 0.93, 0.85}.scale(rim * 0.30))
		return col.clamp()

	case MatCapChrome:
		// Studio chrome sphere with sharp horizon line and symmetric overhead softbox reflection.
		reflY := 2.0*n.z*n.y - v.y // reflection of view vector across normal
		reflX := 2.0*n.z*n.x - v.x
		horizon := smoothstepShader(-0.08, 0.08, reflY)
		ground := lerpShaderRGB(shaderRGB{0.10, 0.12, 0.16}, shaderRGB{0.26, 0.28, 0.34}, smoothstepShader(-0.9, -0.05, reflY))
		sky := lerpShaderRGB(shaderRGB{0.62, 0.70, 0.80}, shaderRGB{0.92, 0.96, 1.0}, smoothstepShader(0.05, 0.85, reflY))
		col := lerpShaderRGB(ground, sky, horizon)
		// Overhead symmetric studio softbox.
		softbox := smoothstepShader(0.32, 0.55, reflY) * smoothstepShader(0.55, 0.20, math.Abs(reflX))
		col = lerpShaderRGB(col, shaderRGB{1.0, 1.0, 1.0}, softbox*0.85)
		// Dark studio band just below horizon for metallic contrast.
		band := math.Exp(-math.Pow((reflY+0.12)/0.10, 2.0))
		col = col.scale(1.0 - 0.55*band)
		col = col.Add(shaderRGB{0.85, 0.90, 0.98}.scale(fresnel * 0.35))
		return col.clamp()

	case MatCapJade:
		// Translucent emerald/celadon jade with symmetric top light, subsurface glow and glossy coat.
		keyDir := shaderVec3{0.0, 0.62, 0.78}.norm()
		ndl := clampShader01(n.dot(keyDir)*0.5 + 0.5)
		h := keyDir.Add(v).norm()
		spec := math.Pow(clampShader01(n.dot(h)), 72.0)

		deep := shaderRGB{0.05, 0.24, 0.22}
		body := shaderRGB{0.16, 0.58, 0.46}
		glow := shaderRGB{0.58, 0.92, 0.72}
		col := lerpShaderRGB(deep, body, smoothstepShader(0.12, 0.78, ndl))
		// Translucent subsurface scatter glow near grazing angles and mid-lit region.
		sss := math.Pow(1.0-ndotv, 1.6) * (0.45 + 0.55*ndl)
		col = lerpShaderRGB(col, glow, clampShader01(sss*0.65))
		col = col.Add(shaderRGB{0.95, 1.0, 0.97}.scale(spec * 0.85))
		return col.clamp()

	case MatCapGold:
		// Rich metallic gold with symmetric warm studio specular and bronze-amber shadow.
		keyDir := shaderVec3{0.0, 0.55, 0.83}.norm()
		ndl := clampShader01(n.dot(keyDir)*0.5 + 0.5)
		h := keyDir.Add(v).norm()
		broadSpec := math.Pow(clampShader01(n.dot(h)), 12.0)
		sharpSpec := math.Pow(clampShader01(n.dot(h)), 64.0)

		shadow := shaderRGB{0.26, 0.14, 0.03}
		mid := shaderRGB{0.78, 0.54, 0.14}
		lit := shaderRGB{0.98, 0.82, 0.36}
		col := lerpShaderRGB(shadow, mid, smoothstepShader(0.12, 0.55, ndl))
		col = lerpShaderRGB(col, lit, smoothstepShader(0.50, 0.92, ndl))
		col = col.Add(shaderRGB{1.0, 0.86, 0.45}.scale(broadSpec * 0.32))
		col = col.Add(shaderRGB{1.0, 0.97, 0.85}.scale(sharpSpec * 0.75))
		col = col.Add(shaderRGB{0.96, 0.74, 0.28}.scale(fresnel * 0.30))
		return col.clamp()

	case MatCapRimCyber:
		// Dark indigo-slate core with dual opposing electric cyan & neon magenta Fresnel rims.
		keyDir := shaderVec3{0.0, 0.45, 0.89}.norm()
		ndl := clampShader01(n.dot(keyDir)*0.5 + 0.5)
		core := lerpShaderRGB(shaderRGB{0.06, 0.07, 0.13}, shaderRGB{0.16, 0.20, 0.32}, ndl)

		rimPow := math.Pow(1.0-ndotv, 2.2)
		cyanMask := smoothstepShader(-0.15, 0.65, -n.x)
		magentaMask := smoothstepShader(-0.15, 0.65, n.x)
		cyanRim := shaderRGB{0.05, 0.92, 1.0}.scale(rimPow * cyanMask * 1.15)
		magentaRim := shaderRGB{1.0, 0.14, 0.68}.scale(rimPow * magentaMask * 1.15)

		h := shaderVec3{-0.35, 0.55, 0.75}.norm().Add(v).norm()
		spec := smoothstepShader(0.94, 0.98, n.dot(h))
		col := core.Add(cyanRim).Add(magentaRim).Add(shaderRGB{0.85, 0.96, 1.0}.scale(spec * 0.65))
		return col.clamp()

	case MatCapVelvet:
		// Deep plum/burgundy fabric with symmetric soft core and silky grazing sheen.
		keyDir := shaderVec3{0.0, 0.50, 0.86}.norm()
		ndl := clampShader01(n.dot(keyDir)*0.5 + 0.5)
		core := lerpShaderRGB(shaderRGB{0.12, 0.03, 0.09}, shaderRGB{0.34, 0.09, 0.22}, ndl)
		sheen := math.Pow(1.0-ndotv, 1.8)
		sheenCol := shaderRGB{0.86, 0.52, 0.72}
		col := lerpShaderRGB(core, sheenCol, clampShader01(sheen*0.85))
		return col.clamp()

	case MatCapSketch:
		// Warm paper-white toon sphere with stepped ink shading, diagonal crosshatching and dark rim contour.
		keyDir := shaderVec3{-0.42, 0.56, 0.71}.norm()
		ndl := clampShader01(n.dot(keyDir)*0.5 + 0.5)
		paper := shaderRGB{0.96, 0.94, 0.89}
		ink := shaderRGB{0.14, 0.13, 0.16}

		// Diagonal graphite hatch lines in shadow regions.
		diag1 := math.Sin((nx + ny) * 44.0)
		diag2 := math.Sin((nx - ny) * 44.0)
		tone := 1.0
		if ndl < 0.62 {
			line1 := smoothstepShader(-0.25, 0.25, diag1)
			tone = math.Min(tone, 0.52+0.48*line1)
		}
		if ndl < 0.40 {
			line2 := smoothstepShader(-0.20, 0.20, diag2)
			tone = math.Min(tone, 0.28+0.72*line2)
		}
		if ndl < 0.22 {
			tone *= 0.62
		}
		// Dark ink silhouette contour near grazing angle.
		outline := smoothstepShader(0.18, 0.34, ndotv)
		tone *= 0.22 + 0.78*outline
		return lerpShaderRGB(ink, paper, clampShader01(tone))
	}

	return shaderRGB{0.5, 0.5, 0.5}
}

// ---------------------------------------------------------------------------
// 3. Seamless 4-Level Tonal Art Map (TAM) Crosshatch / Halftone Pack
// ---------------------------------------------------------------------------

// HatchOptions configures 4-level seamless Tonal Art Map (TAM) synthesis.
type HatchOptions struct {
	Pattern HatchPattern
	Size    int
	Scale   int
	Seed    int64
}

// HatchResult holds the 4 individual grayscale TAM levels (0=lightest .. 3=darkest)
// and the packed 4-channel RGBA TAM image (R=L0, G=L1, B=L2, A=L3).
type HatchResult struct {
	Levels  [4]*image.Gray
	Packed  *image.NRGBA
	Pattern HatchPattern
	Size    int
	Scale   int
	Seed    int64
}

// GenerateHatch synthesizes a deterministic, seamlessly tileable 4-level Tonal Art Map
// (TAM) in white-paper / dark-ink convention (level 0 lightest -> level 3 darkest).
func GenerateHatch(opts HatchOptions) (*HatchResult, error) {
	pattern := opts.Pattern
	if pattern == "" {
		pattern = DefaultHatchPattern
	}
	var err error
	pattern, err = ParseHatchPattern(string(pattern))
	if err != nil {
		return nil, err
	}
	size := opts.Size
	if size == 0 {
		size = DefaultHatchSize
	}
	if size < MinShaderTextureSize || size > MaxShaderTextureSize {
		return nil, fmt.Errorf("hatch size must be between %d and %d, got %d", MinShaderTextureSize, MaxShaderTextureSize, size)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = DefaultHatchScale
	}
	if scale < MinHatchScale || scale > MaxHatchScale {
		return nil, fmt.Errorf("hatch scale must be between %d and %d, got %d", MinHatchScale, MaxHatchScale, scale)
	}
	seed := opts.Seed
	if seed == 0 {
		seed = DefaultHatchSeed
	}

	var levels [4]*image.Gray
	for i := 0; i < 4; i++ {
		levels[i] = image.NewGray(image.Rect(0, 0, size, size))
	}
	packed := image.NewNRGBA(image.Rect(0, 0, size, size))

	// Pre-generate toroidal stipple points once if pattern is stipple.
	var stipplePts []stippleDot
	if pattern == HatchStipple {
		stipplePts = buildStippleDots(scale, seed)
	}

	invSize := 1.0 / float64(size)
	aaWidth := 1.25 * invSize

	for y := 0; y < size; y++ {
		v := float64(y) * invSize
		for x := 0; x < size; x++ {
			u := float64(x) * invSize
			var vals [4]float64
			switch pattern {
			case HatchCrosshatch:
				vals = evalCrosshatchTAM(u, v, float64(scale), aaWidth, seed)
			case HatchHalftone:
				vals = evalHalftoneTAM(u, v, float64(scale), aaWidth)
			case HatchStipple:
				vals = evalStippleTAM(u, v, stipplePts, aaWidth)
			case HatchWoodcut:
				vals = evalWoodcutTAM(u, v, float64(scale), aaWidth, seed)
			}

			var ch [4]uint8
			for i := 0; i < 4; i++ {
				g := shaderToGray8(vals[i])
				levels[i].SetGray(x, y, g)
				ch[i] = g.Y
			}
			packed.SetNRGBA(x, y, color.NRGBA{R: ch[0], G: ch[1], B: ch[2], A: ch[3]})
		}
	}

	return &HatchResult{
		Levels:  levels,
		Packed:  packed,
		Pattern: pattern,
		Size:    size,
		Scale:   scale,
		Seed:    seed,
	}, nil
}

// periodicLineStroke returns 0 at the ink line center and 1 on white paper,
// wrapping seamlessly on [0, 1)^2 because freq is an integer multiple of 1.
func periodicLineStroke(phase, halfThickness, aa float64) float64 {
	f := phase - math.Floor(phase)
	d := math.Min(f, 1.0-f)
	return smoothstepShader(halfThickness-aa, halfThickness+aa, d)
}

func evalCrosshatchTAM(u, v, scale, aa float64, seed int64) [4]float64 {
	// Subtle periodic hand-drawn wobble (integer harmonics -> exact seamless wrap).
	p1 := float64(seed&0xff) * 0.0245
	wobble1 := 0.045 * math.Sin(2*math.Pi*(u*2.0-v*2.0)+p1)
	wobble2 := 0.045 * math.Sin(2*math.Pi*(u*2.0+v*2.0)+p1*1.7)
	scaledAA := aa * scale

	// Level 0: sparse +45 deg strokes (frequency = scale).
	l0 := periodicLineStroke((u+v)*scale+wobble1, 0.09, scaledAA)

	// Level 1: nests Level 0 + intermediate +45 deg strokes (shifted by 0.5).
	l1Add := periodicLineStroke((u+v)*scale+0.5+wobble1*0.8, 0.10, scaledAA)
	l1 := math.Min(l0, l1Add)

	// Level 2: nests Level 1 + -45 deg cross strokes.
	l2Add := periodicLineStroke((u-v)*scale+wobble2, 0.11, scaledAA)
	l2 := math.Min(l1, l2Add)

	// Level 3: nests Level 2 + denser -45 deg cross + horizontal strokes.
	l3AddA := periodicLineStroke((u-v)*scale+0.5+wobble2*0.8, 0.12, scaledAA)
	l3AddB := periodicLineStroke(v*scale+0.03*math.Sin(2*math.Pi*u*2.0+p1), 0.11, scaledAA)
	l3 := math.Min(l2, math.Min(l3AddA, l3AddB))

	return [4]float64{l0, l1, l2, l3}
}

func evalHalftoneTAM(u, v, scale, aa float64) [4]float64 {
	// Staggered 45-degree Ben-Day dot lattice periodic on [0, 1)^2:
	// two sub-grids offset by (0.5, 0.5) in cell space give exact seamless tiling.
	gx := u * scale
	gy := v * scale
	d1 := cellCenterDist(gx, gy)
	d2 := cellCenterDist(gx+0.5, gy+0.5)
	d := math.Min(d1, d2)

	scaledAA := aa * scale
	radii := [4]float64{0.15, 0.24, 0.34, 0.45}
	var out [4]float64
	for i, r := range radii {
		out[i] = smoothstepShader(r-scaledAA, r+scaledAA, d)
	}
	return out
}

func cellCenterDist(gx, gy float64) float64 {
	fx := gx - math.Floor(gx) - 0.5
	fy := gy - math.Floor(gy) - 0.5
	return math.Sqrt(fx*fx + fy*fy)
}

type stippleDot struct {
	u, v   float64
	radius float64
	level  int // first TAM level (0..3) at which this dot appears
}

func buildStippleDots(scale int, seed int64) []stippleDot {
	// Deterministic toroidal jittered grid with 4 nested density tiers.
	grid := scale * 2
	if grid < 4 {
		grid = 4
	}
	if grid > 48 {
		grid = 48
	}
	dots := make([]stippleDot, 0, grid*grid)
	cell := 1.0 / float64(grid)
	for gy := 0; gy < grid; gy++ {
		for gx := 0; gx < grid; gx++ {
			h0 := hashShader2D(gx, gy, uint64(seed))
			h1 := hashShader2D(gx+1013, gy+2027, uint64(seed)^0x517cc1b727220a95)
			h2 := hashShader2D(gx+4099, gy+8191, uint64(seed)^0x9e3779b97f4a7c15)

			// Assign tier 0..3 using deterministic Bayer-like hash so dots spread evenly.
			tier := int(math.Floor(h2 * 4.0))
			if tier > 3 {
				tier = 3
			}
			u := (float64(gx) + 0.15 + 0.70*h0) * cell
			v := (float64(gy) + 0.15 + 0.70*h1) * cell
			radius := cell * (0.28 + 0.14*hashShader2D(gx+7, gy+13, uint64(seed)+99))
			dots = append(dots, stippleDot{u: u, v: v, radius: radius, level: tier})
		}
	}
	return dots
}

func evalStippleTAM(u, v float64, dots []stippleDot, aa float64) [4]float64 {
	out := [4]float64{1, 1, 1, 1}
	for _, d := range dots {
		du := math.Abs(u - d.u)
		if du > 0.5 {
			du = 1.0 - du
		}
		dv := math.Abs(v - d.v)
		if dv > 0.5 {
			dv = 1.0 - dv
		}
		// Quick bounding-box reject before sqrt.
		maxR := d.radius + aa
		if du > maxR || dv > maxR {
			continue
		}
		dist := math.Sqrt(du*du + dv*dv)
		val := smoothstepShader(d.radius-aa, d.radius+aa, dist)
		for lvl := d.level; lvl < 4; lvl++ {
			if val < out[lvl] {
				out[lvl] = val
			}
		}
	}
	return out
}

func evalWoodcutTAM(u, v, scale, aa float64, seed int64) [4]float64 {
	// Periodic woodcut/linocut carved waves on [0, 1)^2.
	p := float64(seed&0xff) * 0.0245
	wave := 0.28*math.Sin(2*math.Pi*u*2.0+p) + 0.12*math.Cos(2*math.Pi*(u*4.0+v)+p*1.3)
	phase := v*scale + wave
	scaledAA := aa * scale

	// Thickening carved lines across levels 0..3 with secondary fine grooves in levels 2..3.
	l0 := periodicLineStroke(phase, 0.10, scaledAA)
	l1 := periodicLineStroke(phase, 0.20, scaledAA)
	l2Main := periodicLineStroke(phase, 0.29, scaledAA)
	l2Sub := periodicLineStroke(phase+0.5, 0.08, scaledAA)
	l2 := math.Min(l2Main, l2Sub)
	l3Main := periodicLineStroke(phase, 0.36, scaledAA)
	l3Sub := periodicLineStroke(phase+0.5, 0.15, scaledAA)
	l3 := math.Min(l3Main, l3Sub)

	return [4]float64{l0, l1, l2, l3}
}

func hashShader2D(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h&0xffffffff) / float64(0x100000000)
}

// ---------------------------------------------------------------------------
// 4. 2D Fresnel Rim-Light LUT (N·V x N·L)
// ---------------------------------------------------------------------------

// RimLUTOptions configures 2D Fresnel view-angle vs light-angle rim-light LUT synthesis.
type RimLUTOptions struct {
	Width     int
	Height    int
	Power     float64
	Threshold float64
	Softness  float64
	RimColor  string
}

// RimLUTResult holds the generated 2D rim-light LUT image and resolved parameters.
type RimLUTResult struct {
	Image     *image.NRGBA
	Width     int
	Height    int
	Power     float64
	Threshold float64
	Softness  float64
	RimColor  string
}

// GenerateRimLUT synthesizes a deterministic 2D Fresnel rim-light lookup table:
//   - X axis (left to right): N·V from 0 (grazing silhouette) to 1 (camera-facing)
//   - Y axis (top to bottom): N·L from 1 (direct light) to 0 (shadowed/backlit)
func GenerateRimLUT(opts RimLUTOptions) (*RimLUTResult, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultRimLUTSize
	}
	h := opts.Height
	if h == 0 {
		h = DefaultRimLUTSize
	}
	if w < MinShaderTextureSize || w > MaxShaderTextureSize {
		return nil, fmt.Errorf("rim-lut width must be between %d and %d, got %d", MinShaderTextureSize, MaxShaderTextureSize, w)
	}
	if h < MinShaderTextureSize || h > MaxShaderTextureSize {
		return nil, fmt.Errorf("rim-lut height must be between %d and %d, got %d", MinShaderTextureSize, MaxShaderTextureSize, h)
	}
	power := opts.Power
	if power == 0 {
		power = DefaultRimPower
	}
	if math.IsNaN(power) || math.IsInf(power, 0) || power <= 0 {
		return nil, fmt.Errorf("power must be > 0, got %v", power)
	}
	threshold := opts.Threshold
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
		return nil, fmt.Errorf("threshold must be between 0 and 1, got %v", threshold)
	}
	softness := opts.Softness
	if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < 0 || softness > 1 {
		return nil, fmt.Errorf("softness must be between 0 and 1, got %v", softness)
	}

	rimCol, rimHex, err := parseShaderRGBOrDefault(opts.RimColor, DefaultRimColor)
	if err != nil {
		return nil, diag.Usagef("-rim-color: %v", err)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sw := math.Max(0.01, softness*0.5)

	for y := 0; y < h; y++ {
		// Top row (y=0) is N·L = 1 (lit), bottom row (y=h-1) is N·L = 0 (shadow).
		ndotl := 1.0
		if h > 1 {
			ndotl = 1.0 - float64(y)/float64(h-1)
		}
		lightMask := 0.25 + 0.75*ndotl

		for x := 0; x < w; x++ {
			ndotv := 0.0
			if w > 1 {
				ndotv = float64(x) / float64(w-1)
			}
			fresnel := math.Pow(1.0-ndotv, power)
			raw := fresnel * lightMask

			intensity := raw
			if threshold > 0 {
				intensity = smoothstepShader(threshold-sw, threshold+sw, raw)
			}
			col := rimCol.scale(intensity)
			img.SetNRGBA(x, y, shaderToNRGBA(col, 1.0))
		}
	}

	return &RimLUTResult{
		Image:     img,
		Width:     w,
		Height:    h,
		Power:     power,
		Threshold: threshold,
		Softness:  softness,
		RimColor:  rimHex,
	}, nil
}

// ---------------------------------------------------------------------------
// 5. Combined Stylized Shader Pack
// ---------------------------------------------------------------------------

// ShaderPackOptions configures combined generation of all 4 stylized shader LUTs.
type ShaderPackOptions struct {
	ToonRamp ToonRampOptions
	MatCap   MatCapOptions
	Hatch    HatchOptions
	RimLUT   RimLUTOptions
}

// ShaderPackResult bundles all 4 stylized shader lookup textures.
type ShaderPackResult struct {
	ToonRamp *ToonRampResult
	MatCap   *MatCapResult
	Hatch    *HatchResult
	RimLUT   *RimLUTResult
}

// GenerateShaderPack generates toon_ramp, matcap, tam (hatch) and rim_lut together.
func GenerateShaderPack(opts ShaderPackOptions) (*ShaderPackResult, error) {
	ramp, err := GenerateToonRamp(opts.ToonRamp)
	if err != nil {
		return nil, fmt.Errorf("toon-ramp: %w", err)
	}
	matcap, err := GenerateMatCap(opts.MatCap)
	if err != nil {
		return nil, fmt.Errorf("matcap: %w", err)
	}
	hatch, err := GenerateHatch(opts.Hatch)
	if err != nil {
		return nil, fmt.Errorf("hatch: %w", err)
	}
	rim, err := GenerateRimLUT(opts.RimLUT)
	if err != nil {
		return nil, fmt.Errorf("rim-lut: %w", err)
	}
	return &ShaderPackResult{
		ToonRamp: ramp,
		MatCap:   matcap,
		Hatch:    hatch,
		RimLUT:   rim,
	}, nil
}
