package inputprompts

import (
	"image"
	"image/color"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/fontatlas"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/sfnt"
)

// SDF is the signed distance the glyphs are drawn with, exported for other 2D generators such as kiln cursor: a distance in units, negative inside, at a point in units from the drawing's top left corner, y down.
type SDF func(x, y float64) float64

// Circle is a disc of radius r centred on cx, cy.
func Circle(cx, cy, r float64) SDF { return SDF(circle(cx, cy, r)) }

// Ring is a circle's outline t units either side of radius r.
func Ring(cx, cy, r, t float64) SDF { return SDF(ring(cx, cy, r, t)) }

// Box is a rectangle centred on cx, cy with half sizes hw, hh and every corner rounded by r.
func Box(cx, cy, hw, hh, r float64) SDF { return SDF(box(cx, cy, hw, hh, rounded(r))) }

// Seg is a capsule of half width w around the segment from a to b.
func Seg(ax, ay, bx, by, w float64) SDF { return SDF(seg(ax, ay, bx, by, w)) }

// Poly is a closed simple polygon.
func Poly(pts ...[2]float64) SDF { return SDF(poly(pts...)) }

// Union is the shapes together.
func Union(fs ...SDF) SDF {
	return func(x, y float64) float64 {
		d := fs[0](x, y)
		for _, f := range fs[1:] {
			d = min(d, f(x, y))
		}
		return d
	}
}

// Stroke is f's outline t units either side of its edge.
func Stroke(f SDF, t float64) SDF { return SDF(stroke(sdf(f), t)) }

// Shape is a drawing in a style: Body is filled and outlined as a key cap is, and Marks are inked in the glyph colour on top of it, Dim marks faintly and beneath the others.
type Shape struct {
	Body  SDF
	Marks []SDF
	Dim   []SDF
}

// Paint draws sh in a style into a w x h image at s pixels per unit, the shape's unit origin at pixel ox, oy. fg inks the marks, bg fills the body and outline, when set, replaces the style's border colour, as Options does for the glyphs; the 3d style's base and shadow fall below the body, so leave room under it.
func Paint(w, h int, s, ox, oy float64, sh Shape, style string, fg, bg color.NRGBA, outline *color.NRGBA) *image.NRGBA {
	a := &art{cap: sdf(sh.Body)}
	for _, m := range sh.Dim {
		a.marks = append(a.marks, mark{sd: sdf(m), dim: true})
	}
	for _, m := range sh.Marks {
		a.marks = append(a.marks, mark{sd: sdf(m)})
	}
	return a.paint(w, h, s, ox, oy, newLook(style, fg, bg, outline, false), nil)
}

// goBold is the labels' default font, parsed once.
var goBold = sync.OnceValue(func() *sfnt.Font {
	f, err := fontatlas.ParseFont(gobold.TTF)
	if err != nil {
		panic("inputprompts: the embedded Go Bold font does not parse: " + err.Error())
	}
	return f
})

// Label rasterizes text in Go Bold at px pixels per em into a w x h coverage mask, its ink centred horizontally on cx and its capital letters centred vertically on cy, in pixels, as the glyphs' own labels are drawn, for other 2D generators such as kiln touchkit.
func Label(w, h int, px float64, text string, cx, cy float64) *image.Alpha {
	return textMask(w, h, newFace(goBold(), px), text, cx, cy)
}

// LabelWidth is the advance of text in Go Bold at px pixels per em, in pixels.
func LabelWidth(px float64, text string) float64 {
	return textWidth(newFace(goBold(), px), text)
}
