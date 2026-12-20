package abilityart

import (
	"image"
	"image/color"
	"math"
)

// Element is a colour scheme: the backdrop colour of the icon's frame, the glyph's ink and the darker accent inside it.
type Element struct {
	ID     string
	BG     color.RGBA
	Ink    color.RGBA
	Accent color.RGBA
}

// ElementPhysical is the element of an entry without one.
const ElementPhysical = "physical"

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{R: r, G: g, B: b, A: 255} }

// Elements are the built-in colour schemes, in the order kiln abilityicons lists them.
var Elements = []Element{
	{ElementPhysical, rgb(104, 112, 126), rgb(242, 244, 248), rgb(120, 128, 142)},
	{"fire", rgb(196, 62, 20), rgb(255, 214, 112), rgb(232, 96, 28)},
	{"frost", rgb(30, 110, 172), rgb(222, 246, 255), rgb(110, 190, 240)},
	{"lightning", rgb(78, 64, 186), rgb(255, 242, 110), rgb(240, 170, 40)},
	{"nature", rgb(36, 128, 64), rgb(214, 255, 196), rgb(96, 196, 96)},
	{"poison", rgb(128, 156, 16), rgb(236, 255, 150), rgb(150, 70, 170)},
	{"holy", rgb(204, 160, 36), rgb(255, 252, 226), rgb(255, 214, 96)},
	{"arcane", rgb(170, 46, 150), rgb(255, 206, 250), rgb(210, 110, 230)},
	{"shadow", rgb(50, 34, 74), rgb(204, 176, 255), rgb(110, 70, 170)},
}

// ElementIDs lists the elements' IDs.
func ElementIDs() []string {
	ids := make([]string, len(Elements))
	for i, e := range Elements {
		ids[i] = e.ID
	}
	return ids
}

func elementOf(id string) (Element, bool) {
	for _, e := range Elements {
		if e.ID == id {
			return e, true
		}
	}
	return Element{}, false
}

// Glyphs are the built-in pictures an icon shows.
var Glyphs = []string{"sword", "shield", "flame", "frost", "bolt", "heal", "poison", "haste", "slow", "stun", "shield-break"}

// glyphSDF is a glyph in a unit square from -1 to 1, y down: the signed distance to its ink, and to its accent drawn over the ink (positive everywhere for a glyph without one).
type glyphSDF func(x, y float64) (ink, accent float64)

var glyphs = map[string]glyphSDF{
	"sword":        sword,
	"shield":       shield,
	"flame":        flame,
	"frost":        frost,
	"bolt":         bolt,
	"heal":         heal,
	"poison":       poison,
	"haste":        haste,
	"slow":         slow,
	"stun":         stun,
	"shield-break": shieldBreak,
}

// drawGlyph rasterises glyph in el's ink and accent on a transparent square of edge pixels, the unit square filling it.
func drawGlyph(glyph string, el Element, edge int) *image.RGBA {
	g := glyphs[glyph]
	img := image.NewRGBA(image.Rect(0, 0, edge, edge))
	k := float64(edge) / 2
	for y := range edge {
		for x := range edge {
			ux, uy := (float64(x)+0.5)/k-1, (float64(y)+0.5)/k-1
			ink, acc := g(ux, uy)
			a := clamp01(0.5 - ink*k)
			if a <= 0 {
				continue
			}
			// The ink lightens towards the top, as if lit from above.
			shade := 0.86 + 0.14*clamp01(0.5-uy*0.5)
			c := [3]float64{float64(el.Ink.R) * shade, float64(el.Ink.G) * shade, float64(el.Ink.B) * shade}
			if m := clamp01(0.5 - acc*k); m > 0 {
				for i, v := range [3]uint8{el.Accent.R, el.Accent.G, el.Accent.B} {
					c[i] += (float64(v) - c[i]) * m
				}
			}
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = u8(c[0]*a), u8(c[1]*a), u8(c[2]*a), u8(255*a)
		}
	}
	return img
}

const none = math.MaxFloat64

func sword(x, y float64) (float64, float64) {
	// The sword points to the upper right: turn the point back 45 degrees onto an upright sword.
	c, s := math.Sqrt2/2, math.Sqrt2/2
	x, y = c*x+s*y, -s*x+c*y
	y *= 1.12
	blade := sdPoly(x, y, [][2]float64{{0, -1.02}, {0.15, -0.8}, {0.15, 0.36}, {-0.15, 0.36}, {-0.15, -0.8}})
	guard := sdBox(x, y-0.44, 0.44, 0.075, 0.05)
	grip := sdBox(x, y-0.66, 0.075, 0.2, 0.02)
	pommel := math.Hypot(x, y-0.9) - 0.12
	fuller := sdBox(x, y+0.25, 0.035, 0.52, 0.02)
	return math.Min(math.Min(blade, guard), math.Min(grip, pommel)), fuller
}

