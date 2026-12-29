package mediatexheight2normal

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexGradientType names the shape of a gradient. The names are those of the ramps of mediatexsandstone and of design tools, so radial is by distance and angular by direction, unlike in Blender's Gradient Texture node.
type TexGradientType string

const (
	TexGradientLinear    TexGradientType = "linear"
	TexGradientQuadratic TexGradientType = "quadratic"
	TexGradientEasing    TexGradientType = "easing"
	TexGradientDiagonal  TexGradientType = "diagonal"
	// TexGradientRadial runs from the first stop at the center to the last one half a tile away, as TexGradientDiamond does in a diamond.
	TexGradientRadial TexGradientType = "radial"
	// TexGradientQuadraticRadial is TexGradientRadial easing out toward the last stop.
	TexGradientQuadraticRadial TexGradientType = "quadratic-radial"
	// TexGradientAngular sweeps once around the center, from +X toward +Y, which points down.
	TexGradientAngular TexGradientType = "angular"
	TexGradientDiamond TexGradientType = "diamond"
)

// TexGradientRepeat names how out-of-range gradient coordinates wrap into [0, 1].
type TexGradientRepeat string

const (
	TexGradientRepeatClamp    TexGradientRepeat = "clamp"
	TexGradientRepeatLoop     TexGradientRepeat = "repeat"
	TexGradientRepeatPingPong TexGradientRepeat = "pingpong"
)

const (
	DefaultTexGradientType    = TexGradientLinear
	DefaultTexGradientRepeat  = TexGradientRepeatClamp
	DefaultTexGradientSize    = 512
	DefaultTexGradientWidth   = 512
	DefaultTexGradientHeight  = 512
	MinTexGradientDim         = 1
	MaxTexGradientDim         = 4096
	DefaultTexGradientAngle   = 0.0
	DefaultTexGradientCenterX = 0.5
	DefaultTexGradientCenterY = 0.5
	MinTexGradientCenter      = 0.0
	MaxTexGradientCenter      = 1.0
	DefaultTexGradientScale   = 1.0
	MinTexGradientScale       = 0.001
	MaxTexGradientScale       = 1000.0
	DefaultTexGradientStops   = "#000000,#ffffff"
)

// ListTexGradientTypes returns all supported gradient type names in canonical order.
func ListTexGradientTypes() []string {
	return []string{
		string(TexGradientLinear),
		string(TexGradientQuadratic),
		string(TexGradientEasing),
		string(TexGradientDiagonal),
		string(TexGradientRadial),
		string(TexGradientQuadraticRadial),
		string(TexGradientAngular),
		string(TexGradientDiamond),
	}
}

// ParseTexGradientType validates and normalizes a gradient type name.
func ParseTexGradientType(raw string) (TexGradientType, error) {
	t := TexGradientType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case TexGradientLinear,
		TexGradientQuadratic,
		TexGradientEasing,
		TexGradientDiagonal,
		TexGradientRadial,
		TexGradientQuadraticRadial,
		TexGradientAngular,
		TexGradientDiamond:
		return t, nil
	default:
		return "", fmt.Errorf("unknown gen tex gradient type %q (want %s)", raw, strings.Join(ListTexGradientTypes(), ", "))
	}
}

// ListTexGradientRepeatModes returns all supported gradient repeat modes in canonical order.
func ListTexGradientRepeatModes() []string {
	return []string{
		string(TexGradientRepeatClamp),
		string(TexGradientRepeatLoop),
		string(TexGradientRepeatPingPong),
	}
}

// ParseTexGradientRepeat validates and normalizes a gradient repeat mode name.
func ParseTexGradientRepeat(raw string) (TexGradientRepeat, error) {
	m := TexGradientRepeat(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexGradientRepeatClamp,
		TexGradientRepeatLoop,
		TexGradientRepeatPingPong:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex gradient repeat mode %q (want %s)", raw, strings.Join(ListTexGradientRepeatModes(), ", "))
	}
}

// TexGradientOptions configures GenerateTexGradient and GenerateTexGradientFile.
type TexGradientOptions struct {
	Type         TexGradientType
	Repeat       TexGradientRepeat
	Width        int
	Height       int
	Stops        string
	Angle        float64
	CenterX      float64
	CenterY      float64
	Scale        float64
	Dither       bool
	Invert       bool
	AlphaFromFac bool
}

// DefaultTexGradientOptions returns TexGradientOptions populated with defaults.
func DefaultTexGradientOptions() TexGradientOptions {
	return TexGradientOptions{
		Type:         DefaultTexGradientType,
		Repeat:       DefaultTexGradientRepeat,
		Width:        DefaultTexGradientWidth,
		Height:       DefaultTexGradientHeight,
		Stops:        DefaultTexGradientStops,
		Angle:        DefaultTexGradientAngle,
		CenterX:      DefaultTexGradientCenterX,
		CenterY:      DefaultTexGradientCenterY,
		Scale:        DefaultTexGradientScale,
		Dither:       false,
		Invert:       false,
		AlphaFromFac: false,
	}
}

