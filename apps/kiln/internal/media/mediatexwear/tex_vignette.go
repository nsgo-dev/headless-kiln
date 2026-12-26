package mediatexwear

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

// Supported shapes and modes for VignetteTex and VignetteTexFile.
const (
	TexVignetteShapeCircle       = "circle"
	TexVignetteShapeBox          = "box"
	TexVignetteShapeSuperellipse = "superellipse"

	TexVignetteModeAlpha  = "alpha"
	TexVignetteModeDarken = "darken"
	TexVignetteModeColor  = "color"
)

const (
	tvigDefaultRadius    = 0.65
	tvigDefaultSoftness  = 0.35
	tvigDefaultStrength  = 1.0
	tvigDefaultPower     = 1.0
	tvigDefaultRoundness = 4.0
	tvigDefaultCenterX   = 0.5
	tvigDefaultCenterY   = 0.5
	tvigDefaultColor     = "#000000"
)

// TexVignetteOptions configures VignetteTex and VignetteTexFile.
// Use DefaultTexVignetteOptions when explicitly overriding numeric defaults to
// zero (such as Radius=0, Strength=0, CenterX=0, or CenterY=0); a bare
// zero-value TexVignetteOptions{} applies all defaults (Shape="circle",
// Mode="alpha", Radius=0.65, Softness=0.35, Strength=1.0, Power=1.0,
// Roundness=4.0, CenterX=0.5, CenterY=0.5, Color="#000000", Invert=false).
type TexVignetteOptions struct {
	Shape        string
	Mode         string
	Radius       float64
	RadiusSet    bool
	Softness     float64
	SoftnessSet  bool
	Strength     float64
	StrengthSet  bool
	Power        float64
	PowerSet     bool
	Roundness    float64
	RoundnessSet bool
	CenterX      float64
	CenterXSet   bool
	CenterY      float64
	CenterYSet   bool
	Color        string
	Invert       bool
}

// DefaultTexVignetteOptions returns vignette options with all defaults explicitly set.
func DefaultTexVignetteOptions() TexVignetteOptions {
	return TexVignetteOptions{
		Shape:        TexVignetteShapeCircle,
		Mode:         TexVignetteModeAlpha,
		Radius:       tvigDefaultRadius,
		RadiusSet:    true,
		Softness:     tvigDefaultSoftness,
		SoftnessSet:  true,
		Strength:     tvigDefaultStrength,
		StrengthSet:  true,
		Power:        tvigDefaultPower,
		PowerSet:     true,
		Roundness:    tvigDefaultRoundness,
		RoundnessSet: true,
		CenterX:      tvigDefaultCenterX,
		CenterXSet:   true,
		CenterY:      tvigDefaultCenterY,
		CenterYSet:   true,
		Color:        tvigDefaultColor,
		Invert:       false,
	}
}

// TexVignetteReport summarizes a completed vignette and border-falloff pass.
type TexVignetteReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Shape          string  `json:"shape"`
	Mode           string  `json:"mode"`
	Radius         float64 `json:"radius"`
	Softness       float64 `json:"softness"`
	Strength       float64 `json:"strength"`
	Power          float64 `json:"power"`
	Roundness      float64 `json:"roundness"`
	CenterX        float64 `json:"centerX"`
	CenterY        float64 `json:"centerY"`
	Color          string  `json:"color,omitempty"`
	Invert         bool    `json:"invert"`
	MeanFalloff    float64 `json:"meanFalloff"`
	MaxBorderAlpha uint8   `json:"maxBorderAlpha"`
}

type tvigResolved struct {
	shape     string
	mode      string
	radius    float64
	softness  float64
	strength  float64
	power     float64
	roundness float64
	centerX   float64
	centerY   float64
	colorHex  string
	colorR    float64
	colorG    float64
	colorB    float64
	invert    bool
}

