package scenelook

import "math"

// A pattern is drawn in shares of the material's colour, which on white and pastels turns cloth grey and stone filthy: there even a faint stain shows, and in truth light bounces about in the pits of a light material until they are nearly as bright as the rest. So the lighter the colour, the less of a pattern's contrast is left in it, about the colour itself as the mean, and the more of it only the relief and the roughness show.

// calm is how a surface is drawn on a light colour: keep is the share of its contrast that is left on white, and mean what its pattern multiplies a colour by on average over open, level ground.
type calm struct {
	keep float64
	mean RGB
}

// calms holds the surfaces whose whole pattern is calmed. Painted metal calms its paint alone, for its chips are of another material, and rust and glaze are what they are on any colour.
var calms = map[string]calm{
	"stone":         {0.35, RGB{0.921, 0.915, 0.904}},
	"cracked-stone": {0.35, RGB{0.714, 0.706, 0.693}},
	"mossy-stone":   {0.35, RGB{0.714, 0.706, 0.693}},
	"hide":          {0.3, RGB{0.757, 0.747, 0.723}},
	"scaly-hide":    {0.3, RGB{0.721, 0.729, 0.731}},
	"scute":         {0.3, RGB{0.92, 0.90, 0.86}},
	"skin":          {0.6, RGB{0.975, 0.954, 0.926}},
	"horn":          {0.22, RGB{0.888, 0.865, 0.836}},
	"bone":          {0.45, RGB{0.905, 0.841, 0.774}},
	"bark":          {0.3, RGB{0.816, 0.804, 0.788}},
	"wood":          {0.35, RGB{1.002, 0.971, 0.947}},
	"moss":          {0.3, RGB{0.987, 0.913, 0.826}},
	"leather":       {0.3, RGB{0.939, 0.93, 0.921}},
	"cloth":         {0.2, RGB{0.865, 0.865, 0.865}},
	"velvet":        {0.3, RGB{1, 1, 1}},
	"straw":         {0.35, RGB{0.85, 0.84, 0.82}},
	"wicker":        {0.35, RGB{0.82, 0.80, 0.78}},
	"metal":         {0.5, RGB{0.94, 0.94, 0.94}},
	paintedMetal:    {0.4, RGB{1.037, 1.018, 1.012}},
}

const paintedMetal = "painted-metal"

// What is left of the light a pattern's creases and the sculpt's hollows keep out of white, and of the tint variation from one primitive to the next.
const (
	lightShade  = 0.5
	lightDarken = 0.35
	lightVary   = 0.4
)

// Lightness is how far the linear colour c counts as light: 0 for dark, mid and saturated colours, 1 for white and pastels.
func Lightness(c RGB) float64 {
	return step(0.38, 0.58, math.Sqrt(max(0, min(c[0], c[1], c[2]))*c.luma()))
}

// Darken is the share of a surface's own darkening in hollows that is left on the colour c.
func Darken(c RGB) float64 { return lerp(1, lightDarken, Lightness(c)) }

// settle is the colour col a pattern gave the light colour base, with the part of its contrast taken out that light says.
func (l *Look) settle(col, base RGB, light float64) RGB {
	if light == 0 || l.calm.keep == 0 {
		return col
	}
	for a := range col {
		even := base[a] * (1 + l.calm.keep*(col[a]/(base[a]*l.calm.mean[a])-1))
		col[a] += light * (even - col[a])
	}
	return col
}

// vary moves the colour c to the tint of the primitive whose number, times the variation, is v: darker and cooler or lighter and warmer. On a light colour the tints lie on both sides of it, for there a cast shows.
func vary(c RGB, v, light float64) RGB {
	v *= lerp(1, lightVary, light)
	return c.times(1+0.38*v).toward(RGB{c[0] * 1.12, c[1], c[2] * 0.84}, 0.5*(1-light)+0.5*v)
}
