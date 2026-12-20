package mediatexsandstone

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// trmpGradientSamples is how many offsets a written gradient is compared at.
	trmpGradientSamples = 4096
	// trmpGradientTolerance is the 8-bit level a resampled span may stray by before it is split.
	trmpGradientTolerance = 1
	// trmpGradientMaxDepth caps how many times one span between two ramp stops is halved.
	trmpGradientMaxDepth = 10
)

// TexRampGradientReport says how a ramp was written as an NSGo Game gradient resource and how far NSGo Game's Gradient.At strays from the ramp.
type TexRampGradientReport struct {
	File  string `json:"file"`
	Stops int    `json:"stops"`
	Exact bool   `json:"exact"`
	// Resampled says why the ramp's curve had to be resampled into extra stops.
	Resampled string `json:"resampled,omitempty"`
	Samples   int    `json:"samples"`
	// MaxError is the largest difference of any channel, in 8-bit levels.
	MaxError int `json:"maxError"`
}

// TexRampGradientName is the gradient name a .gradient.yaml path gives.
func TexRampGradientName(path string) (string, bool) {
	base := filepath.Base(path)
	for _, ext := range []string{".gradient.yaml", ".gradient.yml"} {
		if name, ok := strings.CutSuffix(base, ext); ok && name != "" {
			return name, true
		}
	}
	return "", false
}

// TexRampGradient converts the ramp's colour stops, its gamma falloff and smoothstep included, into an NSGo Game gradient resource. Both mix the stored, sRGB-encoded 8-bit channels linearly between stops, so plain ramps map stop for stop; a gamma other than 1 or -smooth bends the mix, so each span between stops is split until straight pieces stay within one level.
func TexRampGradient(name string, opts TexRampOptions) (*resource.Gradient, TexRampGradientReport, error) {
	var rep TexRampGradientReport
	cfg, err := trmpResolveOptions(opts)
	if err != nil {
		return nil, rep, err
	}
	if cfg.rampType == TexRampChecker || cfg.rampType == TexRampGrid {
		return nil, rep, fmt.Errorf("media: a %s texture has no colour ramp to write as a gradient", cfg.rampType)
	}
	g := &resource.Gradient{Header: resource.NewHeader(resource.KindGradient), Name: name}
	add := func(offset float64, c color.NRGBA) {
		g.Stops = append(g.Stops, resource.GradientStop{Offset: float32(offset), Color: trmpCSSColor(c)})
	}
	stops := cfg.stops
	if cfg.gamma == 1 && !cfg.smooth {
		for _, s := range stops {
			add(s.Pos, s.Color)
		}
	} else {
		var why []string
		if cfg.gamma != 1 {
			why = append(why, fmt.Sprintf("gamma %g", cfg.gamma))
		}
		if cfg.smooth {
			why = append(why, "smoothstep")
		}
		rep.Resampled = strings.Join(why, " and ") + " between stops"
		// The ramp reads stop position s at offset t = s^(1/gamma).
		at := func(s float64) float64 { return math.Pow(s, 1/cfg.gamma) }
		add(at(stops[0].Pos), stops[0].Color)
		for i := 0; i+1 < len(stops); i++ {
			a, b := stops[i], stops[i+1]
			l, r := at(a.Pos), at(b.Pos)
			if b.Pos <= a.Pos {
				add(r, b.Color)
				continue
			}
			span := func(t float64) color.NRGBA {
				f := mediatexpack.Clamp01((math.Pow(t, cfg.gamma) - a.Pos) / (b.Pos - a.Pos))
				if cfg.smooth {
					f = f * f * (3.0 - 2.0*f)
				}
				return trmpLerpNRGBA(a.Color, b.Color, f)
			}
			trmpSplitSpan(l, r, a.Color, b.Color, span, 0, add)
		}
	}
	if err := g.Validate(); err != nil {
		return nil, rep, err
	}
	rep.Stops, rep.Exact, rep.Samples = len(g.Stops), rep.Resampled == "", trmpGradientSamples
	rep.MaxError = trmpGradientError(g, cfg)
	return g, rep, nil
}

