package localize

import (
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// Coverage rasterizes the glyphs of fit into an alpha mask the size of its box, offset by (dx, dy) pixels, with nonzero winding so overlapping glyphs merge.
func Coverage(c *Chain, fit Fit, w, h int, dx, dy float64) *image.Alpha {
	r := vector.NewRasterizer(w, h)
	for _, g := range fit.Glyphs {
		ft := c.Fonts[g.Font]
		segs, err := ft.f.LoadGlyph(&c.buf, sfnt.GlyphIndex(g.Index), fixed.Int26_6(ft.f.UnitsPerEm()), nil)
		if err != nil {
			continue
		}
		s := fit.Size / ft.upem
		pt := func(p fixed.Point26_6) (float32, float32) {
			return float32(g.X + dx + float64(p.X)*s), float32(g.Y + dy + float64(p.Y)*s)
		}
		open := false
		for _, seg := range segs {
			switch seg.Op {
			case sfnt.SegmentOpMoveTo:
				if open {
					r.ClosePath()
				}
				r.MoveTo(pt(seg.Args[0]))
				open = true
			case sfnt.SegmentOpLineTo:
				r.LineTo(pt(seg.Args[0]))
			case sfnt.SegmentOpQuadTo:
				bx, by := pt(seg.Args[0])
				cx, cy := pt(seg.Args[1])
				r.QuadTo(bx, by, cx, cy)
			case sfnt.SegmentOpCubeTo:
				bx, by := pt(seg.Args[0])
				cx, cy := pt(seg.Args[1])
				ex, ey := pt(seg.Args[2])
				r.CubeTo(bx, by, cx, cy, ex, ey)
			}
		}
		if open {
			r.ClosePath()
		}
	}
	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	r.DrawOp = draw.Src
	r.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	return mask
}

// Paint blends col over dst through mask placed at dst's point at.
func Paint(dst *image.NRGBA, mask *image.Alpha, at image.Point, col color.NRGBA) {
	b := mask.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			m := uint32(mask.Pix[(y-b.Min.Y)*mask.Stride+(x-b.Min.X)])
			a := m * uint32(col.A) / 255
			if a == 0 {
				continue
			}
			p := image.Pt(x+at.X, y+at.Y)
			if !p.In(dst.Rect) {
				continue
			}
			i := dst.PixOffset(p.X, p.Y)
			px := dst.Pix[i : i+4 : i+4]
			da := uint32(px[3])
			// Straight-alpha source-over: out = src*a + dst*da*(1-a), divided by the output alpha.
			oa := a*255 + da*(255-a)
			if oa == 0 {
				continue
			}
			for k, sc := range [3]uint8{col.R, col.G, col.B} {
				px[k] = uint8((uint32(sc)*a*255 + uint32(px[k])*da*(255-a) + oa/2) / oa)
			}
			px[3] = uint8((oa + 127) / 255)
		}
	}
}

// Draw paints fit's text in col onto dst with its box's top left at origin.
func Draw(c *Chain, dst *image.NRGBA, fit Fit, box image.Rectangle, col color.NRGBA) {
	Paint(dst, Coverage(c, fit, box.Dx(), box.Dy(), 0, 0), box.Min, col)
}
