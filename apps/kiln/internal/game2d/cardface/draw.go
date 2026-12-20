package cardface

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
)

// frect is a rectangle in canvas pixels, y down.
type frect struct{ x0, y0, x1, y1 float64 }

func (r frect) inset(d float64) frect { return frect{r.x0 + d, r.y0 + d, r.x1 - d, r.y1 - d} }
func (r frect) w() float64            { return r.x1 - r.x0 }
func (r frect) h() float64            { return r.y1 - r.y0 }

// pixels is r rounded to whole pixels.
func (r frect) pixels() image.Rectangle {
	return image.Rect(int(math.Round(r.x0)), int(math.Round(r.y0)), int(math.Round(r.x1)), int(math.Round(r.y1)))
}

// scaled is the layout rectangle [x, y, w, h] at scale s.
func scaled(r [4]int, s float64) frect {
	return frect{float64(r[0]) * s, float64(r[1]) * s, float64(r[0]+r[2]) * s, float64(r[1]+r[3]) * s}
}

type pt struct{ x, y float64 }

// outline is the closed polygon of shape over r; round corners have radius rad. reverse winds it the other way, so it cuts a hole in a shape wound forwards.
func outline(shape string, r frect, rad float64, reverse bool) []pt {
	var ps []pt
	switch shape {
	case ShapeCircle:
		rx, ry := r.w()/2, r.h()/2
		cx, cy := r.x0+rx, r.y0+ry
		n := min(256, max(32, int(math.Ceil(math.Pi*(rx+ry)/3))))
		for i := range n {
			a := 2 * math.Pi * float64(i) / float64(n)
			ps = append(ps, pt{cx + rx*math.Cos(a), cy + ry*math.Sin(a)})
		}
	default:
		if shape == ShapeRect {
			rad = 0
		}
		rad = min(rad, r.w()/2, r.h()/2)
		if rad <= 0 {
			ps = []pt{{r.x0, r.y0}, {r.x1, r.y0}, {r.x1, r.y1}, {r.x0, r.y1}}
			break
		}
		n := min(32, max(4, int(math.Ceil(rad/2))))
		corners := []struct {
			cx, cy, a0 float64
		}{{r.x0 + rad, r.y0 + rad, math.Pi}, {r.x1 - rad, r.y0 + rad, 1.5 * math.Pi}, {r.x1 - rad, r.y1 - rad, 0}, {r.x0 + rad, r.y1 - rad, 0.5 * math.Pi}}
		for _, c := range corners {
			for i := 0; i <= n; i++ {
				a := c.a0 + 0.5*math.Pi*float64(i)/float64(n)
				ps = append(ps, pt{c.cx + rad*math.Cos(a), c.cy + rad*math.Sin(a)})
			}
		}
	}
	if reverse {
		for i, j := 0, len(ps)-1; i < j; i, j = i+1, j-1 {
			ps[i], ps[j] = ps[j], ps[i]
		}
	}
	return ps
}

// mask rasterizes closed polygons into an alpha mask the size of the canvas; a polygon wound against the first cuts a hole in it.
func mask(w, h int, polys ...[]pt) *image.Alpha {
	r := vector.NewRasterizer(w, h)
	for _, p := range polys {
		if len(p) < 3 {
			continue
		}
		r.MoveTo(float32(p[0].x), float32(p[0].y))
		for _, q := range p[1:] {
			r.LineTo(float32(q.x), float32(q.y))
		}
		r.ClosePath()
	}
	m := image.NewAlpha(image.Rect(0, 0, w, h))
	r.DrawOp = draw.Src
	r.Draw(m, m.Bounds(), image.Opaque, image.Point{})
	return m
}

// fill paints shape over r in col.
func fill(dst *image.NRGBA, shape string, r frect, rad float64, col color.NRGBA) {
	b := dst.Bounds()
	localize.Paint(dst, mask(b.Dx(), b.Dy(), outline(shape, r, rad, false)), image.Point{}, col)
}