// WriteTexRampGradient writes the ramp as the NSGo Game gradient resource path, a <name>.gradient.yaml, after NSGo Game parses it back.
func WriteTexRampGradient(path string, opts TexRampOptions) (TexRampGradientReport, error) {
	name, ok := TexRampGradientName(path)
	if !ok {
		return TexRampGradientReport{}, fmt.Errorf("media: gradient file %q must be named <name>.gradient.yaml", path)
	}
	g, rep, err := TexRampGradient(name, opts)
	if err != nil {
		return rep, err
	}
	data, err := resource.Encode(g)
	if err != nil {
		return rep, fmt.Errorf("media: encode gradient: %w", err)
	}
	if _, err := resource.ParseAs[*resource.Gradient](data); err != nil {
		return rep, fmt.Errorf("media: NSGo Game rejects the gradient: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return rep, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return rep, err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return rep, err
	}
	rep.File = path
	return rep, nil
}

// trmpSplitSpan adds the stops after l that keep a straight mix within trmpGradientTolerance of f over [l, r], halving the span where it strays.
func trmpSplitSpan(l, r float64, cl, cr color.NRGBA, f func(float64) color.NRGBA, depth int, add func(float64, color.NRGBA)) {
	worst := 0
	for i := 1; i < 16; i++ {
		u := float64(i) / 16
		worst = max(worst, trmpLevelDiff(f(l+(r-l)*u), trmpNSGoLerp(cl, cr, float32(u))))
	}
	if worst <= trmpGradientTolerance || depth >= trmpGradientMaxDepth || float32(l+(r-l)/2) <= float32(l) {
		add(r, cr)
		return
	}
	m := l + (r-l)/2
	cm := f(m)
	trmpSplitSpan(l, m, cl, cm, f, depth+1, add)
	trmpSplitSpan(m, r, cm, cr, f, depth+1, add)
}

// trmpGradientError compares NSGo Game's Gradient.At with the ramp at evenly spaced offsets, skipping those on a stop, where a hard edge takes the later colour in NSGo Game and the earlier in kiln.
func trmpGradientError(g *resource.Gradient, cfg trmpResolved) int {
	worst := 0
	for i := range trmpGradientSamples {
		t := float32(i) / float32(trmpGradientSamples-1)
		onStop := false
		for _, s := range g.Stops {
			onStop = onStop || s.Offset == t
		}
		if onStop {
			continue
		}
		v := float64(t)
		if cfg.gamma != 1 {
			v = math.Pow(v, cfg.gamma)
		}
		worst = max(worst, trmpLevelDiff(trmpSampleStops(cfg.stops, v, cfg.smooth), trmpFromCore(g.At(t))))
	}
	return worst
}

// trmpNSGoLerp mixes two colours as NSGo Game's Gradient.At does, rounding each channel half up.
func trmpNSGoLerp(a, b color.NRGBA, u float32) color.NRGBA {
	ch := func(x, y uint8) uint8 { return uint8(min(uint32(float32(x)+(float32(y)-float32(x))*u+0.5), 255)) }
	return color.NRGBA{R: ch(a.R, b.R), G: ch(a.G, b.G), B: ch(a.B, b.B), A: ch(a.A, b.A)}
}

func trmpLerpNRGBA(a, b color.NRGBA, f float64) color.NRGBA {
	return color.NRGBA{R: trmpLerpU8(a.R, b.R, f), G: trmpLerpU8(a.G, b.G, f), B: trmpLerpU8(a.B, b.B, f), A: trmpLerpU8(a.A, b.A, f)}
}

func trmpLevelDiff(a, b color.NRGBA) int {
	d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return max(d(a.R, b.R), d(a.G, b.G), d(a.B, b.B), d(a.A, b.A))
}

// trmpFromCore unpacks NSGo's 0xRRGGBBAA colour.
func trmpFromCore(c core.Color) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 24), G: uint8(c >> 16), B: uint8(c >> 8), A: uint8(c)}
}

// trmpCSSColor writes #rrggbb, or #rrggbbaa when the colour is not opaque.
func trmpCSSColor(c color.NRGBA) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}