// VignetteTex applies a deterministic radial, box, or superellipse vignette /
// border-falloff mask to src in alpha, darken, or color-blend mode.
func VignetteTex(src image.Image, opts TexVignetteOptions) (*image.NRGBA, TexVignetteReport, error) {
	if src == nil {
		return nil, TexVignetteReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexVignetteReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tvigResolveOptions(opts)
	if err != nil {
		return nil, TexVignetteReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	sumFalloff := 0.0
	var maxBorderAlpha uint8

	invW := 0.0
	if w > 1 {
		invW = 1.0 / float64(w-1)
	}
	invH := 0.0
	if h > 1 {
		invH = 1.0 / float64(h-1)
	}
	invSoft := 1.0 / cfg.softness

	for y := range h {
		v := 0.5
		if h > 1 {
			v = float64(y) * invH
		}
		dy := (v - cfg.centerY) * 2.0
		absDy := math.Abs(dy)
		isBorderY := y == 0 || y == h-1

		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			u := 0.5
			if w > 1 {
				u = float64(x) * invW
			}
			dx := (u - cfg.centerX) * 2.0
			absDx := math.Abs(dx)

			d := tvigDistance(absDx, absDy, cfg.shape, cfg.roundness)
			t := mediatexpack.Clamp01((d - cfg.radius) * invSoft)
			s := t * t * (3.0 - 2.0*t)
			falloff := math.Pow(s, cfg.power)
			if cfg.invert {
				falloff = 1.0 - falloff
			}
			effect := cfg.strength * falloff
			sumFalloff += effect

			sOff := sRow + x*4
			dOff := dRow + x*4

			sr := in.Pix[sOff+0]
			sg := in.Pix[sOff+1]
			sb := in.Pix[sOff+2]
			sa := in.Pix[sOff+3]

			var dr, dg, db, da uint8
			switch cfg.mode {
			case TexVignetteModeAlpha:
				dr, dg, db = sr, sg, sb
				da = mediatexpack.QuantizeU8(mediatexpack.Clamp01((float64(sa) / 255.0) * (1.0 - effect)))
			case TexVignetteModeDarken:
				keep := 1.0 - effect
				dr = mediatexpack.QuantizeU8(mediatexpack.Clamp01((float64(sr) / 255.0) * keep))
				dg = mediatexpack.QuantizeU8(mediatexpack.Clamp01((float64(sg) / 255.0) * keep))
				db = mediatexpack.QuantizeU8(mediatexpack.Clamp01((float64(sb) / 255.0) * keep))
				da = sa
			case TexVignetteModeColor:
				keep := 1.0 - effect
				dr = mediatexpack.QuantizeU8(mediatexpack.Clamp01((float64(sr)/255.0)*keep + cfg.colorR*effect))
				dg = mediatexpack.QuantizeU8(mediatexpack.Clamp01((float64(sg)/255.0)*keep + cfg.colorG*effect))
				db = mediatexpack.QuantizeU8(mediatexpack.Clamp01((float64(sb)/255.0)*keep + cfg.colorB*effect))
				da = sa
			}

			out.Pix[dOff+0] = dr
			out.Pix[dOff+1] = dg
			out.Pix[dOff+2] = db
			out.Pix[dOff+3] = da

			if isBorderY || x == 0 || x == w-1 {
				if da > maxBorderAlpha {
					maxBorderAlpha = da
				}
			}
		}
	}

	reportColor := ""
	if cfg.mode == TexVignetteModeColor {
		reportColor = cfg.colorHex
	}

	report := TexVignetteReport{
		Width:          w,
		Height:         h,
		Shape:          cfg.shape,
		Mode:           cfg.mode,
		Radius:         cfg.radius,
		Softness:       cfg.softness,
		Strength:       cfg.strength,
		Power:          cfg.power,
		Roundness:      cfg.roundness,
		CenterX:        cfg.centerX,
		CenterY:        cfg.centerY,
		Color:          reportColor,
		Invert:         cfg.invert,
		MeanFalloff:    tvigRound6(sumFalloff / float64(w*h)),
		MaxBorderAlpha: maxBorderAlpha,
	}
	return out, report, nil
}

// VignetteTexFile reads an input image from inPath, applies VignetteTex, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func VignetteTexFile(inPath, outPath string, opts TexVignetteOptions) (TexVignetteReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexVignetteReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexVignetteReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tvigResolveOptions(opts); err != nil {
		return TexVignetteReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexVignetteReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexVignetteReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexVignetteReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := VignetteTex(src, opts)
	if err != nil {
		return TexVignetteReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexVignetteReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexVignetteReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

// ParseTexVignetteShape validates and normalizes a -shape value.
func ParseTexVignetteShape(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return TexVignetteShapeCircle, nil
	}
	switch s {
	case TexVignetteShapeCircle, TexVignetteShapeBox, TexVignetteShapeSuperellipse:
		return s, nil
	default:
		return "", fmt.Errorf("media: shape must be one of %q, %q, %q, got %q",
			TexVignetteShapeCircle, TexVignetteShapeBox, TexVignetteShapeSuperellipse, raw)
	}
}

// ParseTexVignetteMode validates and normalizes a -mode value.
func ParseTexVignetteMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexVignetteModeAlpha, nil
	}
	switch m {
	case TexVignetteModeAlpha, TexVignetteModeDarken, TexVignetteModeColor:
		return m, nil
	default:
		return "", fmt.Errorf("media: mode must be one of %q, %q, %q, got %q",
			TexVignetteModeAlpha, TexVignetteModeDarken, TexVignetteModeColor, raw)
	}
}

