package upholstery

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Patterns are the weaves of Weave; the first is a plain cloth, which needs no image.
var Patterns = []string{"plain", "stripes", "diamonds"}

// Velvet paints a square metre of velvet that repeats: patches where the pile lies the other way catch more or less light. It is nearly white, for a material to colour.
func Velvet(seed int64) *Canvas {
	const size = 512
	c := NewCanvas(size, size, Vec{1, 1, 1}, 0.8)
	s := uint64(seed)
	c.Each(func(i int, x, y float64) {
		u, v := x/size, y/size
		// A hand that brushed over it left long strokes.
		bend := 0.35 * Fractal(u*4, v*4, 4, 4, 2, s)
		pile := Smooth(0.3, 0.7, Fractal((u+bend)*5, v*11, 5, 11, 3, s+1))
		hair := Noise(u*256, v*128, 256, 128, s+2)
		k := 0.74 + 0.18*pile + 0.08*hair
		c.Color[i] = Vec{k, k, k}
		c.Height[i] = 0.7*hair + 0.8*Fractal(u*40, v*40, 40, 40, 2, s+3)
		c.Rough[i] = 0.86 - 0.12*pile
	})
	return c
}

// Weave paints the front of a pillow: a ground of one colour with stripes or rows of stepped lozenges in another, drawn thread by thread.
func Weave(pattern string, ground, ink Vec, seed int64) *Canvas {
	const size, threads = 512, 128
	c := NewCanvas(size, size, ground, 0.95)
	s := uint64(seed)
	// fold mirrors t about the middle of a period.
	fold := func(t, period int) int {
		t = (t%period + period) % period
		return min(t, period-1-t)
	}
	dark := func(x, y int) bool {
		switch pattern {
		case "stripes":
			switch t := fold(x-threads/2, 32); {
			case t < 4, t == 6, t == 14:
				return true
			}
		case "diamonds":
			row := fold(y-threads/2-16, 32)
			if row < 2 {
				return row == 0 || (x/2)%2 == 0
			}
			d := fold(x-threads/2, 24)/2*2 + (row-2)/2*2
			return d >= 10 && d < 14 || d >= 18 && d < 20
		}
		return false
	}
	c.Each(func(i int, x, y float64) {
		const wide = size / threads
		tx, ty := int(x)/wide, int(y)/wide
		col := ground
		if dark(tx, ty) {
			col = ink
		}
		u, v := math.Mod(x, wide)/wide-0.5, math.Mod(y, wide)/wide-0.5
		// Warp and weft pass over each other in turn.
		over := u
		if (tx+ty)%2 == 0 {
			over = v
		}
		round := 1 - 2.6*over*over
		own := Noise(float64(tx)*1.3, float64(ty)*1.3, 0, 0, s)
		c.Color[i] = Scale(col, 0.62+0.34*round+0.2*own)
		c.Height[i] = 1.8*round + 0.6*own
	})
	return c
}
