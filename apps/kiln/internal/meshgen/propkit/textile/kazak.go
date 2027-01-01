package textile

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// star is the eight-pointed star that fills the corners of a kazak's field, a quarter of it from its middle outwards.
var star = [4][4]bool{{true, true, true, false}, {true, true, true, true}, {true, true, true, false}, {false, true, false, false}}

// kazakStep is the side in metres of the squares a kazak is drawn in.
const kazakStep = 0.0095

// kazak draws a village rug in bold stepped shapes: a broad border of lozenges between two narrow ones, and a row of large hooked medallions on an open field with half lozenges and stars between them.
func kazak(c *Canvas, o *Options, w float64) {
	field, border, accent := RGB(o.Color("color", "#d3c3a3")), RGB(o.Color("border-color", "#9a3f29")), RGB(o.Color("accent-color", "#22384c"))
	dark, ivory, gold := Lerp(Scale(accent, 0.35), RGB("#1d1a18"), 0.5), RGB("#e2d6bd"), RGB("#b9822f")
	W, H := float64(c.W), float64(c.H)
	// A knot of the design is a stepped square of about kazakStep, as many as fill the rug.
	cols, rows := math.Round(w/kazakStep), math.Round(w*H/W/kazakStep)
	dx, dy := W/cols, H/rows
	// fold is how far t is from the middle of its period.
	fold := func(t, period float64) float64 {
		t = math.Mod(math.Mod(t, period)+period, period)
		return math.Abs(t - period/2)
	}
	const edge, guard, main, inner = 2.0, 6.0, 15.0, 4.0
	const inset = edge + guard + 1 + main + 1 + inner + 1
	fw, fh := cols/2-inset, rows/2-inset
	// As many medallions as keep them about as wide as they are high.
	n := max(1, math.Round(fw/fh*0.9))
	half := fw / n
	mw, mh := half*0.84, fh*0.86
	band := func(along, d float64) Vec {
		switch {
		case d < edge:
			return dark
		case d < edge+guard:
			// Teeth of the border's colour reach into ivory ones.
			d -= edge
			if 2*fold(along, 8) > d*8/guard {
				return border
			}
			return ivory
		case d < edge+guard+1:
			return dark
		case d < edge+guard+1+main:
			d = math.Abs(d - edge - guard - 1 - main/2 + 0.5)
			const period = 24.0
			u := period/2 - fold(along, period)
			switch k := math.Floor(u/1.5)*1.5 + math.Floor(d/1.5)*1.5; {
			case k < 2:
				return dark
			case k < 4:
				return gold
			case k < 5:
				return dark
			case k < 7.5:
				return ivory
			case k < 8.5:
				return dark
			case u > 10 && d < 5 && d > 1:
				return gold
			}
			return border
		case d < edge+guard+1+main+1:
			return dark
		case d < edge+guard+1+main+1+inner:
			if math.Mod(along+d+600, 8) < 4 {
				return accent
			}
			return ivory
		}
		return dark
	}
	c.Each(func(i int, x, y float64) {
		// The shuttle never comes back quite level.
		y += 1.4 * (Noise(x/70, y/40, 0, 0, uint64(o.Seed)) - 0.5)
		cx, cy := Clamp(math.Floor(x/dx), 0, cols-1), Clamp(math.Floor(y/dy), 0, rows-1)
		gx, gy := cx-cols/2+0.5, cy-rows/2+0.5
		ex, ey := min(cx, cols-1-cx), min(cy, rows-1-cy)
		if d := min(ex, ey); d < inset {
			along := gx
			if ex < ey {
				along = gy
			}
			c.Color[i] = band(along, d)
			return
		}
		// The medallion nearest by, and what is left between two of them.
		at := math.Mod(gx+fw+400*half, 2*half) - half
		px, py := math.Abs(at), math.Abs(gy)
		sx, sy := math.Floor(px/2)*2+1, math.Floor(py/2)*2+1
		col := field
		switch k := sx/mw + sy/mh; {
		case k > 1:
			// Hooks stand off the medallion's outline.
			if k < 1+5/mh && math.Mod(math.Floor(py/2), 3) == 1 && py < mh*0.9 {
				col = dark
			}
			// Half lozenges grow from the sides of the field into the gaps.
			h := (half-sx)/(half*0.4) + (fh-sy)/(fh*0.52)
			switch {
			case h < 0.28:
				col = gold
			case h < 0.36:
				col = dark
			case h < 0.72:
				col = accent
			case h < 0.82:
				col = ivory
			case h < 0.95:
				col = dark
			}
			// A star stands between each half lozenge and the medallion.
			qx, qy := int(math.Abs(px-mw*0.60)), int(math.Abs(py-mh*0.80))
			if h > 1 && k > 1+6/mh && qx < 4 && qy < 4 && star[qy][qx] {
				col = border
				if qx == 0 && qy == 0 {
					col = gold
				}
			}
		case k > 1-2.5/mh:
			col = dark
		case k > 0.8:
			col = border
		case k > 0.8-2/mh:
			col = dark
		case k > 0.74-2/mh:
			col = ivory
		case k > 0.46:
			col = accent
			if d := math.Abs(k - 0.58); d < 1.6/mh && math.Mod(math.Floor(py/2), 4) < 2 {
				col = gold
			}
		case k > 0.46-2/mh:
			col = ivory
		case k > 0.2:
			col = border
		case k > 0.2-2/mh:
			col = dark
		default:
			col = gold
		}
		c.Color[i] = col
	})
	knots(c, 3, 2, uint64(o.Seed), func(du, dv float64) float64 { return 2.6 * (0.5 - du*du - dv*dv) })
}

// tassel is a bundle of warp ends knotted at the rug's edge: path runs from the edge outwards.
func tassel(path []Vec) *Shell {
	return Tube(path, Vec{0, 1, 0}, 6, func(t float64) (float64, float64) {
		switch {
		case t < 0.12:
			return 0.0036, 0.003
		case t < 0.3:
			return 0.0058, 0.0042 // the knot
		case t < 0.45:
			return 0.0042, 0.003
		}
		return Mix(0.0052, 0.0072, t), Mix(0.0034, 0.0018, t)
	})
}
