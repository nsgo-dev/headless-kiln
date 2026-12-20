package mergeart

import (
	"image"
	"math"
)

// Style is how items are drawn.
type Style string

const (
	// StyleFlat is antialiased vector art with soft shading and a gloss.
	StyleFlat Style = "flat"
	// StylePixel is hard-edged pixel art on a grid of a quarter of the cell's pixels, with an outline and banded shading, scaled up by whole pixels.
	StylePixel Style = "pixel"
)

// Styles are the styles -style takes.
var Styles = []Style{StyleFlat, StylePixel}

type rgb [3]float64

func (c rgb) mul(k float64) rgb { return rgb{c[0] * k, c[1] * k, c[2] * k} }

func mix(a, b rgb, t float64) rgb {
	return rgb{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

var (
	white = rgb{1, 1, 1}
	gold  = rgb{1, 0.8, 0.25}
	wood  = rgb{0.6, 0.4, 0.22}
)

// ctx is what a layer needs of the raster: aa, the width of an antialiased edge (near zero in pixel style, so edges are hard), and cell, the size of a pixel, both in normalized cell units.
type ctx struct {
	aa, cell float64
	pixel    bool
}

func (c ctx) fill(d float64) float64 { return clamp(0.5-d/c.aa, 0, 1) }

func (c ctx) line(w float64) float64 { return math.Max(w, c.cell*0.55) }

func (c ctx) band(v float64) float64 {
	if c.pixel {
		return math.Round(v*4) / 4
	}
	return v
}

// layer returns the colour and alpha of a point in normalized cell coordinates, -1 to 1 across, x right and y down.
type layer func(c ctx, x, y float64) (rgb, float64)

// dist is a signed distance, negative inside, in cell units.
type dist func(x, y float64) float64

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

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// scaled is d drawn at scale s around (cx, cy).
func scaled(d dist, s, cx, cy float64) dist {
	return func(x, y float64) float64 { return d((x-cx)/s, (y-cy)/s) * s }
}

// body draws a shaded solid of outline d in base, lit from the top left, with a dark edge and a gloss; (cx, cy) and s place the gloss.
func body(d dist, base rgb, s, cx, cy float64) layer {
	return func(c ctx, x, y float64) (rgb, float64) {
		dd := d(x, y)
		cov := c.fill(dd)
		if cov == 0 {
			return rgb{}, 0
		}
		u, v := (x-cx)/s, (y-cy)/s
		col := base.mul(c.band(1.12 - 0.3*(v+1)/2 - 0.1*(u+1)/2))
		rim := clamp((u+v)*1.2+0.3, 0, 1) * (1 - clamp(-dd/(0.16*s), 0, 1))
		if c.pixel {
			rim = math.Round(rim)
		}
		col = mix(col, base.mul(0.62), rim)
		col = mix(col, base.mul(0.3), c.fill(-(dd + c.line(0.045))))
		e := math.Hypot((u+0.28)/0.25, (v+0.36)/0.14) - 1
		col = mix(col, white, 0.65*c.fill(e*0.18*s)*c.fill(dd+0.1*s))
		return col, cov
	}
}

// ring draws a line of col along d's level set at depth in (negative, inside).
func ring(d dist, col rgb, depth, width float64) layer {
	return func(c ctx, x, y float64) (rgb, float64) {
		return col, c.fill(math.Abs(d(x, y)-depth) - c.line(width)/2)
	}
}

// halo draws a soft glow reaching out reach from d.
func halo(d dist, col rgb, reach, strength float64) layer {
	return func(c ctx, x, y float64) (rgb, float64) {
		a := strength * clamp(1-d(x, y)/reach, 0, 1)
		if c.pixel {
			a = math.Round(a*3) / 3
		}
		return col, a
	}
}

// sparkle draws a four-pointed glint of radius r at (cx, cy); in pixel style its centre snaps to a pixel and it is at least a pixel and a half across, so it never falls between pixels.
func sparkle(cx, cy, r float64) layer {
	return func(c ctx, x, y float64) (rgb, float64) {
		px, py, pr := cx, cy, r
		if c.pixel {
			px, py = (math.Floor((cx+1)/c.cell)+0.5)*c.cell-1, (math.Floor((cy+1)/c.cell)+0.5)*c.cell-1
			pr = math.Max(r, 1.6*c.cell)
		}
		u, v := math.Abs(x-px)/pr, math.Abs(y-py)/pr
		d := (math.Sqrt(u) + math.Sqrt(v) - 1) * pr * 0.5
		return mix(white, gold, 0.25), c.fill(d)
	}
}

// The distance functions below follow Inigo Quilez's catalogue of 2D distance functions, in y-down cell units; the polar ones are close enough for drawing.

func sdCircle(x, y, r float64) float64 { return math.Hypot(x, y) - r }

func sdRoundBox(x, y, hx, hy, r float64) float64 {
	qx, qy := math.Abs(x)-hx+r, math.Abs(y)-hy+r
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

func sdRhombus(x, y, bx, by float64) float64 {
	x, y = math.Abs(x), math.Abs(y)
	h := clamp(((bx-2*x)*bx-(by-2*y)*by)/(bx*bx+by*by), -1, 1)
	d := math.Hypot(x-0.5*bx*(1-h), y-0.5*by*(1+h))
	if x*by+y*bx-bx*by < 0 {
		return -d
	}
	return d
}

// sdPolar is a closed curve r = r0 + amp*cos(n*(θ+π/2)), one lobe pointing up.
func sdPolar(x, y, r0, amp float64, n int) float64 {
	th := math.Atan2(y, x)
	return (math.Hypot(x, y) - (r0 + amp*math.Cos(float64(n)*(th+math.Pi/2)))) * 0.8
}

// outline is the silhouette of a theme's tier t, in unit scale: each fits in about 0.85 of the half cell.
func (k shapeKind) outline(t int) dist {
	switch k {
	case shapeFlower:
		petals := min(3+t, 10)
		return func(x, y float64) float64 { return sdPolar(x, y, 0.66, 0.16, petals) }
	case shapeGem:
		return func(x, y float64) float64 {
			return math.Max(sdRhombus(x, y+0.08, 0.9, 0.92), -(y+0.42)) - 0.03
		}
	case shapeFlask:
		return func(x, y float64) float64 {
			return math.Min(sdCircle(x, y-0.18, 0.62), sdRoundBox(x, y+0.5, 0.2, 0.3, 0.06))
		}
	case shapeStar:
		return func(x, y float64) float64 { return sdPolar(x, y+0.04, 0.6, 0.28, 5) }
	}
	return func(x, y float64) float64 { return sdCircle(x, y, 0.8) }
}

// rampAt is the theme's colour at f from 0 (tier 1) to 1 (the top tier).
func (th Theme) rampAt(f float64) rgb {
	n := len(th.ramp) - 1
	i := min(int(f*float64(n)), n-1)
	return mix(th.ramp[i], th.ramp[i+1], f*float64(n)-float64(i))
}

// tierLayers draw tier t (from 1) of n of a theme centred at (cx, cy) at extra scale k: the icon grows with the tier, by larger steps at the bottom of the ladder, gains an inner ring from tier 2, companions behind it from tier 3, glints from tier 4 and a crown from tier 5, and the top tier glows.
func (th Theme) tierLayers(t, n int, k, cx, cy float64) []layer {
	f := float64(t-1) / float64(max(1, n-1))
	s := (0.44 + 0.42*math.Pow(f, 0.6)) * k
	col := th.rampAt(f)
	d := scaled(th.shape.outline(t), s, cx, cy)
	var ls []layer
	if t == n {
		ls = append(ls, halo(d, mix(col, white, 0.5), 0.14*k, 0.75))
	}
	if t >= 3 {
		cs := s * 0.6
		for i, dx := range []float64{-0.55, 0.55}[:min(t-2, 2)] {
			ox, oy := cx+dx*s, cy+0.3*s
			cd := scaled(th.shape.outline(t), cs, ox, oy)
			ls = append(ls, body(cd, col.mul(0.82+0.06*float64(i)), cs, ox, oy))
		}
	}
	ls = append(ls, body(d, col, s, cx, cy))
	if t >= 2 {
		ls = append(ls, ring(d, mix(col, white, 0.55), -0.2*s, 0.035*k))
	}
	for i := range min(max(t-3, 0), 4) {
		ang := -math.Pi/4 + float64(i)*math.Pi/2.4
		r := math.Min(s*0.9+0.06, 0.78) * k
		ls = append(ls, sparkle(cx+math.Cos(ang)*r, cy+math.Sin(ang)*r, (0.12+0.02*float64(i%2))*k))
	}
	if t >= 5 {
		top := math.Min(s*0.98, 0.72*k)
		cd := func(x, y float64) float64 { return sdPolar((x-cx)/k, (y-cy+top)/k, 0.17, 0.08, 5) * k }
		ls = append(ls, body(cd, gold, 0.25*k, cx, cy-top))
	}
	return ls
}

// drawTier draws tier t of n of theme th.
func drawTier(size int, style Style, th Theme, t, n int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	render(img, style, th.tierLayers(t, n, 1, 0, 0)...)
	return img
}

// drawGenerator draws level k of K of the generator of a theme's chain: a crate-like box showing the chain's first tier and an energy badge, larger and gold-trimmed at higher levels.
func drawGenerator(size int, style Style, th Theme, tiers, k, levels int) *image.NRGBA {
	g := float64(k-1) / float64(max(1, levels-1))
	s := 0.82 + 0.14*g
	boxCol := mix(wood, th.ramp[0].mul(0.6), 0.35)
	box := func(x, y float64) float64 { return sdRoundBox(x/s, (y-0.08)/s, 0.66, 0.56, 0.16) * s }
	lid := func(x, y float64) float64 { return sdRoundBox(x/s, (y+0.4)/s, 0.74, 0.14, 0.08) * s }
	ls := []layer{body(box, boxCol, s, 0, 0.08), body(lid, boxCol.mul(0.8), s, 0, -0.4)}
	trim := boxCol.mul(0.45)
	if k >= 2 {
		trim = gold
	}
	ls = append(ls, ring(box, trim, -0.06*s, 0.04+0.02*g))
	ls = append(ls, th.tierLayers(1, tiers, 0.56*s, 0, 0.14)...)
	badge := func(x, y float64) float64 { return sdCircle(x-0.6*s, y+0.6*s, 0.2*s) }
	bolt := func(x, y float64) float64 { return sdRhombus(x-0.6*s, y+0.6*s, 0.07*s, 0.14*s) }
	ls = append(ls, body(badge, gold, 0.2*s, 0.6*s, -0.6*s), body(bolt, rgb{0.55, 0.3, 0.05}, 0.1*s, 0.6*s, -0.6*s))
	for i := range k - 1 {
		ls = append(ls, sparkle(-0.62*s+float64(i)*0.2, -0.66*s, 0.1))
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	render(img, style, ls...)
	return img
}

// drawOrder draws an order board's card: parchment in a wooden frame with a ribbon and three slots for the requested items.
func drawOrder(size int, style Style) *image.NRGBA {
	card := func(x, y float64) float64 { return sdRoundBox(x, y, 0.9, 0.7, 0.12) }
	paper := rgb{0.97, 0.91, 0.75}
	ls := []layer{body(card, paper, 0.9, 0, 0), ring(card, wood, -0.05, 0.07)}
	ribbon := func(x, y float64) float64 { return sdRoundBox(x, y+0.5, 0.5, 0.12, 0.05) }
	ls = append(ls, body(ribbon, rgb{0.85, 0.25, 0.25}, 0.5, 0, -0.5))
	for _, sx := range []float64{-0.52, 0, 0.52} {
		slot := func(x, y float64) float64 { return sdCircle(x-sx, y-0.14, 0.2) }
		ls = append(ls, body(slot, paper.mul(0.82), 0.2, sx, 0.14), ring(slot, wood.mul(0.8), 0, 0.03))
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	render(img, style, ls...)
	return img
}

// drawCrate draws a wooden crate, as merge boards cover the cells they have not opened yet.
func drawCrate(size int, style Style) *image.NRGBA {
	box := func(x, y float64) float64 { return sdRoundBox(x, y, 0.8, 0.8, 0.06) }
	ls := []layer{body(box, wood, 0.8, 0, 0), ring(box, wood.mul(0.45), -0.1, 0.06)}
	brace := func(x, y float64) float64 {
		if math.Abs(x) > 0.66 || math.Abs(y) > 0.66 {
			return 1
		}
		return math.Min(math.Abs(x-y), math.Abs(x+y))/math.Sqrt2 - 0.07
	}
	ls = append(ls, body(brace, wood.mul(0.78), 0.8, 0, 0))
	for _, gy := range []float64{-0.24, 0.24} {
		ls = append(ls, ring(func(x, y float64) float64 { return math.Max(math.Abs(y-gy), math.Abs(x)-0.7) }, wood.mul(0.5), 0, 0.025))
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	render(img, style, ls...)
	return img
}
