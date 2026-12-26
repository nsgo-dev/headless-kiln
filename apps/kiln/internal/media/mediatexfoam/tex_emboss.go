package mediatexfoam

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

// Supported blend modes for EmbossTex.
const (
	TexEmbossBlendReplace  = "replace"
	TexEmbossBlendOverlay  = "overlay"
	TexEmbossBlendMultiply = "multiply"
)

const (
	tembDefaultAngle       = 315.0
	tembDefaultElevation   = 45.0
	tembDefaultStrength    = 2.0
	tembDefaultAmbient     = 0.35
	tembDefaultSpecular    = 0.0
	tembDefaultLightColor  = "#ffffff"
	tembDefaultShadowColor = "#000000"
	tembSpecularExponent   = 32.0
)

// TexEmbossOptions configures EmbossTex and EmbossTexFile.
// Use DefaultTexEmbossOptions when overriding non-zero defaults to zero or false
// (such as Angle: 0, Ambient: 0, or Tileable: false); a bare zero-value
// TexEmbossOptions{} applies all defaults (Angle=315, Elevation=45,
// Strength=2.0, Ambient=0.35, Specular=0.0, Blend="replace",
// LightColor="#ffffff", ShadowColor="#000000", Tileable=true).
type TexEmbossOptions struct {
	// Angle is the light's azimuth in degrees, clockwise from the top of the image: 0 top, 90 right, 315 top-left.
	Angle        float64
	AngleSet     bool
	Elevation    float64
	ElevationSet bool
	Strength     float64
	StrengthSet  bool
	Ambient      float64
	AmbientSet   bool
	Specular     float64
	SpecularSet  bool
	Blend        string
	LightColor   string
	ShadowColor  string
	Tileable     bool
	TileableSet  bool
}

// DefaultTexEmbossOptions returns emboss relief options with all defaults explicitly set.
func DefaultTexEmbossOptions() TexEmbossOptions {
	return TexEmbossOptions{
		Angle:        tembDefaultAngle,
		AngleSet:     true,
		Elevation:    tembDefaultElevation,
		ElevationSet: true,
		Strength:     tembDefaultStrength,
		StrengthSet:  true,
		Ambient:      tembDefaultAmbient,
		AmbientSet:   true,
		Specular:     tembDefaultSpecular,
		SpecularSet:  true,
		Blend:        TexEmbossBlendReplace,
		LightColor:   tembDefaultLightColor,
		ShadowColor:  tembDefaultShadowColor,
		Tileable:     true,
		TileableSet:  true,
	}
}

