// Package colora11y holds the colour accessibility measures Kiln's checks share: colour vision simulation over NSGo Game's a11y package, CIEDE2000 colour difference, WCAG contrast under each vision and hex colour lists. kiln palettecheck, kiln localize -a11y and kiln matchset use it.
package colora11y

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/a11y"
	"github.com/nsgo-dev/nsgo/core"
)

// Vision is a colour vision a colour is seen with.
type Vision string

// The visions colours are checked under. Normal and the three dichromacies are NSGo Game's a11y modes; a11y has no achromatopsia, so Kiln simulates it as kiln texcolorblind does, with Rec. 709 luminance in linear RGB. NSGo Game issue: https://github.com/nsgo-dev/nsgo-game/issues/4154
const (
	Normal        Vision = "normal"
	Protanopia    Vision = "protanopia"
	Deuteranopia  Vision = "deuteranopia"
	Tritanopia    Vision = "tritanopia"
	Achromatopsia Vision = "achromatopsia"
)

// Visions are every vision in report order; DefaultVisions leave out achromatopsia, which about one person in 30,000 has.
var (
	Visions        = []Vision{Normal, Protanopia, Deuteranopia, Tritanopia, Achromatopsia}
	DefaultVisions = []Vision{Normal, Protanopia, Deuteranopia, Tritanopia}
)

// ParseVision parses a vision name; a11y.ParseColorVision's aliases (none for normal) are accepted, its high-contrast mode is not a vision.
func ParseVision(s string) (Vision, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if Vision(s) == Achromatopsia {
		return Achromatopsia, true
	}
	m, ok := a11y.ParseColorVision(s)
	if !ok || m == a11y.VisionHighContrast {
		return "", false
	}
	return Vision(m.String()), true
}

func (v Vision) mode() (a11y.ColorVision, bool) {
	m, ok := a11y.ParseColorVision(string(v))
	return m, ok && v != Achromatopsia
}

// Simulate returns c as v sees it at severity in [0, 1]: a11y.Simulate at full severity and a11y.SimulateAt below it, or for achromatopsia linear RGB moved toward its Rec. 709 luminance by severity. Normal vision and severity 0 return c; alpha is kept.
func Simulate(c core.Color, v Vision, severity float64) core.Color {
	if v == Normal || !(severity > 0) {
		return c
	}
	severity = min(severity, 1)
	if v == Achromatopsia {
		r, g, b, _ := c.Components()
		lr, lg, lb := linear(r), linear(g), linear(b)
		y := 0.2126*lr + 0.7152*lg + 0.0722*lb
		return pack(encode(lr+(y-lr)*severity), encode(lg+(y-lg)*severity), encode(lb+(y-lb)*severity), uint32(c&0xff))
	}
	m, ok := v.mode()
	if !ok {
		return c
	}
	if severity == 1 {
		return a11y.Simulate(c, m)
	}
	return a11y.SimulateAt(c, m, severity)
}

// WCAG 2.x success criterion 1.4.3's minimum contrast ratios for normal and large text; 1.4.11 asks the same 3:1 of icons and other graphics.
const (
	MinContrast      = 4.5
	MinContrastLarge = 3
)

// Contrast returns the WCAG contrast ratio of fg on bg as v sees them at severity: fg's alpha is composited over bg first, then both are simulated and measured with a11y.ContrastRatio.
func Contrast(fg, bg core.Color, v Vision, severity float64) float64 {
	if fg&0xff < 0xff {
		fg = fg.Over(bg)
	}
	return a11y.ContrastRatio(Simulate(fg, v, severity), Simulate(bg, v, severity))
}

// FromNRGBA converts c to an NSGo colour.
func FromNRGBA(c color.NRGBA) core.Color {
	return core.Color(uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A))
}

// ToNRGBA converts c to a straight-alpha Go colour.
func ToNRGBA(c core.Color) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 24), G: uint8(c >> 16), B: uint8(c >> 8), A: uint8(c)}
}

// Hex writes c as #rrggbb, or #rrggbbaa when it is not opaque.
func Hex(c core.Color) string {
	if c&0xff == 0xff {
		return fmt.Sprintf("#%06x", uint32(c)>>8)
	}
	return fmt.Sprintf("#%08x", uint32(c))
}

// ParseHex reads #rrggbb, or #rrggbbaa when alpha is allowed; the # is optional.
func ParseHex(s string, alpha bool) (core.Color, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(h, 16, 32)
	switch {
	case err == nil && len(h) == 6:
		return core.Color(uint32(v)<<8 | 0xff), nil
	case err == nil && len(h) == 8 && alpha:
		return core.Color(uint32(v)), nil
	case alpha:
		return 0, fmt.Errorf("want #rrggbb or #rrggbbaa, got %q", s)
	}
	return 0, fmt.Errorf("want #rrggbb, got %q", s)
}

// PaletteEntry is one entry of a colour list: an optional name and an RGB.
type PaletteEntry struct {
	Name string
	RGB  color.NRGBA
}

// ParsePaletteEntry reads one entry, #rrggbb or name=#rrggbb (the # optional).
func ParsePaletteEntry(f string) (PaletteEntry, error) {
	f = strings.TrimSpace(f)
	name, hex, ok := strings.Cut(f, "=")
	if !ok {
		name, hex = "", f
	}
	c, err := ParseHex(hex, false)
	if err != nil {
		return PaletteEntry{}, fmt.Errorf("want #rrggbb or name=#rrggbb, got %q", f)
	}
	return PaletteEntry{Name: strings.TrimSpace(name), RGB: ToNRGBA(c)}, nil
}

// ParsePalette reads comma-separated entries, each #rrggbb or name=#rrggbb (the # optional).
func ParsePalette(s string) ([]PaletteEntry, error) {
	var out []PaletteEntry
	for f := range strings.SplitSeq(s, ",") {
		e, err := ParsePaletteEntry(f)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

func linear(u float64) float64 {
	if u <= 0.04045 {
		return u / 12.92
	}
	return math.Pow((u+0.055)/1.055, 2.4)
}

func encode(c float64) float64 {
	c = min(max(c, 0), 1)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

func pack(r, g, b float64, alpha uint32) core.Color {
	q := func(v float64) uint32 { return uint32(math.Round(min(max(v, 0), 1) * 255)) }
	return core.Color(q(r)<<24 | q(g)<<16 | q(b)<<8 | alpha&0xff)
}