// ParseTexVignetteColor validates and normalizes a hex -color value (#RGB or #RRGGBB).
func ParseTexVignetteColor(raw string) (string, error) {
	hex, _, _, _, err := tvigParseHexColor(raw)
	if err != nil {
		return "", err
	}
	return hex, nil
}

func tvigResolveOptions(opts TexVignetteOptions) (tvigResolved, error) {
	shape, err := ParseTexVignetteShape(opts.Shape)
	if err != nil {
		return tvigResolved{}, err
	}
	mode, err := ParseTexVignetteMode(opts.Mode)
	if err != nil {
		return tvigResolved{}, err
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = tvigDefaultRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 || radius > 1 {
		return tvigResolved{}, fmt.Errorf("media: radius must be in [0, 1], got %v", radius)
	}

	softness := opts.Softness
	if !opts.SoftnessSet && softness == 0 {
		softness = tvigDefaultSoftness
	}
	if math.IsNaN(softness) || math.IsInf(softness, 0) || softness <= 0 || softness > 1 {
		return tvigResolved{}, fmt.Errorf("media: softness must be in (0, 1], got %v", softness)
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = tvigDefaultStrength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
		return tvigResolved{}, fmt.Errorf("media: strength must be in [0, 1], got %v", strength)
	}

	power := opts.Power
	if !opts.PowerSet && power == 0 {
		power = tvigDefaultPower
	}
	if math.IsNaN(power) || math.IsInf(power, 0) || power <= 0 {
		return tvigResolved{}, fmt.Errorf("media: power must be greater than 0, got %v", power)
	}

	roundness := opts.Roundness
	if !opts.RoundnessSet && roundness == 0 {
		roundness = tvigDefaultRoundness
	}
	if math.IsNaN(roundness) || math.IsInf(roundness, 0) || roundness < 1 {
		return tvigResolved{}, fmt.Errorf("media: roundness must be >= 1, got %v", roundness)
	}

	centerX := opts.CenterX
	if !opts.CenterXSet && centerX == 0 {
		centerX = tvigDefaultCenterX
	}
	if math.IsNaN(centerX) || math.IsInf(centerX, 0) || centerX < 0 || centerX > 1 {
		return tvigResolved{}, fmt.Errorf("media: center-x must be in [0, 1], got %v", centerX)
	}

	centerY := opts.CenterY
	if !opts.CenterYSet && centerY == 0 {
		centerY = tvigDefaultCenterY
	}
	if math.IsNaN(centerY) || math.IsInf(centerY, 0) || centerY < 0 || centerY > 1 {
		return tvigResolved{}, fmt.Errorf("media: center-y must be in [0, 1], got %v", centerY)
	}

	colorHex, cr, cg, cb, err := tvigParseHexColor(opts.Color)
	if err != nil {
		return tvigResolved{}, err
	}

	return tvigResolved{
		shape:     shape,
		mode:      mode,
		radius:    radius,
		softness:  softness,
		strength:  strength,
		power:     power,
		roundness: roundness,
		centerX:   centerX,
		centerY:   centerY,
		colorHex:  colorHex,
		colorR:    float64(cr) / 255.0,
		colorG:    float64(cg) / 255.0,
		colorB:    float64(cb) / 255.0,
		invert:    opts.Invert,
	}, nil
}

func tvigDistance(absDx, absDy float64, shape string, roundness float64) float64 {
	switch shape {
	case TexVignetteShapeBox:
		return math.Max(absDx, absDy)
	case TexVignetteShapeSuperellipse:
		return math.Pow(math.Pow(absDx, roundness)+math.Pow(absDy, roundness), 1.0/roundness)
	default:
		return math.Hypot(absDx, absDy)
	}
}

func tvigParseHexColor(raw string) (string, uint8, uint8, uint8, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return tvigDefaultColor, 0, 0, 0, nil
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return "", 0, 0, 0, fmt.Errorf("media: color must be a #RGB or #RRGGBB hex string, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return "", 0, 0, 0, fmt.Errorf("media: color must be a #RGB or #RRGGBB hex string, got %q", raw)
	}
	r := uint8((v >> 16) & 0xff)
	g := uint8((v >> 8) & 0xff)
	b := uint8(v & 0xff)
	return fmt.Sprintf("#%02x%02x%02x", r, g, b), r, g, b, nil
}

func tvigRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