// TexGradientReport summarizes a generated gradient texture.
type TexGradientReport struct {
	Output       string  `json:"output,omitempty"`
	Type         string  `json:"type"`
	Repeat       string  `json:"repeat"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Angle        float64 `json:"angle"`
	CenterX      float64 `json:"centerX"`
	CenterY      float64 `json:"centerY"`
	Scale        float64 `json:"scale"`
	StopCount    int     `json:"stopCount"`
	Dither       bool    `json:"dither"`
	Invert       bool    `json:"invert"`
	AlphaFromFac bool    `json:"alphaFromFac"`
	MinLuma      float64 `json:"minLuma"`
	MaxLuma      float64 `json:"maxLuma"`
	MeanLuma     float64 `json:"meanLuma"`
}

type tgrdStop struct {
	pos  float64
	linR float64
	linG float64
	linB float64
	a    float64
}

var tgrdBayer4x4 = [4][4]float64{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

// GenerateTexGradient synthesizes a deterministic procedural gradient and multi-stop color ramp texture.
func GenerateTexGradient(opts TexGradientOptions) (*image.NRGBA, TexGradientReport, error) {
	gradType := opts.Type
	if strings.TrimSpace(string(gradType)) == "" {
		gradType = DefaultTexGradientType
	}
	gradType, err := ParseTexGradientType(string(gradType))
	if err != nil {
		return nil, TexGradientReport{}, fmt.Errorf("media: %w", err)
	}

	repeatMode := opts.Repeat
	if strings.TrimSpace(string(repeatMode)) == "" {
		repeatMode = DefaultTexGradientRepeat
	}
	repeatMode, err = ParseTexGradientRepeat(string(repeatMode))
	if err != nil {
		return nil, TexGradientReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexGradientWidth
	}
	if w < MinTexGradientDim || w > MaxTexGradientDim {
		return nil, TexGradientReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexGradientDim, MaxTexGradientDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexGradientHeight
	}
	if h < MinTexGradientDim || h > MaxTexGradientDim {
		return nil, TexGradientReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexGradientDim, MaxTexGradientDim, h)
	}

	if math.IsNaN(opts.Angle) || math.IsInf(opts.Angle, 0) {
		return nil, TexGradientReport{}, fmt.Errorf("media: angle must be finite, got %v", opts.Angle)
	}

	if math.IsNaN(opts.CenterX) || math.IsInf(opts.CenterX, 0) || opts.CenterX < MinTexGradientCenter || opts.CenterX > MaxTexGradientCenter {
		return nil, TexGradientReport{}, fmt.Errorf("media: center-x must be between %g and %g, got %v", MinTexGradientCenter, MaxTexGradientCenter, opts.CenterX)
	}

	if math.IsNaN(opts.CenterY) || math.IsInf(opts.CenterY, 0) || opts.CenterY < MinTexGradientCenter || opts.CenterY > MaxTexGradientCenter {
		return nil, TexGradientReport{}, fmt.Errorf("media: center-y must be between %g and %g, got %v", MinTexGradientCenter, MaxTexGradientCenter, opts.CenterY)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexGradientScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexGradientScale || scale > MaxTexGradientScale {
		return nil, TexGradientReport{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexGradientScale, MaxTexGradientScale, scale)
	}

	stopsSpec := strings.TrimSpace(opts.Stops)
	if stopsSpec == "" {
		stopsSpec = DefaultTexGradientStops
	}
	stops, err := tgrdParseStops(stopsSpec)
	if err != nil {
		return nil, TexGradientReport{}, diag.Usagef("-stops: %v", err)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	rad := opts.Angle * math.Pi / 180.0
	if gradType == TexGradientAngular {
		// The sweep tgrdEvalFactor evaluates starts at -X.
		rad = (opts.Angle - 180) * math.Pi / 180.0
	}
	cosA := math.Cos(rad)
	sinA := math.Sin(rad)

	minLuma := 1.0
	maxLuma := 0.0
	lumaSum := 0.0

	for y := range h {
		v := (float64(y) + 0.5) * invH
		dy := v - opts.CenterY
		rowOff := y * img.Stride
		bayerRow := tgrdBayer4x4[y&3]
		for x := range w {
			u := (float64(x) + 0.5) * invW
			dx := u - opts.CenterX

			rx := dx*cosA + dy*sinA
			ry := -dx*sinA + dy*cosA
			sx := rx * scale
			sy := ry * scale

			fac := tgrdEvalFactor(gradType, repeatMode, sx, sy, scale, opts.Invert)

			sr, sg, sb, sa := tgrdEvalRamp(stops, fac)
			if opts.AlphaFromFac {
				sa = fac
			}

			if opts.Dither {
				d := ((bayerRow[x&3]+0.5)/16.0 - 0.5) / 255.0
				if sr > 0 && sr < 1 {
					sr += d
				}
				if sg > 0 && sg < 1 {
					sg += d
				}
				if sb > 0 && sb < 1 {
					sb += d
				}
				if sa > 0 && sa < 1 {
					sa += d
				}
			}

			r8 := tgrdQuantizeU8(sr)
			g8 := tgrdQuantizeU8(sg)
			b8 := tgrdQuantizeU8(sb)
			a8 := tgrdQuantizeU8(sa)

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = a8

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			if luma < minLuma {
				minLuma = luma
			}
			if luma > maxLuma {
				maxLuma = luma
			}
			lumaSum += luma
		}
	}

	report := TexGradientReport{
		Type:         string(gradType),
		Repeat:       string(repeatMode),
		Width:        w,
		Height:       h,
		Angle:        opts.Angle,
		CenterX:      opts.CenterX,
		CenterY:      opts.CenterY,
		Scale:        scale,
		StopCount:    len(stops),
		Dither:       opts.Dither,
		Invert:       opts.Invert,
		AlphaFromFac: opts.AlphaFromFac,
		MinLuma:      minLuma,
		MaxLuma:      maxLuma,
		MeanLuma:     lumaSum / float64(w*h),
	}
	return img, report, nil
}

// GenerateTexGradientFile generates a gradient texture and writes it atomically as PNG.
func GenerateTexGradientFile(outPath string, opts TexGradientOptions) (TexGradientReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexGradientReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexGradient(opts)
	if err != nil {
		return TexGradientReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexGradientReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexGradientReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tgrdEvalFactor evaluates a gradient factor in [0, 1], or one minus it with invert.
func tgrdEvalFactor(gradType TexGradientType, repeatMode TexGradientRepeat, sx, sy, scale float64, invert bool) float64 {
	if gradType == TexGradientQuadraticRadial {
		r := 1.0 - tgrdApplyRepeat(2.0*math.Hypot(sx, sy), repeatMode)
		if invert {
			return r * r
		}
		return 1.0 - r*r
	}
	fac := tgrdEvalForward(gradType, repeatMode, sx, sy, scale)
	if invert {
		return 1.0 - fac
	}
	return fac
}

func tgrdEvalForward(gradType TexGradientType, repeatMode TexGradientRepeat, sx, sy, scale float64) float64 {
	switch gradType {
	case TexGradientLinear:
		return tgrdApplyRepeat(sx+0.5, repeatMode)
	case TexGradientQuadratic:
		t := tgrdApplyRepeat(sx+0.5, repeatMode)
		return t * t
	case TexGradientEasing:
		t := tgrdApplyRepeat(sx+0.5, repeatMode)
		return t * t * (3.0 - 2.0*t)
	case TexGradientDiagonal:
		return tgrdApplyRepeat(0.5*(sx+sy)+0.5, repeatMode)
	case TexGradientRadial:
		return tgrdApplyRepeat(2.0*math.Hypot(sx, sy), repeatMode)
	case TexGradientAngular:
		ang := math.Atan2(sy, sx)/(2.0*math.Pi) + 0.5
		return tgrdApplyRepeat(ang*scale, repeatMode)
	case TexGradientDiamond:
		d := 2.0 * (math.Abs(sx) + math.Abs(sy))
		return tgrdApplyRepeat(d, repeatMode)
	default:
		return tgrdApplyRepeat(sx+0.5, repeatMode)
	}
}

func tgrdApplyRepeat(v float64, mode TexGradientRepeat) float64 {
	switch mode {
	case TexGradientRepeatLoop:
		return v - math.Floor(v)
	case TexGradientRepeatPingPong:
		m := math.Mod(v, 2.0)
		if m < 0 {
			m += 2.0
		}
		if m > 1.0 {
			return 2.0 - m
		}
		return m
	default:
		return tgrdClamp01(v)
	}
}

// CheckTexGradientStops reports what is wrong with the color stops of a gradient, if anything.
func CheckTexGradientStops(spec string) error {
	_, err := tgrdParseStops(spec)
	return err
}

// tgrdParseStops parses a comma-separated list of #RRGGBB, #RRGGBBAA, or pos:#RRGGBB(AA) color stops.
func tgrdParseStops(spec string) ([]tgrdStop, error) {
	parts := strings.Split(spec, ",")
	type rawStop struct {
		hasPos bool
		pos    float64
		rgba   [4]float64
	}
	raws := make([]rawStop, 0, len(parts))
	for _, p := range parts {
		token := strings.TrimSpace(p)
		if token == "" {
			return nil, fmt.Errorf("empty stop entry in %q", spec)
		}
		var rs rawStop
		colorPart := token
		if idx := strings.IndexByte(token, ':'); idx >= 0 {
			posStr := strings.TrimSpace(token[:idx])
			colorPart = strings.TrimSpace(token[idx+1:])
			pos, err := strconv.ParseFloat(posStr, 64)
			if err != nil || math.IsNaN(pos) || math.IsInf(pos, 0) || pos < 0 || pos > 1 {
				return nil, fmt.Errorf("invalid stop position %q (want float in 0..1)", posStr)
			}
			rs.hasPos = true
			rs.pos = pos
		}
		rgba, err := tgrdParseHexRGBA(colorPart)
		if err != nil {
			return nil, err
		}
		rs.rgba = rgba
		raws = append(raws, rs)
	}
	if len(raws) == 0 {
		return nil, fmt.Errorf("at least one color stop is required")
	}

	// Fill unspecified stop positions linearly between nearest specified anchors.
	if len(raws) == 1 {
		if !raws[0].hasPos {
			raws[0].pos = 0.0
			raws[0].hasPos = true
		}
	} else {
		if !raws[0].hasPos {
			raws[0].pos = 0.0
			raws[0].hasPos = true
		}
		if !raws[len(raws)-1].hasPos {
			raws[len(raws)-1].pos = 1.0
			raws[len(raws)-1].hasPos = true
		}
		i := 0
		for i < len(raws)-1 {
			j := i + 1
			for j < len(raws) && !raws[j].hasPos {
				j++
			}
			if j > i+1 {
				span := float64(j - i)
				p0 := raws[i].pos
				p1 := raws[j].pos
				for k := i + 1; k < j; k++ {
					raws[k].pos = p0 + (p1-p0)*float64(k-i)/span
					raws[k].hasPos = true
				}
			}
			i = j
		}
	}

	stops := make([]tgrdStop, len(raws))
	for i, rs := range raws {
		stops[i] = tgrdStop{
			pos:  rs.pos,
			linR: tgrdSRGBToLinear(rs.rgba[0]),
			linG: tgrdSRGBToLinear(rs.rgba[1]),
			linB: tgrdSRGBToLinear(rs.rgba[2]),
			a:    rs.rgba[3],
		}
	}
	sort.SliceStable(stops, func(i, j int) bool {
		return stops[i].pos < stops[j].pos
	})
	return stops, nil
}

// tgrdEvalRamp interpolates stops in linear RGB space and returns sRGB [0, 1] RGBA.
func tgrdEvalRamp(stops []tgrdStop, fac float64) (r, g, b, a float64) {
	f := tgrdClamp01(fac)
	if len(stops) == 1 || f <= stops[0].pos {
		s := stops[0]
		return tgrdLinearToSRGB(s.linR), tgrdLinearToSRGB(s.linG), tgrdLinearToSRGB(s.linB), s.a
	}
	last := stops[len(stops)-1]
	if f >= last.pos {
		return tgrdLinearToSRGB(last.linR), tgrdLinearToSRGB(last.linG), tgrdLinearToSRGB(last.linB), last.a
	}
	for i := 0; i < len(stops)-1; i++ {
		s0, s1 := stops[i], stops[i+1]
		if f <= s1.pos {
			span := s1.pos - s0.pos
			t := 0.0
			if span > 0 {
				t = (f - s0.pos) / span
			}
			linR := s0.linR + (s1.linR-s0.linR)*t
			linG := s0.linG + (s1.linG-s0.linG)*t
			linB := s0.linB + (s1.linB-s0.linB)*t
			alpha := s0.a + (s1.a-s0.a)*t
			return tgrdLinearToSRGB(linR), tgrdLinearToSRGB(linG), tgrdLinearToSRGB(linB), alpha
		}
	}
	return tgrdLinearToSRGB(last.linR), tgrdLinearToSRGB(last.linG), tgrdLinearToSRGB(last.linB), last.a
}

// tgrdParseHexRGBA parses #RRGGBB or #RRGGBBAA (and #RGB / #RGBA) into normalized [0, 1] sRGB + linear alpha.
func tgrdParseHexRGBA(s string) ([4]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	switch len(raw) {
	case 3:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2], 'f', 'f'})
	case 4:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2], raw[3], raw[3]})
	case 6:
		raw += "ff"
	case 8:
		// already RRGGBBAA
	default:
		return [4]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB or #RRGGBBAA)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [4]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [4]float64{
		float64((v>>24)&0xff) / 255.0,
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func tgrdSRGBToLinear(c float64) float64 {
	c = tgrdClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tgrdLinearToSRGB(c float64) float64 {
	c = tgrdClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tgrdClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tgrdQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tgrdClamp01(v) * 255.0))
}
