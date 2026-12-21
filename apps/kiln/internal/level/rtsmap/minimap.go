package rtsmap

import (
	"image"
	"image/color"
)

// Minimap colours.
var (
	colVoid      = color.NRGBA{14, 15, 20, 255}
	colGround    = color.NRGBA{86, 122, 70, 255}
	colNoBuild   = color.NRGBA{118, 116, 84, 255}
	colCliff     = color.NRGBA{92, 76, 62, 255}
	colObstacle  = color.NRGBA{70, 72, 80, 255}
	colBlocker   = color.NRGBA{38, 40, 48, 255}
	colOffNav    = color.NRGBA{58, 62, 56, 255}
	colResource  = color.NRGBA{236, 196, 64, 255}
	colLevelEdge = color.NRGBA{20, 22, 26, 255}
)

// startColors are the colours of the start locations in order, as RTS minimaps colour each player.
var startColors = []color.NRGBA{
	{230, 60, 52, 255}, {52, 120, 236, 255}, {60, 200, 110, 255}, {240, 150, 40, 255},
	{170, 80, 220, 255}, {40, 200, 210, 255}, {236, 236, 236, 255}, {236, 90, 170, 255},
}

// MaxMinimapPixels is the most pixels a minimap has.
const MaxMinimapPixels = 1 << 26

// MinimapCell returns the pixels a cell Minimap draws m with when asked for px: px, at least 1, lowered until the image holds at most MaxMinimapPixels.
func MinimapCell(m *Map, px int) int {
	px = max(px, 1)
	for px > 1 && m.Cols*px*m.Rows*px > MaxMinimapPixels {
		px--
	}
	return px
}

// Minimap draws m from above, MinimapCell(m, px) pixels a cell, row 0 at the top: walkable ground brighter on each higher cliff level and yellowed where unbuildable, cliffs brown, obstacles grey and vision blockers dark, a dark line where neighbouring cells change level, each start location a disc in its player's colour and each resource a gold one.
func Minimap(m *Map, px int) *image.NRGBA {
	px = MinimapCell(m, px)
	img := image.NewNRGBA(image.Rect(0, 0, m.Cols*px, m.Rows*px))
	for r := range m.Rows {
		for c := range m.Cols {
			col := cellColor(m.At(c, r))
			for y := r * px; y < (r+1)*px; y++ {
				for x := c * px; x < (c+1)*px; x++ {
					img.SetNRGBA(x, y, col)
				}
			}
		}
	}
	if px >= 3 {
		for r := range m.Rows {
			for c := range m.Cols {
				a := m.At(c, r)
				if !a.Ground {
					continue
				}
				if c+1 < m.Cols && m.At(c+1, r).Ground && m.At(c+1, r).Level != a.Level {
					for y := r * px; y < (r+1)*px; y++ {
						img.SetNRGBA((c+1)*px-1, y, colLevelEdge)
					}
				}
				if r+1 < m.Rows && m.At(c, r+1).Ground && m.At(c, r+1).Level != a.Level {
					for x := c * px; x < (c+1)*px; x++ {
						img.SetNRGBA(x, (r+1)*px-1, colLevelEdge)
					}
				}
			}
		}
	}
	radius := max(2, px)
	starts := 0
	for _, p := range m.Markers {
		col := colResource
		if p.Kind == KindStart {
			col = startColors[starts%len(startColors)]
			starts++
		}
		cx := int((p.Pos[0] - m.OriginX) / m.Cell * float64(px))
		cy := int((p.Pos[2] - m.OriginZ) / m.Cell * float64(px))
		disc(img, cx, cy, radius, col)
	}
	return img
}

func cellColor(c *Cell) color.NRGBA {
	var base color.NRGBA
	switch {
	case !c.Ground:
		return colVoid
	case c.VisionBlocker:
		base = colBlocker
	case c.Obstacle:
		base = colObstacle
	case c.Cliff:
		base = colCliff
	case c.OffNav:
		base = colOffNav
	case !c.Buildable:
		base = colNoBuild
	default:
		base = colGround
	}
	if !c.Walkable && !c.OffNav && !c.Cliff {
		return base
	}
	// Each cliff level is a seventh brighter, up to four levels.
	k := 1 + float64(min(c.Level, 4))/7
	scale := func(v uint8) uint8 { return uint8(min(255, float64(v)*k)) }
	return color.NRGBA{scale(base.R), scale(base.G), scale(base.B), 255}
}

// disc fills a circle of radius r with a one-pixel dark outline.
func disc(img *image.NRGBA, cx, cy, r int, col color.NRGBA) {
	b := img.Bounds()
	for y := cy - r - 1; y <= cy+r+1; y++ {
		for x := cx - r - 1; x <= cx+r+1; x++ {
			if !(image.Point{x, y}).In(b) {
				continue
			}
			dx, dy := x-cx, y-cy
			d2 := dx*dx + dy*dy
			switch {
			case d2 <= r*r:
				img.SetNRGBA(x, y, col)
			case d2 <= (r+1)*(r+1):
				img.SetNRGBA(x, y, colLevelEdge)
			}
		}
	}
}
