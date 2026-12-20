package mediastoreart

import (
	"image"
	"math"
)

// Fade widths as fractions of a profile background's width and height: Steam asks to "transition at least the sides and bottom of the image to black so there are no visible edges" (DocSteamCommunityItems).
const (
	fadeSide   = 0.15
	fadeBottom = 0.25
)

// fadeEdges darkens img's colour to black toward its left, right and bottom edges, keeping alpha.
func fadeEdges(img *image.RGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	sw, sh := fadeSide*float64(w), fadeBottom*float64(h)
	for y := range h {
		fy := smoothstep((float64(h-y) - 0.5) / sh)
		for x := range w {
			fx := smoothstep((math.Min(float64(x), float64(w-1-x)) + 0.5) / sw)
			f := fx * fy
			if f >= 1 {
				continue
			}
			o := img.PixOffset(x, y)
			for c := range 3 {
				img.Pix[o+c] = uint8(math.Round(float64(img.Pix[o+c]) * f))
			}
		}
	}
}

// smoothstep eases t, clamped to 0..1, with zero slope at both ends; values under 1% become 0, so the outermost row and columns come out black.
func smoothstep(t float64) float64 {
	t = math.Min(math.Max(t, 0), 1)
	t = t * t * (3 - 2*t)
	if t < 0.01 {
		return 0
	}
	return t
}

// badgeMetal is each badge level's frame colour, rising in value as Steam asks ("The badges should increase accordingly in desirability and value"): bronze, silver, gold, platinum and diamond.
var badgeMetal = [BadgeLevels][3]float64{
	{0.63, 0.39, 0.20},
	{0.70, 0.73, 0.77},
	{0.89, 0.69, 0.19},
	{0.84, 0.90, 0.94},
	{0.43, 0.78, 1.00},
}

// badgeSamples is the supersampling grid edge for a badge frame's anti-aliasing.
const badgeSamples = 4

// badgeFrame draws badge level lv's frame on a transparent w×h canvas: a disc with a metal ring that thickens and brightens with the level, a highlight ring from level 3, one pip per level along the top, and for the foil badge a rainbow ring with sparkles, the "special treatment worthy of the foil cards" Steam asks for.
func badgeFrame(w, h, lv int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	inv := 1 / float64(badgeSamples*badgeSamples)
	for y := range h {
		for x := range w {
			var r, g, b, a float64
			for sy := range badgeSamples {
				for sx := range badgeSamples {
					px := float64(x) + (float64(sx)+0.5)/badgeSamples
					py := float64(y) + (float64(sy)+0.5)/badgeSamples
					cr, cg, cb, ca := badgeSample(px/float64(w), py/float64(h), lv)
					r, g, b, a = r+cr*ca, g+cg*ca, b+cb*ca, a+ca
				}
			}
			o := img.PixOffset(x, y)
			img.Pix[o] = unit8(r * inv)
			img.Pix[o+1] = unit8(g * inv)
			img.Pix[o+2] = unit8(b * inv)
			img.Pix[o+3] = unit8(a * inv)
		}
	}
	return img
}

func unit8(v float64) uint8 { return uint8(math.Round(255 * math.Min(math.Max(v, 0), 1))) }

// badgeSample is the frame's straight colour and coverage at (u, v) in fractions of the canvas.
func badgeSample(u, v float64, lv int) (r, g, b, a float64) {
	const outer = 0.47
	dx, dy := u-0.5, v-0.5
	d := math.Hypot(dx, dy)
	if d > outer {
		return 0, 0, 0, 0
	}
	level := min(lv, BadgeLevels)
	ring := 0.05 + 0.012*float64(level)
	inner := outer - ring
	// shade lights the frame from above.
	shade := 1.15 - 0.3*(dy/outer+1)/2
	angle := math.Atan2(dy, dx)
	mid := outer - ring/2
	// Pips sit on the ring's centre line across the top, 18 degrees apart.
	if lv < BadgeFoil {
		for i := range lv {
			pa := -math.Pi/2 + (float64(i)-float64(lv-1)/2)*math.Pi/10
			if math.Hypot(u-0.5-mid*math.Cos(pa), v-0.5-mid*math.Sin(pa)) < ring*0.32 {
				return 0.98, 0.97, 0.92, 1
			}
		}
	} else {
		for _, sa := range []float64{-math.Pi / 2, math.Pi / 6, 5 * math.Pi / 6} {
			sx, sy := u-0.5-mid*math.Cos(sa), v-0.5-mid*math.Sin(sa)
			// A four-point star: the sum of the axes' square roots bounds a concave diamond.
			if math.Sqrt(math.Abs(sx))+math.Sqrt(math.Abs(sy)) < math.Sqrt(ring*0.9) {
				return 1, 1, 1, 1
			}
		}
	}
	if d > inner {
		var c [3]float64
		if lv == BadgeFoil {
			c = hue((angle + math.Pi) / (2 * math.Pi))
		} else {
			c = badgeMetal[lv-1]
		}
		return c[0] * shade, c[1] * shade, c[2] * shade, 1
	}
	if level >= 3 && d > inner-0.018 {
		return 0.95, 0.95, 0.9, 1
	}
	// The disc takes on a little of the ring's colour as the level rises.
	c := badgeMetal[level-1]
	if lv == BadgeFoil {
		c = [3]float64{0.75, 0.6, 0.95}
	}
	k := 0.04 * float64(level)
	base := [3]float64{0.10, 0.12, 0.16}
	return base[0] + (c[0]-base[0])*k, base[1] + (c[1]-base[1])*k, base[2] + (c[2]-base[2])*k, 1
}

// hue is a pale rainbow colour at t of the way round the colour wheel.
func hue(t float64) [3]float64 {
	var c [3]float64
	for i := range 3 {
		c[i] = 0.72 + 0.28*math.Cos(2*math.Pi*(t-float64(i)/3))
	}
	return c
}
