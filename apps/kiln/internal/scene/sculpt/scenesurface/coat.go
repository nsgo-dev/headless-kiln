package scenesurface

import "strings"

// Coat is a thin layer over a surface where its mask lets it settle: moss on top and in the seams, dust, rust, wear on the edges, or a colour in the recesses of the sculpt's own detail. A named coat brings a colour, a roughness and a mask, which the other fields replace.
type Coat struct {
	Name string
	// Color is the coat's linear colour with HasColor, Roughness and Metallic its values, NaN-free with Has set.
	Color                 RGB
	HasColor              bool
	Roughness, Metallic   float64
	HasRough, HasMetallic bool
	// On is the mask (Masks) and Amount how much of the surface it covers, from 0 to 1.
	On     string
	Amount float64
	kind   *coatKind
}

// Masks are the places a coat settles: up on what faces up, cavity in what light does not reach, edge on convex edges, low and high on the bottom and the top of the detail layers' relief, and noise in patches anywhere.
var Masks = []string{"up", "cavity", "edge", "low", "high", "noise"}

type coatKind struct {
	name         string
	color, tip   RGB
	rough, metal float64
	on           string
	// patch is how much noise breaks the mask's edge up, soft how wide the edge is, freq the noise's frequency per unit of the surface's scale, thick the coat's thickness in units of the scale and bump the relief of its own top.
	patch, soft, freq, thick, bump float64
	// cavity adds to an up mask what settles in sheltered places.
	cavity float64
	// shine keeps the surface's own colour and changes it by tip instead of covering it.
	shine bool
}

var coatKinds = []coatKind{
	{name: "moss", color: RGB{0.038, 0.066, 0.014}, tip: RGB{0.15, 0.20, 0.04}, rough: 0.97, on: "up", cavity: 0.55, patch: 1.05, soft: 0.10, freq: 1.7, thick: 0.05, bump: 0.05},
	{name: "lichen", color: RGB{0.27, 0.30, 0.22}, tip: RGB{0.44, 0.44, 0.33}, rough: 0.94, on: "noise", patch: 1, soft: 0.10, freq: 3.4, thick: 0.008, bump: 0.012},
	{name: "dust", color: RGB{0.36, 0.30, 0.22}, tip: RGB{0.45, 0.39, 0.30}, rough: 0.98, on: "up", cavity: 0.35, patch: 0.6, soft: 0.6, freq: 1.4},
	{name: "dirt", color: RGB{0.050, 0.036, 0.024}, tip: RGB{0.09, 0.066, 0.044}, rough: 0.96, on: "cavity", patch: 0.6, soft: 0.45, freq: 1.8},
	{name: "snow", color: RGB{0.78, 0.83, 0.90}, tip: RGB{0.90, 0.92, 0.95}, rough: 0.7, on: "up", cavity: 0.1, patch: 0.5, soft: 0.10, freq: 1.6, thick: 0.09, bump: 0.01},
	{name: "rust", color: RGB{0.15, 0.045, 0.014}, tip: RGB{0.33, 0.12, 0.03}, rough: 0.95, on: "cavity", patch: 1.1, soft: 0.16, freq: 2.2, thick: 0.004, bump: 0.02},
	{name: "wear", tip: RGB{1.5, 1.42, 1.3}, rough: -0.12, on: "edge", patch: 0.6, soft: 0.35, freq: 4, shine: true},
}

// CoatNames are the named coats.
func CoatNames() []string {
	out := make([]string, len(coatKinds))
	for i := range coatKinds {
		out[i] = coatKinds[i].name
	}
	return out
}

// KnownCoat reports whether name is a named coat.
func KnownCoat(name string) bool { return namedCoat(name) != nil }

func namedCoat(name string) *coatKind {
	name = strings.ToLower(strings.TrimSpace(name))
	for i := range coatKinds {
		if coatKinds[i].name == name {
			return &coatKinds[i]
		}
	}
	return nil
}

// filled is the coat with its kind looked up and its own fields laid over it.
func (c Coat) filled() Coat {
	k := coatKind{rough: 0.9, on: "noise", patch: 0.7, soft: 0.2, freq: 2}
	if n := namedCoat(c.Name); n != nil {
		k = *n
	}
	if c.HasColor {
		k.color, k.tip, k.shine = c.Color, c.Color.times(1.35), false
	}
	if c.On != "" && c.On != k.on {
		k.on, k.cavity = c.On, 0
		if c.On == "low" || c.On == "high" {
			// The detail draws the coat's outline, so noise only frays it.
			k.patch, k.soft = 0.15, 0.3
		}
	}
	if c.HasRough {
		k.rough = c.Roughness
	}
	if c.HasMetallic {
		k.metal = c.Metallic
	}
	c.kind = &k
	return c
}

// lay covers s with the coat where its mask is above the amount's threshold.
func (c *Coat) lay(s *Sample, in *Point, q [3]float64, l *Look) {
	k := c.kind
	seed := l.Seed + 0x71c9 + uint64(k.freq*4096)
	var m float64
	switch k.on {
	case "up":
		m = 0.75*in.Up + k.cavity*(1-in.Open)*2 + 0.25*s.Shade
	case "cavity":
		m = 1.5*(1-in.Open) - 0.7*in.Curv + 0.6*s.Shade - 0.2
	case "edge":
		m = 2.2*in.Curv - 0.1
	case "low":
		m = in.Low*2 - 1
	case "high":
		m = 1 - in.Low*2
	default:
		m = -0.05 + 0.30*in.Up
	}
	if (k.on == "low" || k.on == "high") && in.Low < 0 {
		return
	}
	// The threshold runs from above anything the mask reaches at amount 0 to below everything at 1.
	th := lerp(1.25, -0.95, c.Amount)
	reach := k.patch * 0.9
	if m+reach < th {
		return
	}
	n := l.fbm(in, q, k.freq, 4, seed) * k.patch * 1.35
	w := l.soft(in, k.soft)
	cover := step(th, th+w, m+n)
	if cover == 0 {
		return
	}
	tuft := l.fbm(in, q, k.freq*9, 2, seed+7)
	s.Height += l.Scale * cover * (k.thick*step(th, th+0.45, m+n) + k.bump*tuft)
	if s.heightOnly {
		return
	}
	s.Shade *= 1 - 0.7*cover
	if k.shine {
		t := 0.75 * cover
		s.Color = s.Color.toward(s.Color.mul(k.tip), t)
		s.Rough += k.rough * t
		return
	}
	tone := clamp01(0.5 + 1.1*l.fbm(in, q, k.freq*0.8, 2, seed+13) + 0.8*tuft)
	col := k.color.toward(k.tip, tone)
	// A coat's own light comes from its tufts: dark between them, bright on their tips.
	col = col.times(1 + 0.5*tuft)
	s.Color = s.Color.toward(col, cover)
	s.Rough = lerp(s.Rough, k.rough, cover)
	s.Metal = lerp(s.Metal, k.metal, cover)
}
