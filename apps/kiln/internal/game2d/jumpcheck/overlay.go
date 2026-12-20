package jumpcheck

import (
	"image"
	"image/color"
	"math"
)

// Overlay colours.
var (
	overlayAir     = color.NRGBA{0x1b, 0x1f, 0x2a, 0xff}
	overlayReach   = color.NRGBA{0x2b, 0x5f, 0x45, 0xff}
	overlaySolid   = color.NRGBA{0x8a, 0x8f, 0x98, 0xff}
	overlayOneWay  = color.NRGBA{0xc8, 0xb9, 0x8a, 0xff}
	overlayHazard  = color.NRGBA{0xd2, 0x3c, 0x3c, 0xff}
	overlayTrap    = color.NRGBA{0xc0, 0x6a, 0x1c, 0xff}
	overlaySoft    = color.NRGBA{0x8a, 0x45, 0xb0, 0xff}
	overlayArc     = color.NRGBA{0xf2, 0xd1, 0x4b, 0xff}
	overlayStart   = color.NRGBA{0x4a, 0xa3, 0xff, 0xff}
	overlayReached = color.NRGBA{0x5e, 0xe0, 0x8a, 0xff}
	overlayMissed  = color.NRGBA{0xff, 0x3b, 0x3b, 0xff}
)

// DefaultZoom is the overlay's pixels a tile for a level w by h tiles: as many as keep it within 1024 pixels, from 2 to 16.
func DefaultZoom(w, h int) int {
	return min(16, max(2, 1024/max(w, h, 1)))
}

// Overlay draws lv at zoom pixels a tile: air dark, the tiles the player reaches green, solid grey, one-way platforms a bar along their top, hazards red, traps orange and softlocks purple; the jump arcs that first reached each place yellow, the start a blue square, and each target a ring, green when reached and red with a cross when not.
func Overlay(lv *Level, res *Result, zoom int) *image.NRGBA {
	z := max(1, zoom)
	img := image.NewNRGBA(image.Rect(0, 0, lv.Width*z, lv.Height*z))
	fill := func(x0, y0, x1, y1 int, c color.NRGBA) {
		for y := max(0, y0); y < min(img.Rect.Dy(), y1); y++ {
			for x := max(0, x0); x < min(img.Rect.Dx(), x1); x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	for ty := range lv.Height {
		for tx := range lv.Width {
			i := ty*lv.Width + tx
			x0, y0 := tx*z, ty*z
			bg := overlayAir
			switch {
			case res.trap != nil && res.trap[i]:
				bg = overlayTrap
			case res.soft != nil && res.soft[i]:
				bg = overlaySoft
			case res.reach != nil && res.reach[i]:
				bg = overlayReach
			}
			switch lv.Cells[i] {
			case Solid:
				fill(x0, y0, x0+z, y0+z, overlaySolid)
			case OneWay:
				fill(x0, y0, x0+z, y0+z, bg)
				fill(x0, y0, x0+z, y0+max(1, z/4), overlayOneWay)
			case Hazard:
				fill(x0, y0, x0+z, y0+z, bg)
				// a spike: a triangle standing on the tile's bottom
				for y := range z {
					half := (y + 1) / 2
					fill(x0+z/2-half, y0+y, x0+z/2+half+z%2, y0+y+1, overlayHazard)
				}
			default:
				fill(x0, y0, x0+z, y0+z, bg)
			}
		}
	}
	sx, sy := float64(z)/lv.TileWidth, float64(z)/lv.TileHeight
	for _, arc := range res.arcs {
		for i := 1; i < len(arc); i++ {
			line(img, float64(arc[i-1][0])*sx, float64(arc[i-1][1])*sy, float64(arc[i][0])*sx, float64(arc[i][1])*sy, overlayArc)
		}
	}
	s := res.Start
	m := max(1, z/4)
	fill(s.X*z+m, s.Y*z+m, (s.X+1)*z-m, (s.Y+1)*z-m, overlayStart)
	for _, t := range res.Targets {
		cx, cy := (float64(t.Tile.X)+0.5)*float64(z), (float64(t.Tile.Y)+0.5)*float64(z)
		r := math.Max(1, float64(z)*0.4)
		c := overlayReached
		if !t.Reached {
			c = overlayMissed
			line(img, cx-r, cy-r, cx+r, cy+r, c)
			line(img, cx-r, cy+r, cx+r, cy-r, c)
		}
		ring(img, cx, cy, r, c)
	}
	return img
}

// line draws a one-pixel line from (x0, y0) to (x1, y1).
func line(img *image.NRGBA, x0, y0, x1, y1 float64, c color.NRGBA) {
	n := int(math.Ceil(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))))
	for i := 0; i <= n; i++ {
		t := 0.0
		if n > 0 {
			t = float64(i) / float64(n)
		}
		x, y := int(math.Floor(x0+(x1-x0)*t)), int(math.Floor(y0+(y1-y0)*t))
		if image.Pt(x, y).In(img.Rect) {
			img.SetNRGBA(x, y, c)
		}
	}
}

// ring draws a one-pixel circle of radius r about (cx, cy).
func ring(img *image.NRGBA, cx, cy, r float64, c color.NRGBA) {
	n := max(8, int(math.Ceil(2*math.Pi*r)))
	for i := range n {
		a := 2 * math.Pi * float64(i) / float64(n)
		x, y := int(math.Floor(cx+r*math.Cos(a))), int(math.Floor(cy+r*math.Sin(a)))
		if image.Pt(x, y).In(img.Rect) {
			img.SetNRGBA(x, y, c)
		}
	}
}
