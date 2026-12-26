package mediatexsandstone

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexRampType names a procedural color ramp or calibration texture pattern.
type TexRampType string

const (
	TexRampLinear  TexRampType = "linear"
	TexRampRadial  TexRampType = "radial"
	TexRampAngular TexRampType = "angular"
	TexRampDiamond TexRampType = "diamond"
	TexRampChecker TexRampType = "checker"
	TexRampGrid    TexRampType = "grid"
)

// ListTexRampTypes returns all supported texture ramp types in deterministic order.
func ListTexRampTypes() []TexRampType {
	return []TexRampType{
		TexRampLinear,
		TexRampRadial,
		TexRampAngular,
		TexRampDiamond,
		TexRampChecker,
		TexRampGrid,
	}
}

// ParseTexRampType parses a texture ramp type name.
func ParseTexRampType(s string) (TexRampType, error) {
	t := TexRampType(strings.ToLower(strings.TrimSpace(s)))
	switch t {
	case TexRampLinear,
		TexRampRadial,
		TexRampAngular,
		TexRampDiamond,
		TexRampChecker,
		TexRampGrid:
		return t, nil
	default:
		return "", fmt.Errorf("unknown ramp type %q (want linear, radial, angular, diamond, checker or grid)", s)
	}
}

// TexRampStop defines a color stop along a normalized [0, 1] ramp position.
type TexRampStop struct {
	Pos   float64     `json:"pos"`
	Color color.NRGBA `json:"color"`
}

// ParseTexRampStops parses a comma-separated list of hex color stops with optional
// normalized positions, such as "#000000,#ffffff" (auto-spaced) or
// "#ff0000:0,#00ff00:0.5,#0000ff:1". Colors accept #RRGGBB or #RRGGBBAA.
func ParseTexRampStops(spec string) ([]TexRampStop, error) {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" {
		return nil, fmt.Errorf("color stops specification is empty")
	}
	parts := strings.Split(trimmed, ",")
	if len(parts) < 2 {
		return nil, fmt.Errorf("need at least 2 color stops, got %d", len(parts))
	}

	stops := make([]TexRampStop, len(parts))
	hasPos := make([]bool, len(parts))
	for i, raw := range parts {
		token := strings.TrimSpace(raw)
		if token == "" {
			return nil, fmt.Errorf("empty color stop at index %d", i)
		}
		colorStr, posStr, ok := strings.Cut(token, ":")
		c, err := trmpParseHexColor(strings.TrimSpace(colorStr))
		if err != nil {
			return nil, fmt.Errorf("stop %d: %w", i, err)
		}
		stops[i].Color = c
		if ok {
			p, err := strconv.ParseFloat(strings.TrimSpace(posStr), 64)
			if err != nil || math.IsNaN(p) || math.IsInf(p, 0) || p < 0 || p > 1 {
				return nil, fmt.Errorf("stop %d: position must be between 0 and 1, got %q", i, strings.TrimSpace(posStr))
			}
			stops[i].Pos = p
			hasPos[i] = true
		}
	}

	trmpFillMissingPositions(stops, hasPos)
	sort.SliceStable(stops, func(i, j int) bool {
		return stops[i].Pos < stops[j].Pos
	})
	return stops, nil
}

// TexRampOptions configures GenerateTexRamp and GenerateTexRampFile.
type TexRampOptions struct {
	Type      TexRampType
	Width     int
	Height    int
	Stops     []TexRampStop
	AngleDeg  float64
	Gamma     float64
	Cells     int
	LineWidth int
	Smooth    bool
}

// DefaultTexRampOptions returns texture ramp options with all defaults explicitly set.
func DefaultTexRampOptions() TexRampOptions {
	return TexRampOptions{
		Type:      TexRampLinear,
		Width:     256,
		Height:    256,
		Stops:     trmpDefaultStops(),
		AngleDeg:  0.0,
		Gamma:     1.0,
		Cells:     8,
		LineWidth: 2,
		Smooth:    false,
	}
}

