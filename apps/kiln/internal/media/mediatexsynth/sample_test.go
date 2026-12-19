package mediatexsynth

import (
	"image"
	"image/color"
	"math"
)

// hash01 is a deterministic integer hash of (x, y, seed) in [0, 1).
func hash01(x, y, seed int) float64 {
	h := uint32(x)*0x8da6b343 ^ uint32(y)*0xd8163841 ^ uint32(seed)*0xcb1ab31f
	h ^= h >> 13
	h *= 0x5bd1e995
	h ^= h >> 15
	return float64(h) / 4294967296
}

// valueNoise is bilinear value noise with cells of the given size.
func valueNoise(x, y, cell, seed int) float64 {
	cx, cy := x/cell, y/cell
	fx, fy := float64(x%cell)/float64(cell), float64(y%cell)/float64(cell)
	fx, fy = fx*fx*(3-2*fx), fy*fy*(3-2*fy)
	a, b := hash01(cx, cy, seed), hash01(cx+1, cy, seed)
	c, d := hash01(cx, cy+1, seed), hash01(cx+1, cy+1, seed)
	return (a*(1-fx)+b*fx)*(1-fy) + (c*(1-fx)+d*fx)*fy
}

// pebbleSample is a procedural photo stand-in that does not tile: pebbles of varied size and colour on a noisy ground, lit by a gradient from left to right and top to bottom.
func pebbleSample(w, h, seed int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	type pebble struct{ x, y, r, cr, cg, cb float64 }
	var pebbles []pebble
	for i := range w * h / 90 {
		pebbles = append(pebbles, pebble{
			x: hash01(i, 1, seed) * float64(w), y: hash01(i, 2, seed) * float64(h),
			r:  3 + 6*hash01(i, 3, seed),
			cr: 0.45 + 0.4*hash01(i, 4, seed), cg: 0.35 + 0.3*hash01(i, 5, seed), cb: 0.25 + 0.3*hash01(i, 6, seed),
		})
	}
	for y := range h {
		for x := range w {
			n := 0.6*valueNoise(x, y, 8, seed) + 0.4*hash01(x, y, seed+7)
			r, g, b := 0.22+0.18*n, 0.18+0.15*n, 0.12+0.1*n
			for _, p := range pebbles {
				dx, dy := float64(x)+0.5-p.x, float64(y)+0.5-p.y
				if d := math.Sqrt(dx*dx+dy*dy) / p.r; d < 1 {
					shade := 1 - 0.45*d*d + 0.1*hash01(x, y, seed+11)
					r, g, b = p.cr*shade, p.cg*shade, p.cb*shade
				}
			}
			light := 0.65 + 0.35*float64(x)/float64(w-1) + 0.15*float64(y)/float64(h-1)
			img.SetNRGBA(x, y, color.NRGBA{R: to8(r * light), G: to8(g * light), B: to8(b * light), A: 255})
		}
	}
	return img
}

// skewedSample has correlated, skewed colour statistics: mostly dark with bright flecks, tinted along a warm axis.
func skewedSample(w, h, seed int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			n := valueNoise(x, y, 6, seed)
			v := math.Pow(0.55*n+0.45*hash01(x, y, seed+3), 2.2)
			t := hash01(x, y, seed+5)
			img.SetNRGBA(x, y, color.NRGBA{R: to8(0.05 + 0.9*v), G: to8(0.04 + 0.6*v + 0.1*t), B: to8(0.03 + 0.35*v + 0.2*t*t), A: 255})
		}
	}
	return img
}

func to8(v float64) uint8 { return uint8(math.Round(min(max(v, 0), 1) * 255)) }

// smoothSample is skewedSample without its per-pixel grain, so bilinear filtering of its Gaussianized texture between texels barely narrows the histogram and a test can see the blend's own effect.
func smoothSample(w, h, seed int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := math.Pow(0.6*valueNoise(x, y, 8, seed)+0.4*valueNoise(x, y, 5, seed+1), 2.2)
			t := valueNoise(x, y, 7, seed+2)
			img.SetNRGBA(x, y, color.NRGBA{R: to8(0.05 + 0.9*v), G: to8(0.04 + 0.6*v + 0.1*t), B: to8(0.03 + 0.35*v + 0.2*t*t), A: 255})
		}
	}
	return img
}
