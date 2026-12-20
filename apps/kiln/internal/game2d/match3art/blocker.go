package match3art

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/match3"
)

// BlockerKinds are the blocker kinds match3 defines, in the order a set draws them. match3 has no list of them, so this one is held to its constants by a test.
var BlockerKinds = []match3.BlockerKind{match3.BlockerJelly, match3.BlockerIce, match3.BlockerChain, match3.BlockerCrate}

// SpecialKinds are the special kinds match3's DefaultRules create, in the order a set draws them.
var SpecialKinds = []match3.SpecialKind{match3.SpecialLineH, match3.SpecialLineV, match3.SpecialArea, match3.SpecialColor}

// Underlay reports whether kind is drawn beneath the cell's piece: jelly is, the foreground blockers are drawn over it (a crate holds no piece).
func Underlay(kind match3.BlockerKind) bool { return kind == match3.BlockerJelly }

type seg struct{ x0, y0, x1, y1 float64 }

func sdSeg(x, y float64, s seg) float64 {
	dx, dy := s.x1-s.x0, s.y1-s.y0
	h := clamp(((x-s.x0)*dx+(y-s.y0)*dy)/(dx*dx+dy*dy), 0, 1)
	return math.Hypot(x-s.x0-dx*h, y-s.y0-dy*h)
}

func sdSegs(x, y float64, ss []seg) float64 {
	d := math.Inf(1)
	for _, s := range ss {
		d = math.Min(d, sdSeg(x, y, s))
	}
	return d
}

var (
	iceCracks   = []seg{{-0.55, -0.6, -0.15, -0.1}, {-0.15, -0.1, 0.1, -0.25}, {0.1, -0.25, 0.5, 0.35}}
	iceCracks2  = []seg{{-0.15, -0.1, -0.35, 0.45}, {0.1, -0.25, 0.45, -0.55}}
	crateCracks = []seg{{0.2, -0.75, 0.05, -0.45}, {0.05, -0.45, 0.25, -0.2}}
)

// pips draws hp dots, up to 5, along the cell's bottom right, so a stage reads without telling shades apart.
func pips(hp int) layer {
	return func(c ctx, x, y float64) (rgb, float64) {
		r := c.line(0.06)
		for i := range min(hp, 5) {
			d := math.Hypot(x-(0.76-0.17*float64(i)), y-0.78) - r
			if a := c.fill(d); a > 0 {
				return mix(white, rgb{0.12, 0.12, 0.16}, c.fill(-(d + c.line(0.025)))), a
			}
		}
		return rgb{}, 0
	}
}

func jelly(hp int) layer {
	base := rgb{0.94, 0.42, 0.72}
	return func(c ctx, x, y float64) (rgb, float64) {
		d := sdRoundBox(x, y, 0.94, 0.94, 0.24)
		a := c.fill(d)
		if a == 0 {
			return rgb{}, 0
		}
		col, alpha := base, 0.34+0.14*float64(min(hp, 4)-1)
		for k := range min(hp, 4) {
			if r := c.fill(math.Abs(d+0.08+0.13*float64(k)) - c.line(0.022)); r > 0 {
				col, alpha = mix(col, rgb{1, 0.78, 0.9}, r), alpha+(0.9-alpha)*r
			}
		}
		e := math.Hypot((x+0.5)/0.3, (y+0.62)/0.12) - 1
		col = mix(col, white, 0.6*c.fill(e*0.12))
		return col, a * alpha
	}
}

func ice(hp int) layer {
	var cracks []seg
	switch hp {
	case 1:
		cracks = append(append(cracks, iceCracks...), iceCracks2...)
	case 2:
		cracks = iceCracks
	}
	return func(c ctx, x, y float64) (rgb, float64) {
		d := sdRoundBox(x, y, 0.93, 0.93, 0.12)
		a := c.fill(d)
		if a == 0 {
			return rgb{}, 0
		}
		col, alpha := rgb{0.78, 0.91, 1}, 0.4+0.12*float64(min(hp, 4)-1)
		if bevel := c.fill(-(d + 0.12)); bevel > 0 {
			if x+y < 0 {
				col, alpha = mix(col, white, bevel), alpha+(0.9-alpha)*bevel
			} else {
				col, alpha = mix(col, rgb{0.45, 0.68, 0.88}, bevel), alpha+(0.85-alpha)*bevel
			}
		}
		for k := 1; k < min(hp, 4); k++ {
			if r := c.fill(math.Abs(d+0.12+0.12*float64(k)) - c.line(0.018)); r > 0 {
				col, alpha = mix(col, white, r), alpha+(0.7-alpha)*r
			}
		}
		if len(cracks) > 0 {
			if r := c.fill(sdSegs(x, y, cracks) - c.line(0.022)); r > 0 {
				col, alpha = mix(col, white, r), alpha+(0.95-alpha)*r
			}
		}
		return col, a * alpha
	}
}