// TexRampReport summarizes a completed procedural texture ramp generation pass.
type TexRampReport struct {
	Output    string  `json:"output,omitempty"`
	Type      string  `json:"type"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	StopCount int     `json:"stopCount"`
	AngleDeg  float64 `json:"angleDeg"`
	Gamma     float64 `json:"gamma"`
}

type trmpResolved struct {
	rampType  TexRampType
	width     int
	height    int
	stops     []TexRampStop
	angleDeg  float64
	gamma     float64
	cells     int
	lineWidth int
	smooth    bool
}

// GenerateTexRamp generates a deterministic procedural ramp, glow, vignette, or
// calibration grid texture as an NRGBA image.
func GenerateTexRamp(opts TexRampOptions) (*image.NRGBA, TexRampReport, error) {
	cfg, err := trmpResolveOptions(opts)
	if err != nil {
		return nil, TexRampReport{}, err
	}

	w, h := cfg.width, cfg.height
	img := image.NewNRGBA(image.Rect(0, 0, w, h))

	rad := cfg.angleDeg * math.Pi / 180.0
	cosA := math.Cos(rad)
	sinA := math.Sin(rad)
	linSpan := math.Abs(cosA) + math.Abs(sinA)
	if linSpan == 0 {
		linSpan = 1.0
	}

	firstColor := cfg.stops[0].Color
	lastColor := cfg.stops[len(cfg.stops)-1].Color

	for y := range h {
		v := trmpNormCoord(y, h)
		rowOff := y * img.Stride
		for x := range w {
			u := trmpNormCoord(x, w)
			var c color.NRGBA
			switch cfg.rampType {
			case TexRampLinear:
				proj := (u-0.5)*cosA + (v-0.5)*sinA
				t := mediatexpack.Clamp01(0.5 + proj/linSpan)
				if cfg.gamma != 1.0 {
					t = math.Pow(t, cfg.gamma)
				}
				c = trmpSampleStops(cfg.stops, t, cfg.smooth)

			case TexRampRadial:
				dx := (u - 0.5) * 2.0
				dy := (v - 0.5) * 2.0
				t := mediatexpack.Clamp01(math.Hypot(dx, dy))
				if cfg.gamma != 1.0 {
					t = math.Pow(t, cfg.gamma)
				}
				c = trmpSampleStops(cfg.stops, t, cfg.smooth)

			case TexRampAngular:
				dx := u - 0.5
				dy := v - 0.5
				ang := math.Atan2(dy, dx) - rad
				t := math.Mod(ang/(2.0*math.Pi), 1.0)
				if t < 0 {
					t += 1.0
				}
				if cfg.gamma != 1.0 {
					t = math.Pow(mediatexpack.Clamp01(t), cfg.gamma)
				}
				c = trmpSampleStops(cfg.stops, t, cfg.smooth)

			case TexRampDiamond:
				dx := math.Abs(u-0.5) * 2.0
				dy := math.Abs(v-0.5) * 2.0
				t := mediatexpack.Clamp01(dx + dy)
				if cfg.gamma != 1.0 {
					t = math.Pow(t, cfg.gamma)
				}
				c = trmpSampleStops(cfg.stops, t, cfg.smooth)

			case TexRampChecker:
				cx := (x * cfg.cells) / w
				cy := (y * cfg.cells) / h
				if (cx+cy)%2 == 0 {
					c = firstColor
				} else {
					c = lastColor
				}

			case TexRampGrid:
				if trmpOnGridLine(x, w, cfg.cells, cfg.lineWidth) || trmpOnGridLine(y, h, cfg.cells, cfg.lineWidth) {
					c = lastColor
				} else {
					c = firstColor
				}
			}

			po := rowOff + x*4
			img.Pix[po+0] = c.R
			img.Pix[po+1] = c.G
			img.Pix[po+2] = c.B
			img.Pix[po+3] = c.A
		}
	}

	report := TexRampReport{
		Type:      string(cfg.rampType),
		Width:     w,
		Height:    h,
		StopCount: len(cfg.stops),
		AngleDeg:  cfg.angleDeg,
		Gamma:     cfg.gamma,
	}
	return img, report, nil
}

// GenerateTexRampFile generates a procedural ramp texture and atomically writes it as a PNG to outPath.
func GenerateTexRampFile(outPath string, opts TexRampOptions) (TexRampReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexRampReport{}, fmt.Errorf("media: output path is empty")
	}
	ext := strings.ToLower(filepath.Ext(outPath))
	if ext != ".png" {
		return TexRampReport{}, diag.Usagef("media: ramp output must be .png, got %q", ext)
	}

	img, report, err := GenerateTexRamp(opts)
	if err != nil {
		return TexRampReport{}, err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexRampReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexRampReport{}, err
	}

	report.Output = outPath
	return report, nil
}

func trmpDefaultStops() []TexRampStop {
	return []TexRampStop{
		{Pos: 0.0, Color: color.NRGBA{R: 0, G: 0, B: 0, A: 255}},
		{Pos: 1.0, Color: color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
	}
}

func trmpResolveOptions(opts TexRampOptions) (trmpResolved, error) {
	rampType := opts.Type
	if strings.TrimSpace(string(rampType)) == "" {
		rampType = TexRampLinear
	} else {
		var err error
		rampType, err = ParseTexRampType(string(rampType))
		if err != nil {
			return trmpResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	w := opts.Width
	if w == 0 {
		w = 256
	}
	if w < 1 || w > 4096 {
		return trmpResolved{}, fmt.Errorf("media: width must be between 1 and 4096, got %d", w)
	}

	h := opts.Height
	if h == 0 {
		h = 256
	}
	if h < 1 || h > 4096 {
		return trmpResolved{}, fmt.Errorf("media: height must be between 1 and 4096, got %d", h)
	}

	var stops []TexRampStop
	if len(opts.Stops) == 0 {
		stops = trmpDefaultStops()
	} else {
		if len(opts.Stops) < 2 {
			return trmpResolved{}, fmt.Errorf("media: need at least 2 color stops, got %d", len(opts.Stops))
		}
		stops = make([]TexRampStop, len(opts.Stops))
		for i, s := range opts.Stops {
			if math.IsNaN(s.Pos) || math.IsInf(s.Pos, 0) || s.Pos < 0 || s.Pos > 1 {
				return trmpResolved{}, fmt.Errorf("media: stop %d position must be between 0 and 1, got %v", i, s.Pos)
			}
			stops[i] = s
		}
		sort.SliceStable(stops, func(i, j int) bool {
			return stops[i].Pos < stops[j].Pos
		})
	}

	if math.IsNaN(opts.AngleDeg) || math.IsInf(opts.AngleDeg, 0) {
		return trmpResolved{}, fmt.Errorf("media: angle must be finite, got %v", opts.AngleDeg)
	}

	gamma := opts.Gamma
	if gamma == 0 {
		gamma = 1.0
	}
	if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma < 0.1 || gamma > 8.0 {
		return trmpResolved{}, fmt.Errorf("media: gamma must be between 0.1 and 8, got %v", gamma)
	}

	cells := opts.Cells
	if cells == 0 {
		cells = 8
	}
	if cells < 2 || cells > 128 {
		return trmpResolved{}, fmt.Errorf("media: cells must be between 2 and 128, got %d", cells)
	}

	lineWidth := opts.LineWidth
	if lineWidth == 0 {
		lineWidth = 2
	}
	if lineWidth < 1 || lineWidth > 16 {
		return trmpResolved{}, fmt.Errorf("media: line-width must be between 1 and 16, got %d", lineWidth)
	}

	return trmpResolved{
		rampType:  rampType,
		width:     w,
		height:    h,
		stops:     stops,
		angleDeg:  opts.AngleDeg,
		gamma:     gamma,
		cells:     cells,
		lineWidth: lineWidth,
		smooth:    opts.Smooth,
	}, nil
}

func trmpParseHexColor(s string) (color.NRGBA, error) {
	hex := strings.TrimPrefix(s, "#")
	if len(hex) != 6 && len(hex) != 8 {
		return color.NRGBA{}, fmt.Errorf("invalid hex color %q (want #RRGGBB or #RRGGBBAA)", s)
	}
	for i := range len(hex) {
		ch := hex[i]
		isDigit := ch >= '0' && ch <= '9'
		isLower := ch >= 'a' && ch <= 'f'
		isUpper := ch >= 'A' && ch <= 'F'
		if !isDigit && !isLower && !isUpper {
			return color.NRGBA{}, fmt.Errorf("invalid hex color %q (want #RRGGBB or #RRGGBBAA)", s)
		}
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

func trmpFillMissingPositions(stops []TexRampStop, hasPos []bool) {
	n := len(stops)
	if !hasPos[0] {
		stops[0].Pos = 0.0
		hasPos[0] = true
	}
	if !hasPos[n-1] {
		stops[n-1].Pos = 1.0
		hasPos[n-1] = true
	}
	i := 0
	for i < n-1 {
		next := i + 1
		for next < n && !hasPos[next] {
			next++
		}
		if next > i+1 {
			span := stops[next].Pos - stops[i].Pos
			steps := float64(next - i)
			for j := i + 1; j < next; j++ {
				stops[j].Pos = stops[i].Pos + span*float64(j-i)/steps
			}
		}
		i = next
	}
}

func trmpNormCoord(i, size int) float64 {
	if size <= 1 {
		return 0.5
	}
	return float64(i) / float64(size-1)
}

func trmpOnGridLine(coord, size, cells, lineWidth int) bool {
	cell := (coord * cells) / size
	start := 0
	if cell > 0 {
		start = (cell*size + cells - 1) / cells
	}
	return coord-start < lineWidth
}

func trmpSampleStops(stops []TexRampStop, t float64, smooth bool) color.NRGBA {
	if t <= stops[0].Pos {
		return stops[0].Color
	}
	last := len(stops) - 1
	if t >= stops[last].Pos {
		return stops[last].Color
	}
	for i := range last {
		a := stops[i]
		b := stops[i+1]
		if t >= a.Pos && t <= b.Pos {
			span := b.Pos - a.Pos
			if span <= 0 {
				return b.Color
			}
			f := mediatexpack.Clamp01((t - a.Pos) / span)
			if smooth {
				f = f * f * (3.0 - 2.0*f)
			}
			return color.NRGBA{
				R: trmpLerpU8(a.Color.R, b.Color.R, f),
				G: trmpLerpU8(a.Color.G, b.Color.G, f),
				B: trmpLerpU8(a.Color.B, b.Color.B, f),
				A: trmpLerpU8(a.Color.A, b.Color.A, f),
			}
		}
	}
	return stops[last].Color
}

func trmpLerpU8(a, b uint8, t float64) uint8 {
	v := float64(a) + (float64(b)-float64(a))*t
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