// stroke paints a ring of width w just inside shape's outline over r in col.
func stroke(dst *image.NRGBA, shape string, r frect, rad, w float64, col color.NRGBA) {
	b := dst.Bounds()
	localize.Paint(dst, mask(b.Dx(), b.Dy(), outline(shape, r, rad, false), outline(shape, r.inset(w), max(0, rad-w), true)), image.Point{}, col)
}

// placeImage draws src into r of dst: cover scales it to fill r and crops the overflow evenly, contain scales it to fit inside r and centres it.
func placeImage(dst *image.NRGBA, r image.Rectangle, src image.Image, fit string) {
	sb := src.Bounds()
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	rw, rh := float64(r.Dx()), float64(r.Dy())
	if sw == 0 || sh == 0 || rw == 0 || rh == 0 {
		return
	}
	if fit == FitContain {
		s := min(rw/sw, rh/sh)
		w, h := max(1, int(math.Round(sw*s))), max(1, int(math.Round(sh*s)))
		x, y := r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2
		xdraw.CatmullRom.Scale(dst, image.Rect(x, y, x+w, y+h), src, sb, xdraw.Over, nil)
		return
	}
	s := max(rw/sw, rh/sh)
	cw, ch := min(sb.Dx(), max(1, int(math.Round(rw/s)))), min(sb.Dy(), max(1, int(math.Round(rh/s))))
	x, y := sb.Min.X+(sb.Dx()-cw)/2, sb.Min.Y+(sb.Dy()-ch)/2
	xdraw.CatmullRom.Scale(dst, r, src, image.Rect(x, y, x+cw, y+ch), xdraw.Over, nil)
}

// placeholder marks an art rectangle that has no art with a cross, so a missing picture shows on the card.
func placeholder(dst *image.NRGBA, r frect, col color.NRGBA, w float64) {
	b := dst.Bounds()
	line := func(a, c pt) []pt {
		dx, dy := c.x-a.x, c.y-a.y
		l := math.Hypot(dx, dy)
		nx, ny := -dy/l*w/2, dx/l*w/2
		return []pt{{a.x + nx, a.y + ny}, {c.x + nx, c.y + ny}, {c.x - nx, c.y - ny}, {a.x - nx, a.y - ny}}
	}
	localize.Paint(dst, mask(b.Dx(), b.Dy(), line(pt{r.x0, r.y0}, pt{r.x1, r.y1})), image.Point{}, col)
	localize.Paint(dst, mask(b.Dx(), b.Dy(), line(pt{r.x1, r.y0}, pt{r.x0, r.y1})), image.Point{}, col)
}

// diamond is a rhombus inscribed in r.
func diamond(r frect) []pt {
	cx, cy := (r.x0+r.x1)/2, (r.y0+r.y1)/2
	return []pt{{cx, r.y0}, {r.x1, cy}, {cx, r.y1}, {r.x0, cy}}
}

// shade multiplies col's colour by f, keeping its alpha: below 1 darkens, above 1 lightens toward white.
func shade(col color.NRGBA, f float64) color.NRGBA {
	ch := func(v uint8) uint8 {
		x := float64(v) * f
		if f > 1 {
			x = float64(v) + (255-float64(v))*(f-1)
		}
		return uint8(math.Round(max(0, min(255, x))))
	}
	return color.NRGBA{ch(col.R), ch(col.G), ch(col.B), col.A}
}

// bleed extends img by b pixels on every side, repeating its edge pixels, as a printer's bleed takes them.
func bleed(img *image.NRGBA, b int) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w+2*b, h+2*b))
	for y := range h + 2*b {
		sy := min(h-1, max(0, y-b))
		for x := range w + 2*b {
			sx := min(w-1, max(0, x-b))
			copy(out.Pix[out.PixOffset(x, y):][:4], img.Pix[img.PixOffset(sx, sy):][:4])
		}
	}
	return out
}