var shieldPts = func() [][2]float64 {
	pts := [][2]float64{{-0.78, -0.82}, {-0.4, -0.9}, {0, -0.8}, {0.4, -0.9}, {0.78, -0.82}}
	// Each side is a quadratic curve from the top corner, bulging out, to the bottom point.
	side := func(sx float64) [][2]float64 {
		var out [][2]float64
		for i := 1; i <= 10; i++ {
			t := float64(i) / 10
			p0, p1, p2 := [2]float64{0.78 * sx, -0.82}, [2]float64{0.82 * sx, 0.4}, [2]float64{0, 0.98}
			u := 1 - t
			out = append(out, [2]float64{u*u*p0[0] + 2*u*t*p1[0] + t*t*p2[0], u*u*p0[1] + 2*u*t*p1[1] + t*t*p2[1]})
		}
		return out
	}
	pts = append(pts, side(1)...)
	left := side(-1)
	for i := len(left) - 2; i >= 0; i-- {
		pts = append(pts, left[i])
	}
	return pts
}()

func shieldInk(x, y float64) float64 { return sdPoly(x, y, shieldPts) }

func shield(x, y float64) (float64, float64) {
	d := shieldInk(x, y)
	// The accent is an inset field, its rim the ink colour.
	return d, d + 0.17
}

func shieldBreak(x, y float64) (float64, float64) {
	crack := [][2]float64{{0.06, -1}, {-0.14, -0.42}, {0.14, -0.06}, {-0.1, 0.36}, {0.08, 1}}
	dc := none
	for i := range len(crack) - 1 {
		dc = math.Min(dc, sdSeg(x, y, crack[i], crack[i+1]))
	}
	// The two halves move apart along the crack.
	sx := -0.07
	if x > crackX(y, crack) {
		sx = 0.07
	}
	d := shieldInk(x-sx, y)
	return math.Max(d, -(dc - 0.06)), math.Max(d+0.17, -(dc - 0.06))
}

// crackX is the crack's x at height y.
func crackX(y float64, crack [][2]float64) float64 {
	for i := range len(crack) - 1 {
		a, b := crack[i], crack[i+1]
		if y >= a[1] && y <= b[1] {
			return a[0] + (b[0]-a[0])*(y-a[1])/(b[1]-a[1])
		}
	}
	return 0
}

func flame(x, y float64) (float64, float64) {
	outer := smin(math.Hypot(x, y-0.36)-0.56, sdPoly(x, y, [][2]float64{{-0.5, 0.26}, {0.12, -1}, {0.52, 0.2}}), 0.28)
	tongue := sdPoly(x, y, [][2]float64{{-0.72, 0.42}, {-0.62, -0.42}, {-0.3, 0.1}})
	inner := smin(math.Hypot(x, y-0.52)-0.3, sdPoly(x, y, [][2]float64{{-0.26, 0.44}, {0.02, -0.24}, {0.3, 0.44}}), 0.16)
	return smin(outer, tongue, 0.12), inner
}

func frost(x, y float64) (float64, float64) {
	r, a := math.Hypot(x, y), math.Atan2(y, x)
	// Fold every arm onto the first half of one 60-degree sector.
	a = math.Mod(a+2*math.Pi, math.Pi/3)
	if a > math.Pi/6 {
		a = math.Pi/3 - a
	}
	px, py := r*math.Cos(a), r*math.Sin(a)
	arm := sdSeg(px, py, [2]float64{0, 0}, [2]float64{0.9, 0}) - 0.085
	branch := sdSeg(px, py, [2]float64{0.46, 0}, [2]float64{0.7, 0.24}) - 0.07
	hub := sdHexagon(x, y, 0.22)
	return math.Min(math.Min(arm, branch), hub), sdHexagon(x, y, 0.1)
}

func bolt(x, y float64) (float64, float64) {
	d := sdPoly(x, y, [][2]float64{{0.02, -1}, {0.56, -1}, {0.16, -0.22}, {0.56, -0.22}, {-0.36, 1}, {-0.06, 0.12}, {-0.48, 0.12}})
	return d, d + 0.14
}

func heal(x, y float64) (float64, float64) {
	d := math.Min(sdBox(x, y, 0.27, 0.82, 0.1), sdBox(x, y, 0.82, 0.27, 0.1))
	return d, math.Min(sdBox(x, y, 0.1, 0.62, 0.04), sdBox(x, y, 0.62, 0.1, 0.04))
}

func poison(x, y float64) (float64, float64) {
	drop := smin(math.Hypot(x+0.1, y-0.34)-0.58, sdPoly(x, y, [][2]float64{{-0.6, 0.2}, {-0.1, -0.98}, {0.4, 0.2}}), 0.2)
	bubbles := math.Min(math.Hypot(x-0.62, y+0.5)-0.15, math.Hypot(x-0.4, y+0.86)-0.09)
	holes := math.Min(math.Hypot(x+0.3, y-0.24)-0.14, math.Hypot(x-0.06, y-0.52)-0.1)
	return math.Min(math.Max(drop, -holes), bubbles), drop + 0.2
}

