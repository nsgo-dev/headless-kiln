package match3art

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/match3"
)

// Style is how pieces are drawn.
type Style string

const (
	// StyleFlat is antialiased vector art with soft shading and a gloss.
	StyleFlat Style = "flat"
	// StylePixel is hard-edged pixel art on a grid of a quarter of the cell's pixels, with an outline, banded shading and a highlight, scaled up by whole pixels.
	StylePixel Style = "pixel"
)

// Styles are the styles -style takes.
var Styles = []Style{StyleFlat, StylePixel}

type rgb [3]float64

func rgbF(c color.NRGBA) rgb { return rgb{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255} }

func (c rgb) mul(k float64) rgb { return rgb{c[0] * k, c[1] * k, c[2] * k} }

func mix(a, b rgb, t float64) rgb {
	return rgb{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

var white = rgb{1, 1, 1}

// ctx is what a layer needs of the raster: aa, the width of an antialiased edge (near zero in pixel style, so edges are hard), and cell, the size of a pixel, both in normalized cell units.
type ctx struct {
	aa, cell float64
	pixel    bool
}

// fill is the coverage of a point at signed distance d from an edge.
func (c ctx) fill(d float64) float64 { return clamp(0.5-d/c.aa, 0, 1) }

// line is the width of a line at least w wide and a pixel wide.
func (c ctx) line(w float64) float64 { return math.Max(w, c.cell*0.55) }

// band quantizes a shading factor in pixel style.
func (c ctx) band(v float64) float64 {
	if c.pixel {
		return math.Round(v*4) / 4
	}
	return v
}

// layer returns the colour and alpha of a point in normalized cell coordinates.
type layer func(c ctx, x, y float64) (rgb, float64)

// render composites layers in order over dst, a square image.
func render(dst *image.NRGBA, style Style, layers ...layer) {
	s := dst.Rect.Dx()
	if style == StylePixel {
		g := max(8, s/4)
		c := ctx{aa: 1e-6, cell: 2 / float64(g), pixel: true}
		type px struct {
			col rgb
			a   float64
		}
		cells := make([][]px, g*g)
		for gy := range g {
			for gx := range g {
				x, y := (float64(gx)+0.5)/float64(g)*2-1, (float64(gy)+0.5)/float64(g)*2-1
				for _, l := range layers {
					col, a := l(c, x, y)
					cells[gy*g+gx] = append(cells[gy*g+gx], px{col, a})
				}
			}
		}
		for py := range s {
			for pxx := range s {
				for _, p := range cells[(py*g/s)*g+pxx*g/s] {
					over(dst, pxx, py, p.col, p.a)
				}
			}
		}
		return
	}
	c := ctx{aa: 2 / float64(s), cell: 2 / float64(s)}
	for py := range s {
		for px := range s {
			x, y := (float64(px)+0.5)/float64(s)*2-1, (float64(py)+0.5)/float64(s)*2-1
			for _, l := range layers {
				col, a := l(c, x, y)
				over(dst, px, py, col, a)
			}
		}
	}
}

// over composites straight-alpha col at alpha a over dst's pixel.
func over(dst *image.NRGBA, x, y int, col rgb, a float64) {
	if !(a > 0) {
		return
	}
	a = math.Min(a, 1)
	i := dst.PixOffset(x, y)
	p := dst.Pix[i : i+4 : i+4]
	da := float64(p[3]) / 255
	oa := a + da*(1-a)
	for k := range 3 {
		v := (clamp(col[k], 0, 1)*a + float64(p[k])/255*da*(1-a)) / oa
		p[k] = uint8(math.Round(v * 255))
	}
	p[3] = uint8(math.Round(oa * 255))
}

// xform is a piece's state in an animation: its scale, opacity and how far it is lit toward white.
type xform struct{ scale, alpha, bright float64 }

var still = xform{scale: 1, alpha: 1}

// sdfAt is the distance to shape drawn at scale s, in cell units.
func sdfAt(shape Shape, x, y, s float64) float64 { return sdf(shape, x/s, y/s) * s }

// body draws a shaded piece of shape in base.
func body(shape Shape, base rgb, s float64, xf xform) layer {
	return func(c ctx, x, y float64) (rgb, float64) {
		d := sdfAt(shape, x, y, s)
		cov := c.fill(d)
		if cov == 0 {
			return rgb{}, 0
		}
		u, v := x/s, y/s
		col := base.mul(c.band(1.12 - 0.3*(v+1)/2 - 0.1*(u+1)/2))
		// A darker rim on the side away from the light, top left.
		rim := clamp((u+v)*1.2+0.3, 0, 1) * (1 - clamp(-d/0.16, 0, 1))
		if c.pixel {
			rim = math.Round(rim)
		}
		col = mix(col, base.mul(0.62), rim)
		col = mix(col, base.mul(0.3), c.fill(-(d + c.line(0.045))))
		e := math.Hypot((u+0.28)/0.25, (v+0.36)/0.14) - 1
		col = mix(col, white, 0.7*c.fill(e*0.18)*c.fill(d+0.12))
		col = mix(col, white, xf.bright)
		return col, cov * xf.alpha
	}
}

// stripes draws a line special's stripes across shape: horizontal for line_h, which clears a row, vertical for line_v.
func stripes(shape Shape, vertical bool, s float64, xf xform) layer {
	return func(c ctx, x, y float64) (rgb, float64) {
		d := sdfAt(shape, x, y, s)
		t := y
		if vertical {
			t = x
		}
		t /= s
		band := math.Min(math.Abs(t+0.34), math.Min(math.Abs(t), math.Abs(t-0.34))) * s
		a := c.fill(band-c.line(0.075)) * c.fill(d+c.line(0.045)*1.6)
		return mix(white, rgb{1, 0.96, 0.85}, 0.3), 0.92 * a * xf.alpha
	}
}

// wrapper draws an area special's candy wrapper: a band of light and dark stripes around shape, drawn small inside it.
func wrapper(shape Shape, base rgb, s float64, xf xform) layer {
	const in, out = 0.04, 0.2
	return func(c ctx, x, y float64) (rgb, float64) {
		d := sdfAt(shape, x, y, s)
		a := c.fill(d-out) * (1 - c.fill(d-in))
		if a == 0 {
			return rgb{}, 0
		}
		col := rgb{1, 0.97, 0.88}
		if f := (x - y) * 2.6; f-math.Floor(f) < 0.5 {
			col = base.mul(0.55)
		}
		w := c.line(0.03)
		edge := math.Max(c.fill(-(d - out + w)), c.fill(d-in-w))
		return mix(mix(col, white, xf.bright), base.mul(0.25), edge), a * xf.alpha
	}
}

// sprinkles draws a colour bomb's sprinkles, one of each colour in turn.
func sprinkles(colors []Color, s float64, xf xform) layer {
	const n = 13
	return func(c ctx, x, y float64) (rgb, float64) {
		x, y = x/s, y/s
		r := c.line(0.085) / s
		for i := range n {
			ang := float64(i) * 2.399963
			rad := 0.6 * math.Sqrt((float64(i)+0.5)/n)
			d := math.Hypot(x-math.Cos(ang)*rad, y-math.Sin(ang)*rad) - r
			if a := c.fill(d * s); a > 0 {
				col := rgbF(colors[i%len(colors)].RGB)
				col = mix(col, col.mul(0.35), c.fill(-(d*s + c.line(0.025))))
				return mix(col, white, xf.bright), a * xf.alpha
			}
		}
		return rgb{}, 0
	}
}

// arrow draws a bring-down item's arrow pointing down.
func arrow(s float64, xf xform) layer {
	return func(c ctx, x, y float64) (rgb, float64) {
		x, y = x/s, y/s
		d := math.Min(sdRoundBox(x, y+0.22, 0.14, 0.26, 0.03), sdTriangle(x, y-0.14, 0.36)) * s
		return mix(rgb{0.36, 0.22, 0.07}, white, xf.bright), c.fill(d) * xf.alpha
	}
}

// halo draws a glow of strength p around the outline at distance dist.
func halo(dist func(x, y float64) float64, p float64) layer {
	return func(c ctx, x, y float64) (rgb, float64) {
		a := p * 0.8 * clamp(1-dist(x, y)/0.17, 0, 1)
		if c.pixel {
			a = math.Round(a*3) / 3
		}
		return rgb{1, 0.96, 0.7}, a
	}
}

// burst draws a pop's sparkles flying out at time t from 0 to 1.
func burst(base rgb, t float64) layer {
	col := mix(base, white, 0.5)
	return func(c ctx, x, y float64) (rgb, float64) {
		if t < 0.12 {
			return rgb{}, 0
		}
		r := c.line(0.14*(1-t) + 0.05)
		for i := range 8 {
			ang := float64(i)*math.Pi/4 + 0.3
			rad := 0.3 + 0.62*t
			if a := c.fill(math.Hypot(x-math.Cos(ang)*rad, y-math.Sin(ang)*rad) - r); a > 0 {
				return col, a * (1 - 0.8*t*t)
			}
		}
		return rgb{}, 0
	}
}

// token is a piece a match3 board holds: a colour's regular piece, a colour's special, the colourless colour bomb or a bring-down item. Its name is its match3 level layout token.
type token struct {
	name    string
	color   Color
	special match3.SpecialKind
	item    bool
}

func (t token) piece() match3.Piece {
	return match3.Piece{Color: t.color.ID, Special: t.special, Item: t.item}
}

var (
	chocolate = rgb{0.26, 0.17, 0.2}
	gold      = rgb{0.91, 0.73, 0.29}
)

// layers are tok's drawing in state xf, and the distance to its outline.
func (t token) layers(colors []Color, xf xform) ([]layer, func(x, y float64) float64) {
	s := xf.scale
	switch {
	case t.item:
		return []layer{body(ShapeCircle, gold, s, xf), arrow(s, xf)}, func(x, y float64) float64 { return sdfAt(ShapeCircle, x, y, s) }
	case t.special == match3.SpecialColor:
		return []layer{body(ShapeCircle, chocolate, s, xf), sprinkles(colors, s, xf)}, func(x, y float64) float64 { return sdfAt(ShapeCircle, x, y, s) }
	}
	base := rgbF(t.color.RGB)
	shape := t.color.Shape
	outline := func(x, y float64) float64 { return sdfAt(shape, x, y, s) }
	switch t.special {
	case match3.SpecialLineH, match3.SpecialLineV:
		return []layer{body(shape, base, s, xf), stripes(shape, t.special == match3.SpecialLineV, s, xf)}, outline
	case match3.SpecialArea:
		in := s * 0.78
		return []layer{wrapper(shape, base, in, xf), body(shape, base, in, xf)}, func(x, y float64) float64 { return sdfAt(shape, x, y, in) - 0.2 }
	}
	return []layer{body(shape, base, s, xf)}, outline
}

// popState is a pop's frame at t from 0 to 1: a squash, a swell and a fade while sparkles fly out.
func popState(t float64) xform {
	xf := xform{scale: 0.92 + 0.6*(t-0.2), alpha: 1, bright: 0.5 * t}
	if t < 0.2 {
		xf.scale = 1 - 0.4*t
	}
	if t > 0.35 {
		xf.alpha = 1 - (t-0.35)/0.65
	}
	return xf
}

// hintPulse is how far into its pulse a hint's frame i of n is, 0 at the ends and 1 halfway.
func hintPulse(i, n int) float64 { return 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n)) }

// drawToken draws tok still.
func drawToken(size int, style Style, colors []Color, tok token) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ls, _ := tok.layers(colors, still)
	render(img, style, ls...)
	return img
}

// drawPop draws frame i of n of tok's pop.
func drawPop(size int, style Style, colors []Color, tok token, i, n int) *image.NRGBA {
	t := float64(i) / float64(max(1, n-1))
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	base := gold
	switch {
	case tok.special == match3.SpecialColor:
		base = rgb{0.95, 0.85, 0.95}
	case !tok.item:
		base = rgbF(tok.color.RGB)
	}
	ls, _ := tok.layers(colors, popState(t))
	render(img, style, append(ls, burst(base, t))...)
	return img
}

// drawHint draws frame i of n of tok's hint pulse.
func drawHint(size int, style Style, colors []Color, tok token, i, n int) *image.NRGBA {
	p := hintPulse(i, n)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ls, outline := tok.layers(colors, xform{scale: 1 + 0.07*p, alpha: 1, bright: 0.22 * p})
	render(img, style, append([]layer{halo(outline, p)}, ls...)...)
	return img
}
