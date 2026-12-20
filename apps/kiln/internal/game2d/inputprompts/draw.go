package inputprompts

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// sdf is a signed distance in units (one unit is the -size cell height), negative inside, at a point in units from the art's top left corner, y down.
type sdf func(x, y float64) float64

func circle(cx, cy, r float64) sdf {
	return func(x, y float64) float64 { return math.Hypot(x-cx, y-cy) - r }
}

func ring(cx, cy, r, t float64) sdf { return stroke(circle(cx, cy, r), t) }

// box is a rectangle centred on cx, cy with half sizes hw, hh and corner radii top left, top right, bottom right and bottom left.
func box(cx, cy, hw, hh float64, r [4]float64) sdf {
	return func(x, y float64) float64 {
		px, py := x-cx, y-cy
		rr := r[0]
		switch {
		case px >= 0 && py < 0:
			rr = r[1]
		case px >= 0:
			rr = r[2]
		case py >= 0:
			rr = r[3]
		}
		rr = min(rr, hw, hh)
		qx := math.Abs(px) - hw + rr
		qy := math.Abs(py) - hh + rr
		return min(max(qx, qy), 0) + math.Hypot(max(qx, 0), max(qy, 0)) - rr
	}
}

func rounded(r float64) [4]float64 { return [4]float64{r, r, r, r} }

// seg is a capsule of half width w around the segment from a to b.
func seg(ax, ay, bx, by, w float64) sdf {
	return func(x, y float64) float64 {
		px, py := x-ax, y-ay
		vx, vy := bx-ax, by-ay
		h := min(max((px*vx+py*vy)/(vx*vx+vy*vy), 0), 1)
		return math.Hypot(px-vx*h, py-vy*h) - w
	}
}

// poly is a closed polygon, exact for any simple polygon.
func poly(pts ...[2]float64) sdf {
	return func(x, y float64) float64 {
		d := math.Inf(1)
		s := 1.0
		for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
			ex, ey := pts[j][0]-pts[i][0], pts[j][1]-pts[i][1]
			wx, wy := x-pts[i][0], y-pts[i][1]
			h := min(max((wx*ex+wy*ey)/(ex*ex+ey*ey), 0), 1)
			bx, by := wx-ex*h, wy-ey*h
			d = min(d, bx*bx+by*by)
			c1, c2, c3 := y >= pts[i][1], y < pts[j][1], ex*wy > ey*wx
			if (c1 && c2 && c3) || (!c1 && !c2 && !c3) {
				s = -s
			}
		}
		return s * math.Sqrt(d)
	}
}

func union(fs ...sdf) sdf {
	return func(x, y float64) float64 {
		d := math.Inf(1)
		for _, f := range fs {
			d = min(d, f(x, y))
		}
		return d
	}
}

func stroke(f sdf, t float64) sdf {
	return func(x, y float64) float64 { return math.Abs(f(x, y)) - t }
}

// Directions turn a shape drawn pointing up clockwise by quarter turns.
const (
	up = iota
	right
	down
	left
)

// turned turns f, drawn about cx, cy pointing up, to point in dir.
func turned(f sdf, cx, cy float64, dir int) sdf {
	return func(x, y float64) float64 {
		px, py := x-cx, y-cy
		for range dir {
			px, py = py, -px
		}
		return f(cx+px, cy+py)
	}
}

// tri is a triangle of half size k centred on cx, cy pointing in dir.
func tri(cx, cy, k float64, dir int) sdf {
	return turned(poly([2]float64{cx, cy - k}, [2]float64{cx + k, cy + 0.75*k}, [2]float64{cx - k, cy + 0.75*k}), cx, cy, dir)
}

// arrow is an arrow of half length k centred on cx, cy pointing in dir.
func arrow(cx, cy, k float64, dir int) sdf {
	head := poly([2]float64{cx, cy - k}, [2]float64{cx + 0.8*k, cy - 0.05*k}, [2]float64{cx - 0.8*k, cy - 0.05*k})
	stem := box(cx, cy+0.45*k, 0.28*k, 0.55*k, rounded(0.06*k))
	return turned(union(head, stem), cx, cy, dir)
}

// rgba is a straight-alpha colour, each channel from 0 to 1.
type rgba struct{ r, g, b, a float64 }

