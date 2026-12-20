package spawnwaves

import (
	"image"
	"image/color"
	"math"
)

// Preview colours.
var (
	previewBlocked = color.NRGBA{0x3a, 0x3f, 0x4a, 0xff}
	previewFloor   = color.NRGBA{0x1f, 0x3a, 0x2c, 0xff}
	previewPath    = color.NRGBA{0xf2, 0xd1, 0x4b, 0xff}
	previewRoute   = color.NRGBA{0x4f, 0x5a, 0x34, 0xff}
	previewGoal    = color.NRGBA{0x4a, 0xa3, 0xff, 0xff}
	previewSpawn   = color.NRGBA{0xff, 0x3b, 0x3b, 0xff}
	previewDead    = color.NRGBA{0xff, 0x3b, 0x3b, 0xff}
	// previewEntrance are the entrances' colours in order, repeating past the last.
	previewEntrance = []color.NRGBA{
		{0xff, 0x91, 0x00, 0xff}, {0xe0, 0x40, 0xfb, 0xff}, {0x18, 0xff, 0xff, 0xff}, {0xb2, 0xff, 0x59, 0xff},
		{0xff, 0x40, 0x81, 0xff}, {0xff, 0xff, 0xff, 0xff}, {0x7c, 0x4d, 0xff, 0xff}, {0xff, 0xd7, 0x40, 0xff},
	}
)

// DefaultZoom is the preview's pixels a tile for a map w by h tiles: as many as keep it within 1024 pixels, from 2 to 16.
func DefaultZoom(w, h int) int {
	return min(16, max(2, 1024/max(w, h, 1)))
}

// MaxZoom bounds the preview's pixels a tile.
const MaxZoom = 64

// Preview draws m at zoom pixels a tile: walkable tiles green and blocked ones grey, the tiles each path walks darker and its corner waypoints joined in yellow, each entrance a square in its own colour (crossed out in red when its goal is unreachable), the goal a blue ring, and the simulated run's spawns a red ring around each entrance they came out of and a red dot, growing with the count, everywhere else.
func Preview(m *Map, lay *Layout, sim *SimResult, zoom int) *image.NRGBA {
	z := max(1, zoom)
	img := image.NewNRGBA(image.Rect(0, 0, m.Width*z, m.Height*z))
	fill := func(x0, y0, x1, y1 int, c color.NRGBA) {
		for y := max(0, y0); y < min(img.Rect.Dy(), y1); y++ {
			for x := max(0, x0); x < min(img.Rect.Dx(), x1); x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	for ty := range m.Height {
		for tx := range m.Width {
			c := previewBlocked
			if m.Walk[ty*m.Width+tx] {
				c = previewFloor
			}
			fill(tx*z, ty*z, (tx+1)*z, (ty+1)*z, c)
		}
	}
	for _, cells := range lay.cells {
		for _, c := range cells {
			fill(c.Col*z, c.Row*z, (c.Col+1)*z, (c.Row+1)*z, previewRoute)
		}
	}
	// px is a world position in preview pixels.
	sx, sy := float64(z)/m.TileWidth, float64(z)/m.TileHeight
	// pen is the width of paths and rings, one pixel up to 15 pixels a tile.
	pen := max(1, z/8)
	px := func(p [2]float64) (float64, float64) { return (p[0] - m.OriginX) * sx, (p[1] - m.OriginY) * sy }
	for _, e := range lay.Entrances {
		for k := 1; k < len(e.Path); k++ {
			x0, y0 := px(e.Path[k-1])
			x1, y1 := px(e.Path[k])
			thickLine(img, x0, y0, x1, y1, pen, previewPath)
		}
	}
	m4 := max(1, z/4)
	for i, e := range lay.Entrances {
		c := previewEntrance[i%len(previewEntrance)]
		fill(e.Tile.X*z+m4, e.Tile.Y*z+m4, (e.Tile.X+1)*z-m4, (e.Tile.Y+1)*z-m4, c)
		if !e.Reachable {
			x0, y0 := float64(e.Tile.X*z), float64(e.Tile.Y*z)
			line(img, x0, y0, x0+float64(z)-1, y0+float64(z)-1, previewDead)
			line(img, x0, y0+float64(z)-1, x0+float64(z)-1, y0, previewDead)
		}
	}
	if sim != nil {
		// An entrance's spawns ring it; spawns elsewhere, such as beyond the view's edge, are dots.
		at := map[[2]float64]bool{}
		for _, e := range lay.Entrances {
			at[[2]float64{round3(e.Position[0]), round3(e.Position[1])}] = true
		}
		for _, mk := range sim.Markers {
			x, y := px(mk.Position)
			if at[mk.Position] {
				thickRing(img, x, y, math.Max(1, float64(z)*0.5), pen, previewSpawn)
				continue
			}
			disc(img, x, y, math.Max(0.5, math.Min(float64(z)*0.35, 0.5+math.Log2(float64(mk.Count))*float64(z)/16)), previewSpawn)
		}
	}
	if g := lay.Goal; g != nil {
		cx, cy := (float64(g.Tile.X)+0.5)*float64(z), (float64(g.Tile.Y)+0.5)*float64(z)
		r := math.Max(1, float64(z)*0.4)
		thickRing(img, cx, cy, r, pen, previewGoal)
		disc(img, cx, cy, math.Max(0.5, r/3), previewGoal)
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

// thickLine draws a line pen pixels wide.
func thickLine(img *image.NRGBA, x0, y0, x1, y1 float64, pen int, c color.NRGBA) {
	if pen <= 1 {
		line(img, x0, y0, x1, y1, c)
		return
	}
	n := int(math.Ceil(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))))
	for i := 0; i <= n; i++ {
		t := 0.0
		if n > 0 {
			t = float64(i) / float64(n)
		}
		disc(img, x0+(x1-x0)*t, y0+(y1-y0)*t, float64(pen)/2, c)
	}
}

// thickRing draws a circle pen pixels wide, its outer edge at radius r about (cx, cy).
func thickRing(img *image.NRGBA, cx, cy, r float64, pen int, c color.NRGBA) {
	for k := range pen {
		ring(img, cx, cy, math.Max(0.5, r-float64(k)), c)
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

// disc fills the pixels whose middles lie within r of (cx, cy), and at least the pixel holding it.
func disc(img *image.NRGBA, cx, cy, r float64, c color.NRGBA) {
	if p := image.Pt(int(math.Floor(cx)), int(math.Floor(cy))); p.In(img.Rect) {
		img.SetNRGBA(p.X, p.Y, c)
	}
	for y := int(math.Floor(cy - r)); y <= int(math.Ceil(cy+r)); y++ {
		for x := int(math.Floor(cx - r)); x <= int(math.Ceil(cx+r)); x++ {
			if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) <= r && image.Pt(x, y).In(img.Rect) {
				img.SetNRGBA(x, y, c)
			}
		}
	}
}