// chainAngles are the directions of the chain bands, one more each hit point.
var chainAngles = []float64{math.Pi / 4, -math.Pi / 4, 0, math.Pi / 2}

func chain(hp int) layer {
	steel, dark := rgb{0.66, 0.7, 0.75}, rgb{0.2, 0.23, 0.28}
	lock := rgb{0.86, 0.65, 0.22}
	return func(c ctx, x, y float64) (rgb, float64) {
		w := c.line(0.03)
		// The padlock, over the bands.
		shackle := math.Abs(math.Hypot(x, y+0.04)-0.15) - c.line(0.05)
		if y > -0.04 {
			shackle = math.Inf(1)
		}
		if d := math.Min(sdRoundBox(x, y-0.12, 0.25, 0.18, 0.05), shackle); c.fill(d) > 0 {
			col := lock
			if shackle < d+1e-9 {
				col = steel
			}
			if c.fill(math.Hypot(x, y-0.1)-c.line(0.05)) > 0 {
				col = dark
			}
			return mix(col, dark, c.fill(-(d + w))), c.fill(d)
		}
		for _, ang := range chainAngles[:min(hp, len(chainAngles))] {
			cs, sn := math.Cos(ang), math.Sin(ang)
			s, t := x*cs+y*sn, -x*sn+y*cs
			if math.Abs(t) > 0.3 || math.Max(math.Abs(x), math.Abs(y)) > 0.97 {
				continue
			}
			const pitch = 0.32
			k := math.Floor(s/pitch + 0.5)
			ls := s - k*pitch
			var d float64
			if int(k)%2 == 0 {
				d = math.Abs((math.Hypot(ls/0.21, t/0.14)-1)*0.14) - c.line(0.05)
			} else {
				d = sdRoundBox(ls, t, 0.2, c.line(0.055), c.line(0.055))
			}
			if a := c.fill(d); a > 0 {
				col := steel
				if t < 0 {
					col = mix(steel, white, 0.35)
				}
				return mix(col, dark, c.fill(-(d + w))), a
			}
		}
		return rgb{}, 0
	}
}

func crate(hp int) layer {
	wood, frame, plank, darkWood := rgb{0.69, 0.48, 0.25}, rgb{0.54, 0.35, 0.17}, rgb{0.43, 0.27, 0.12}, rgb{0.3, 0.18, 0.08}
	steel := rgb{0.62, 0.66, 0.7}
	return func(c ctx, x, y float64) (rgb, float64) {
		d := sdRoundBox(x, y, 0.92, 0.92, 0.08)
		a := c.fill(d)
		if a == 0 {
			return rgb{}, 0
		}
		col := wood
		if math.Abs(y+0.3) < c.line(0.025) || math.Abs(y-0.3) < c.line(0.025) {
			col = plank
		}
		if hp >= 2 && d < -0.16 {
			if brace := math.Min(math.Abs(x-y), math.Abs(x+y)) / math.Sqrt2; brace < 0.08 {
				col = mix(frame, darkWood, c.fill(-(brace - 0.08 + c.line(0.02))))
			}
		}
		if hp == 1 && c.fill(sdSegs(x, y, crateCracks)-c.line(0.02)) > 0 {
			col = darkWood
		}
		col = mix(col, frame, c.fill(-(d + 0.16)))
		if hp >= 3 && math.Abs(x) > 0.6 && math.Abs(y) > 0.6 {
			col = steel
			if c.fill(math.Hypot(math.Abs(x)-0.76, math.Abs(y)-0.76)-c.line(0.045)) > 0 {
				col = darkWood
			}
		}
		col = mix(col, darkWood, c.fill(-(d + c.line(0.035))))
		return col, a
	}
}

// drawBlocker draws kind at hit points hp, with hp pips.
func drawBlocker(size int, style Style, kind match3.BlockerKind, hp int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	var l layer
	switch kind {
	case match3.BlockerJelly:
		l = jelly(hp)
	case match3.BlockerIce:
		l = ice(hp)
	case match3.BlockerChain:
		l = chain(hp)
	default:
		l = crate(hp)
	}
	render(img, style, l, pips(hp))
	return img
}