func fromNRGBA(c color.NRGBA) rgba {
	return rgba{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255, float64(c.A) / 255}
}

func (c rgba) mix(o rgba, t float64) rgba {
	return rgba{c.r + (o.r-c.r)*t, c.g + (o.g-c.g)*t, c.b + (o.b-c.b)*t, c.a}
}

func (c rgba) lighten(t float64) rgba { return c.mix(rgba{1, 1, 1, 1}, t) }
func (c rgba) darken(t float64) rgba  { return c.mix(rgba{0, 0, 0, 1}, t) }

// premul accumulates layers composited over each other, premultiplied.
type premul struct{ r, g, b, a float64 }

func (p *premul) over(c rgba, cov float64) {
	a := c.a * clamp01(cov)
	if a <= 0 {
		return
	}
	p.r = c.r*a + p.r*(1-a)
	p.g = c.g*a + p.g*(1-a)
	p.b = c.b*a + p.b*(1-a)
	p.a = a + p.a*(1-a)
}

func clamp01(v float64) float64 { return min(max(v, 0), 1) }

func smoothstep(e0, e1, x float64) float64 {
	t := clamp01((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

// cov is the coverage of a pixel px units wide whose centre is d units outside a shape.
func cov(d, px float64) float64 { return clamp01(0.5 - d/px) }

// band is the coverage of the region from a to b units inside a shape.
func band(d, a, b, px float64) float64 { return max(0, cov(d+a, px)-cov(d+b, px)) }

func to8(v float64) uint8 { return uint8(math.Round(clamp01(v) * 255)) }

// Style geometry, in units.
const (
	margin      = 0.06 // empty room around the art for antialiasing and the outline
	depth       = 0.09 // how far a 3d cap stands above its base
	shadowDrop  = 0.04 // how far below the base a 3d shadow falls
	shadowBlur  = 0.05
	bevelWidth  = 0.07
	pressedDrop = 0.025 // how far a flat or outline glyph moves down when pressed
)

// look is a style resolved to colours.
type look struct {
	style            string
	fg, bg, line     rgba
	lineWidth        float64
	pressed          bool
	shadow, baseFill rgba
}

func newLook(style string, fg, bg color.NRGBA, outline *color.NRGBA, pressed bool) look {
	l := look{style: style, fg: fromNRGBA(fg), bg: fromNRGBA(bg), pressed: pressed}
	switch style {
	case StyleOutline:
		l.line, l.lineWidth = l.fg, 0.055
	case Style3D:
		l.line, l.lineWidth = l.bg.darken(0.55), 0.03
	default:
		l.line, l.lineWidth = l.bg.darken(0.35), 0.03
	}
	if outline != nil {
		l.line = fromNRGBA(*outline)
	}
	l.shadow = rgba{0, 0, 0, 0.4}
	l.baseFill = l.bg.darken(0.4)
	return l
}

// extra is how far a style reaches below the art, in units.
func (l look) extra() float64 {
	if l.style == Style3D {
		return depth + shadowDrop + shadowBlur
	}
	return 0
}

// textMark is a label drawn in the font, em units high, centred on cx, cy.
type textMark struct {
	text   string
	em     float64
	cx, cy float64
}

// mark is a shape drawn in the glyph colour; a dim mark is drawn faintly, as an inactive part.
type mark struct {
	sd  sdf
	dim bool
}

// art is a sprite's drawing: a cap of w x h units and the marks on it.
type art struct {
	w, h  float64
	cap   sdf
	marks []mark
	texts []textMark
}

// pixelSize is the sprite's size in pixels at s pixels per unit.
func (a *art) pixelSize(s float64, l look) (int, int) {
	m := int(math.Ceil(margin * s))
	return int(math.Ceil(a.w*s)) + 2*m, int(math.Ceil((a.h+l.extra())*s)) + 2*m
}

// render draws the art in the look at s pixels per unit, the font faces coming from face.
func (a *art) render(s float64, l look, face func(px float64) font.Face) *image.NRGBA {
	w, h := a.pixelSize(s, l)
	// The art sits centred across the sprite, whose width is rounded up to whole pixels.
	return a.paint(w, h, s, (float64(w)-a.w*s)/2, math.Ceil(margin*s), l, face)
}

// paint draws the art in the look into a w x h image at s pixels per unit, the art's top left corner at pixel ox, m.
func (a *art) paint(w, h int, s, ox, m float64, l look, face func(px float64) font.Face) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	px := 1 / s

	drop := 0.0 // how far the cap face and its marks move down
	if l.pressed {
		drop = pressedDrop
		if l.style == Style3D {
			drop = depth
		}
	}
	fill, ink := l.bg, l.fg
	switch {
	case l.style == StyleOutline && l.pressed:
		fill, ink = l.line, l.bg
	case l.style == StyleOutline:
		fill = rgba{}
	case l.pressed:
		fill = l.bg.darken(0.2)
	}
	dimInk := ink
	dimInk.a *= 0.35

	masks := make([]*image.Alpha, len(a.texts))
	for i, t := range a.texts {
		masks[i] = textMask(w, h, face(t.em*s), t.text, ox+t.cx*s, m+(t.cy+drop)*s)
	}

	for j := range h {
		for i := range w {
			x := (float64(i) + 0.5 - ox) / s
			y := (float64(j) + 0.5 - m) / s
			var p premul
			if l.style == Style3D {
				d := a.cap(x, y-depth-shadowDrop)
				p.over(l.shadow, 1-smoothstep(-shadowBlur, shadowBlur, d))
				if !l.pressed {
					d := a.cap(x, y-depth)
					p.over(l.baseFill, cov(d, px))
					p.over(l.line, band(d, 0, l.lineWidth, px))
				}
			}
			yf := y - drop
			d := a.cap(x, yf)
			p.over(fill, cov(d, px))
			if l.style == Style3D && d < 0 && d > -bevelWidth-px {
				const e = 1.0 / 256
				ny := a.cap(x, yf+e) - a.cap(x, yf-e)
				nx := a.cap(x+e, yf) - a.cap(x-e, yf)
				if n := math.Hypot(nx, ny); n > 0 {
					ny /= n
				}
				edge := cov(d, px) * (1 - smoothstep(0, bevelWidth, -d))
				if ny < 0 {
					p.over(rgba{1, 1, 1, 1}, edge*0.35*-ny)
				} else {
					p.over(rgba{0, 0, 0, 1}, edge*0.25*ny)
				}
			}
			p.over(l.line, band(d, 0, l.lineWidth, px))
			for _, mk := range a.marks {
				c := ink
				if mk.dim {
					c = dimInk
				}
				p.over(c, cov(mk.sd(x, yf), px))
			}
			for _, mask := range masks {
				if v := mask.Pix[mask.PixOffset(i, j)]; v > 0 {
					p.over(ink, float64(v)/255)
				}
			}
			if p.a <= 0 {
				continue
			}
			o := img.PixOffset(i, j)
			al := clamp01(p.a)
			img.Pix[o] = to8(p.r / al)
			img.Pix[o+1] = to8(p.g / al)
			img.Pix[o+2] = to8(p.b / al)
			img.Pix[o+3] = to8(al)
		}
	}
	return img
}

// textMask rasterizes text with its ink centred horizontally on cx and its capital letters centred vertically on cy, in pixels.
func textMask(w, h int, f font.Face, text string, cx, cy float64) *image.Alpha {
	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	b, _ := font.BoundString(f, text)
	capH := float64(f.Metrics().CapHeight) / 64
	if capH <= 0 {
		capH = float64(f.Metrics().Ascent) / 64 * 0.7
	}
	dx := cx - float64(b.Min.X+b.Max.X)/128
	dy := cy + capH/2
	d := font.Drawer{Dst: mask, Src: image.Opaque, Face: f, Dot: fixed.Point26_6{X: fixed.Int26_6(math.Round(dx * 64)), Y: fixed.Int26_6(math.Round(dy * 64))}}
	d.DrawString(text)
	return mask
}

// textWidth is the advance of text at px pixels per em, in pixels.
func textWidth(f font.Face, text string) float64 { return float64(font.MeasureString(f, text)) / 64 }

// newFace makes a face of the font at px pixels per em; opentype faces are not safe for concurrent use, so each sprite makes its own.
func newFace(f *opentype.Font, px float64) font.Face {
	// NewFace never returns an error in golang.org/x/image v0.49.0.
	face, _ := opentype.NewFace(f, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingNone})
	return face
}