func haste(x, y float64) (float64, float64) {
	chevron := func(ox float64) float64 {
		return math.Min(sdSeg(x-ox, y, [2]float64{-0.3, -0.66}, [2]float64{0.22, 0}), sdSeg(x-ox, y, [2]float64{0.22, 0}, [2]float64{-0.3, 0.66})) - 0.15
	}
	lines := math.Min(sdSeg(x, y, [2]float64{-0.95, -0.36}, [2]float64{-0.62, -0.36}), sdSeg(x, y, [2]float64{-0.95, 0.36}, [2]float64{-0.62, 0.36})) - 0.06
	return math.Min(math.Min(chevron(0.08), chevron(0.62)), lines), none
}

func slow(x, y float64) (float64, float64) {
	bars := math.Min(sdBox(x, y+0.86, 0.62, 0.09, 0.04), sdBox(x, y-0.86, 0.62, 0.09, 0.04))
	glass := sdPoly(x, y, [][2]float64{{-0.48, -0.78}, {0.48, -0.78}, {0.1, 0}, {0.48, 0.78}, {-0.48, 0.78}, {-0.1, 0}})
	sand := math.Min(sdPoly(x, y, [][2]float64{{-0.34, 0.7}, {0.34, 0.7}, {0, 0.32}}), sdPoly(x, y, [][2]float64{{-0.24, -0.46}, {0.24, -0.46}, {0, -0.16}}))
	return math.Min(bars, glass), sand
}

func stun(x, y float64) (float64, float64) {
	const ea, eb = 0.86, 0.3
	ring := math.Abs((math.Hypot(x/ea, (y-0.18)/eb)-1)*eb) - 0.055
	star := func(cx, cy, r float64) float64 { return sdStar5(x-cx, -(y - cy), r, 0.45) }
	stars := math.Min(math.Min(star(0, -0.32, 0.5), star(-0.8, 0.22, 0.26)), star(0.66, 0.4, 0.24))
	return math.Min(ring, stars), none
}

func sdBox(x, y, hx, hy, r float64) float64 {
	qx, qy := math.Abs(x)-hx+r, math.Abs(y)-hy+r
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

func sdSeg(x, y float64, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	t := clamp01(((x-a[0])*dx + (y-a[1])*dy) / (dx*dx + dy*dy))
	return math.Hypot(x-(a[0]+t*dx), y-(a[1]+t*dy))
}

// sdPoly is Inigo Quilez's signed distance to a simple polygon.
func sdPoly(x, y float64, v [][2]float64) float64 {
	d := (x-v[0][0])*(x-v[0][0]) + (y-v[0][1])*(y-v[0][1])
	s := 1.0
	for i, j := 0, len(v)-1; i < len(v); j, i = i, i+1 {
		ex, ey := v[j][0]-v[i][0], v[j][1]-v[i][1]
		wx, wy := x-v[i][0], y-v[i][1]
		t := clamp01((wx*ex + wy*ey) / (ex*ex + ey*ey))
		bx, by := wx-ex*t, wy-ey*t
		d = math.Min(d, bx*bx+by*by)
		c1, c2, c3 := y >= v[i][1], y < v[j][1], ex*wy > ey*wx
		if c1 && c2 && c3 || !c1 && !c2 && !c3 {
			s = -s
		}
	}
	return s * math.Sqrt(d)
}

// sdHexagon is a hexagon of inradius r with flat top and bottom.
func sdHexagon(x, y, r float64) float64 {
	const kx, ky, kz = -0.866025404, 0.5, 0.577350269
	x, y = math.Abs(x), math.Abs(y)
	d := 2 * math.Min(kx*x+ky*y, 0)
	x, y = x-d*kx, y-d*ky
	x -= math.Max(-kz*r, math.Min(kz*r, x))
	y -= r
	return math.Copysign(math.Hypot(x, y), y)
}

// sdStar5 is Inigo Quilez's five-pointed star of outer radius r and inner ratio rf, a point up in y-up coordinates.
func sdStar5(x, y, r, rf float64) float64 {
	const k1x, k1y = 0.809016994375, -0.587785252292
	const k2x, k2y = -k1x, k1y
	x = math.Abs(x)
	d := 2 * math.Max(k1x*x+k1y*y, 0)
	x, y = x-d*k1x, y-d*k1y
	d = 2 * math.Max(k2x*x+k2y*y, 0)
	x, y = x-d*k2x, y-d*k2y
	x = math.Abs(x)
	y -= r
	bax, bay := rf*-k1y, rf*k1x-1
	h := math.Max(0, math.Min(r, (x*bax+y*bay)/(bax*bax+bay*bay)))
	return math.Hypot(x-bax*h, y-bay*h) * math.Copysign(1, y*bax-x*bay)
}

// smin is a polynomial smooth minimum blending over k.
func smin(a, b, k float64) float64 {
	h := clamp01(0.5 + 0.5*(b-a)/k)
	return b + (a-b)*h - k*h*(1-h)
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func u8(v float64) uint8 {
	v = math.Round(v)
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}
