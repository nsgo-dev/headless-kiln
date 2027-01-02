package furcoat

import (
	"image"
	"image/color"
	"math"
)

const (
	// patternCells is how many strands the repeating pattern has along each side, patternTexels how many texels each gets and patternSize the image's side.
	patternCells  = 64
	patternTexels = 8
	patternSize   = patternCells * patternTexels
	// patternCutoff is the alpha a bare texel has and the material's alphaCutoff; a strand's height runs from it to 1.
	patternCutoff = 0.5
	// undercoat is the height up to which the fur is solid, as the woolly hair under the strands is, which hides the skin.
	undercoat = 0.2
)

// strands are the strands of a seamless pattern seen from above: how high the fur reaches at each texel, how bright the strand there is, in sRGB, and the way to its root in cells, 0 where there is only undercoat. roots are the places of the roots in their cells.
type strands struct {
	high, bright []float64
	toRoot       [][2]float64
	roots        [][2]float64
}

// newPattern draws the strands for o. They bend to the middle of their tuft as they rise, so each tuft closes to a point.
func newPattern(o Options) *strands {
	rnd := func(x, y int, channel uint64) float64 {
		return unitFloat(mix(uint64(o.Seed)*0x9e3779b97f4a7c15 ^ mix(uint64(wrap(y, patternCells)*patternCells+wrap(x, patternCells))+channel<<32)))
	}
	// A tuft is about half the fur's length across; the tufts tile with the strands.
	tufts := min(max(int(math.Round(patternCells*o.cell()/(0.5*o.Length))), 2), patternCells/2)
	across := float64(patternCells) / float64(tufts)
	// tuft is the middle of the tuft at a place, how near that is to the next one's, from 0 in the middle to 1 on the border, and how bright it is.
	tuft := func(x, y float64) (mx, my, border, light float64) {
		cx, cy := int(math.Floor(x/across)), int(math.Floor(y/across))
		d1, d2 := math.Inf(1), math.Inf(1)
		for dy := -2; dy <= 2; dy++ {
			for dx := -2; dx <= 2; dx++ {
				tx, ty := wrap(cx+dx, tufts), wrap(cy+dy, tufts)
				px := (float64(cx+dx) + 0.1 + 0.8*rnd(tx, ty, 11)) * across
				py := (float64(cy+dy) + 0.1 + 0.8*rnd(tx, ty, 12)) * across
				if d := math.Hypot(x-px, y-py); d < d1 {
					d1, d2, light = d, d1, rnd(tx, ty, 13)
					mx, my = px, py
				} else if d < d2 {
					d2 = d
				}
			}
		}
		return mx, my, d1 / d2, light
	}
	high := make([]float64, patternSize*patternSize)
	bright := make([]float64, patternSize*patternSize)
	toRoot, roots := make([][2]float64, patternSize*patternSize), make([][2]float64, patternCells*patternCells)
	for i := range high {
		high[i], bright[i] = undercoat, 0.9
	}
	const steps = 32
	for cy := range patternCells {
		for cx := range patternCells {
			x, y := float64(cx)+0.1+0.8*rnd(cx, cy, 1), float64(cy)+0.1+0.8*rnd(cx, cy, 2)
			roots[cy*patternCells+cx] = [2]float64{x - float64(cx), y - float64(cy)}
			mx, my, border, light := tuft(x, y)
			top := (1 - o.Variation*rnd(cx, cy, 3)) * (1 - 0.5*o.Clump*border*border)
			shine := (0.96 - 0.1*rnd(cx, cy, 4) + 0.04*light) * (1 - o.Mottle*(0.25*light+rnd(cx, cy, 5)))
			for k := 1; k <= steps; k++ {
				up := float64(k) / steps
				h := top * up
				bend := 0.35 * o.Clump * math.Pow(h, 1.4)
				px, py := (x+(mx-x)*bend)*patternTexels, (y+(my-y)*bend)*patternTexels
				r := 0.65 * patternTexels * (1 - 0.9*up)
				for ty := int(math.Floor(py - r)); ty <= int(math.Ceil(py+r)); ty++ {
					for tx := int(math.Floor(px - r)); tx <= int(math.Ceil(px+r)); tx++ {
						dx, dy := float64(tx)+0.5-px, float64(ty)+0.5-py
						if dx*dx+dy*dy > r*r {
							continue
						}
						if i := wrap(ty, patternSize)*patternSize + wrap(tx, patternSize); h > high[i] {
							high[i], bright[i] = h, shine
							toRoot[i] = [2]float64{x - (float64(tx)+0.5)/patternTexels, y - (float64(ty)+0.5)/patternTexels}
						}
					}
				}
			}
		}
	}
	return &strands{high, bright, toRoot, roots}
}

// pattern is the strands as one seamless image: alpha is how high the fur reaches at a texel, and the grey a strand's brightness.
func pattern(o Options) image.Image {
	p := newPattern(o)
	img := image.NewNRGBA(image.Rect(0, 0, patternSize, patternSize))
	for i, h := range p.high {
		g := uint8(math.Round(255 * p.bright[i]))
		img.SetNRGBA(i%patternSize, i/patternSize, color.NRGBA{R: g, G: g, B: g, A: uint8(math.Round(255 * (patternCutoff + (1-patternCutoff)*h)))})
	}
	return img
}

func wrap(i, n int) int { return ((i % n) + n) % n }