// TexEmbossReport summarizes a completed directional emboss / shaded-relief pass.
type TexEmbossReport struct {
	Input       string  `json:"input,omitempty"`
	Output      string  `json:"output,omitempty"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Angle       float64 `json:"angle"`
	Elevation   float64 `json:"elevation"`
	Strength    float64 `json:"strength"`
	Ambient     float64 `json:"ambient"`
	Specular    float64 `json:"specular"`
	Blend       string  `json:"blend"`
	LightColor  string  `json:"lightColor"`
	ShadowColor string  `json:"shadowColor"`
	Tileable    bool    `json:"tileable"`
	MeanShade   float64 `json:"meanShade"`
	MinShade    float64 `json:"minShade"`
	MaxShade    float64 `json:"maxShade"`
}

type tembRGB struct {
	r, g, b float64
}

type tembResolved struct {
	angle       float64
	elevation   float64
	strength    float64
	ambient     float64
	specular    float64
	blend       string
	lightColor  tembRGB
	lightHex    string
	shadowColor tembRGB
	shadowHex   string
	tileable    bool
}

// EmbossTex applies a deterministic directional relief-lighting / emboss filter
// to src using Sobel luminance gradients, Lambertian diffuse + optional
// Blinn-Phong specular shading, and selectable blend modes while preserving the
// input alpha channel.
func EmbossTex(src image.Image, opts TexEmbossOptions) (*image.NRGBA, TexEmbossReport, error) {
	if src == nil {
		return nil, TexEmbossReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexEmbossReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tembResolveOptions(opts)
	if err != nil {
		return nil, TexEmbossReport{}, err
	}

	n := w * h
	luma := make([]float64, n)
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			luma[row+x] = 0.2126*r + 0.7152*g + 0.0722*b
		}
	}

	// cfg.angle runs clockwise from the top of the image, as kiln texbevel's -light-angle does; azRad runs counterclockwise from +X with +Y up.
	azRad := (90 - cfg.angle) * math.Pi / 180.0
	elRad := cfg.elevation * math.Pi / 180.0
	cosEl := math.Cos(elRad)
	lx := cosEl * math.Cos(azRad)
	ly := cosEl * math.Sin(azRad)
	lz := math.Sin(elRad)

	// Blinn-Phong halfway vector H = normalize(L + V) with V = (0, 0, 1).
	hx := lx
	hy := ly
	hz := lz + 1.0
	hLen := math.Sqrt(hx*hx + hy*hy + hz*hz)
	if hLen > 0 {
		hx /= hLen
		hy /= hLen
		hz /= hLen
	}

	// Reference shade on a flat horizontal surface N = (0, 0, 1), used to center
	// overlay mode around 0.5 so flat areas preserve the original albedo.
	flatShade := cfg.ambient + (1.0-cfg.ambient)*lz
	if cfg.specular > 0 && lz > 0 && hz > 0 {
		flatShade += cfg.specular * math.Pow(hz, tembSpecularExponent)
	}
	flatShade = mediatexpack.Clamp01(flatShade)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	sumShade := 0.0
	minShade := 1.0
	maxShade := 0.0

	for y := range h {
		ym := tembCoord(y-1, h, cfg.tileable) * w
		y0 := y * w
		yp := tembCoord(y+1, h, cfg.tileable) * w
		sRow := y * in.Stride
		dRow := y * out.Stride

		for x := range w {
			xm := tembCoord(x-1, w, cfg.tileable)
			xp := tembCoord(x+1, w, cfg.tileable)

			l00 := luma[ym+xm]
			l10 := luma[ym+x]
			l20 := luma[ym+xp]
			l01 := luma[y0+xm]
			l21 := luma[y0+xp]
			l02 := luma[yp+xm]
			l12 := luma[yp+x]
			l22 := luma[yp+xp]

			// Sobel gradients in +X right, +Y up coordinates.
			gx := ((l20 + 2.0*l21 + l22) - (l00 + 2.0*l01 + l02)) * 0.25
			gy := ((l00 + 2.0*l10 + l20) - (l02 + 2.0*l12 + l22)) * 0.25

			nx := -gx * cfg.strength
			ny := -gy * cfg.strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			ndotl := nx*lx + ny*ly + nz*lz
			if ndotl < 0 {
				ndotl = 0
			}
			shade := cfg.ambient + (1.0-cfg.ambient)*ndotl
			if cfg.specular > 0 && ndotl > 0 {
				ndoth := nx*hx + ny*hy + nz*hz
				if ndoth > 0 {
					shade += cfg.specular * math.Pow(ndoth, tembSpecularExponent)
				}
			}
			shade = mediatexpack.Clamp01(shade)

			sumShade += shade
			if shade < minShade {
				minShade = shade
			}
			if shade > maxShade {
				maxShade = shade
			}

			sOff := sRow + x*4
			dOff := dRow + x*4

			var outR, outG, outB float64
			switch cfg.blend {
			case TexEmbossBlendReplace:
				outR = tembLerp(cfg.shadowColor.r, cfg.lightColor.r, shade)
				outG = tembLerp(cfg.shadowColor.g, cfg.lightColor.g, shade)
				outB = tembLerp(cfg.shadowColor.b, cfg.lightColor.b, shade)
			case TexEmbossBlendOverlay:
				ov := mediatexpack.Clamp01(0.5 + (shade - flatShade))
				sr := tembLerp(cfg.shadowColor.r, cfg.lightColor.r, ov)
				sg := tembLerp(cfg.shadowColor.g, cfg.lightColor.g, ov)
				sb := tembLerp(cfg.shadowColor.b, cfg.lightColor.b, ov)
				br := float64(in.Pix[sOff+0]) / 255.0
				bg := float64(in.Pix[sOff+1]) / 255.0
				bb := float64(in.Pix[sOff+2]) / 255.0
				outR = tembOverlayChannel(br, sr)
				outG = tembOverlayChannel(bg, sg)
				outB = tembOverlayChannel(bb, sb)
			case TexEmbossBlendMultiply:
				sr := tembLerp(cfg.shadowColor.r, cfg.lightColor.r, shade)
				sg := tembLerp(cfg.shadowColor.g, cfg.lightColor.g, shade)
				sb := tembLerp(cfg.shadowColor.b, cfg.lightColor.b, shade)
				br := float64(in.Pix[sOff+0]) / 255.0
				bg := float64(in.Pix[sOff+1]) / 255.0
				bb := float64(in.Pix[sOff+2]) / 255.0
				outR = br * sr
				outG = bg * sg
				outB = bb * sb
			}

			out.Pix[dOff+0] = mediatexpack.QuantizeU8(outR)
			out.Pix[dOff+1] = mediatexpack.QuantizeU8(outG)
			out.Pix[dOff+2] = mediatexpack.QuantizeU8(outB)
			out.Pix[dOff+3] = in.Pix[sOff+3]
		}
	}

	report := TexEmbossReport{
		Width:       w,
		Height:      h,
		Angle:       cfg.angle,
		Elevation:   cfg.elevation,
		Strength:    cfg.strength,
		Ambient:     cfg.ambient,
		Specular:    cfg.specular,
		Blend:       cfg.blend,
		LightColor:  cfg.lightHex,
		ShadowColor: cfg.shadowHex,
		Tileable:    cfg.tileable,
		MeanShade:   tembRound6(sumShade / float64(n)),
		MinShade:    tembRound6(minShade),
		MaxShade:    tembRound6(maxShade),
	}
	return out, report, nil
}

// EmbossTexFile reads an input image from inPath, applies EmbossTex, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func EmbossTexFile(inPath, outPath string, opts TexEmbossOptions) (TexEmbossReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexEmbossReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexEmbossReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tembResolveOptions(opts); err != nil {
		return TexEmbossReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexEmbossReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexEmbossReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexEmbossReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := EmbossTex(src, opts)
	if err != nil {
		return TexEmbossReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexEmbossReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexEmbossReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tembResolveOptions(opts TexEmbossOptions) (tembResolved, error) {
	angle := opts.Angle
	if !opts.AngleSet && angle == 0 {
		angle = tembDefaultAngle
	}
	if math.IsNaN(angle) || math.IsInf(angle, 0) {
		return tembResolved{}, fmt.Errorf("media: angle must be finite, got %v", angle)
	}

	elevation := opts.Elevation
	if !opts.ElevationSet && elevation == 0 {
		elevation = tembDefaultElevation
	}
	if err := tembCheckRange("elevation", elevation, 5.0, 89.0); err != nil {
		return tembResolved{}, err
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = tembDefaultStrength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
		return tembResolved{}, fmt.Errorf("media: strength must be greater than 0, got %v", strength)
	}

	ambient := opts.Ambient
	if !opts.AmbientSet && ambient == 0 {
		ambient = tembDefaultAmbient
	}
	if err := tembCheckRange("ambient", ambient, 0.0, 1.0); err != nil {
		return tembResolved{}, err
	}

	specular := opts.Specular
	if !opts.SpecularSet && specular == 0 {
		specular = tembDefaultSpecular
	}
	if err := tembCheckRange("specular", specular, 0.0, 1.0); err != nil {
		return tembResolved{}, err
	}

	blend := strings.ToLower(strings.TrimSpace(opts.Blend))
	if blend == "" {
		blend = TexEmbossBlendReplace
	}
	switch blend {
	case TexEmbossBlendReplace, TexEmbossBlendOverlay, TexEmbossBlendMultiply:
	default:
		return tembResolved{}, fmt.Errorf("media: blend must be %q, %q, or %q, got %q",
			TexEmbossBlendReplace, TexEmbossBlendOverlay, TexEmbossBlendMultiply, opts.Blend)
	}

	lightRaw := strings.TrimSpace(opts.LightColor)
	if lightRaw == "" {
		lightRaw = tembDefaultLightColor
	}
	lightCol, lightHex, err := tembParseHexColor("light-color", lightRaw)
	if err != nil {
		return tembResolved{}, err
	}

	shadowRaw := strings.TrimSpace(opts.ShadowColor)
	if shadowRaw == "" {
		shadowRaw = tembDefaultShadowColor
	}
	shadowCol, shadowHex, err := tembParseHexColor("shadow-color", shadowRaw)
	if err != nil {
		return tembResolved{}, err
	}

	tileable := opts.Tileable
	if !opts.TileableSet {
		tileable = true
	}

	return tembResolved{
		angle:       angle,
		elevation:   elevation,
		strength:    strength,
		ambient:     ambient,
		specular:    specular,
		blend:       blend,
		lightColor:  lightCol,
		lightHex:    lightHex,
		shadowColor: shadowCol,
		shadowHex:   shadowHex,
		tileable:    tileable,
	}, nil
}

func tembCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tembParseHexColor(name, raw string) (tembRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return tembRGB{}, "", fmt.Errorf("media: %s must be #RRGGBB or #RGB hex, got %q", name, raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tembRGB{}, "", fmt.Errorf("media: %s must be #RRGGBB or #RGB hex, got %q", name, raw)
	}
	r := uint8((v >> 16) & 0xff)
	g := uint8((v >> 8) & 0xff)
	b := uint8(v & 0xff)
	return tembRGB{
		r: float64(r) / 255.0,
		g: float64(g) / 255.0,
		b: float64(b) / 255.0,
	}, fmt.Sprintf("#%02x%02x%02x", r, g, b), nil
}

func tembLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tembOverlayChannel(base, blend float64) float64 {
	if base < 0.5 {
		return mediatexpack.Clamp01(2.0 * base * blend)
	}
	return mediatexpack.Clamp01(1.0 - 2.0*(1.0-base)*(1.0-blend))
}

func tembCoord(i, n int, tileable bool) int {
	if tileable {
		r := i % n
		if r < 0 {
			r += n
		}
		return r
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func tembRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
