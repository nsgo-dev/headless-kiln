package world

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tilemap"
)

// Preview limits.
const (
	DefaultPreviewScale = 4
	MaxPreviewScale     = 64
	// MaxPreviewEdge bounds the overview's longer side in pixels.
	MaxPreviewEdge = 16384
)

// ItemColors are the keys' colours in lock order, repeating past the last; a key, its lock and the -json report's lock share one.
var ItemColors = []color.RGBA{
	{0xff, 0x52, 0x52, 0xff}, {0x40, 0xc4, 0xff, 0xff}, {0xff, 0xd7, 0x40, 0xff}, {0x69, 0xf0, 0xae, 0xff},
	{0xe0, 0x40, 0xfb, 0xff}, {0xff, 0x91, 0x00, 0xff}, {0x18, 0xff, 0xff, 0xff}, {0xee, 0xff, 0x41, 0xff},
	{0xff, 0x40, 0x81, 0xff}, {0x7c, 0x4d, 0xff, 0xff}, {0xb2, 0xff, 0x59, 0xff}, {0xff, 0xab, 0x40, 0xff},
}

var (
	previewBackground = color.RGBA{0x12, 0x14, 0x1a, 0xff}
	previewOutline    = color.RGBA{0xd8, 0xdc, 0xe6, 0xff}
	previewPath       = color.RGBA{0xff, 0xff, 0xff, 0xff}
	previewStart      = color.RGBA{0x3c, 0xe0, 0x6c, 0xff}
	previewGoal       = color.RGBA{0xff, 0xc8, 0x2c, 0xff}
	previewInk        = color.RGBA{0x08, 0x08, 0x0c, 0xff}
)

// PreviewSize is the overview's size in pixels at scale pixels per tile: the world and a margin of two tiles.
func (w *World) PreviewSize(scale int) (int, int) {
	cols, rows := w.Size()
	m := 2 * scale
	return cols*w.CellW*scale + 2*m, rows*w.CellH*scale + 2*m
}

// Preview draws the world's overview at scale pixels per tile: every room's tiles in its zone's theme colours, or, with maps and the tileset's sheet, the tiles themselves sampled down; a light outline around each room; the critical path as a white line from room to room through their doors; each locked door as a bar and each key as a disc in the key's colour; the start as a green disc and the goal as a gold square.
func (w *World) Preview(scale int, maps []*tilemap.Map, sheet image.Image) (*image.RGBA, error) {
	if scale < 1 || scale > MaxPreviewScale {
		return nil, fmt.Errorf("preview scale must be 1..%d pixels per tile, got %d", MaxPreviewScale, scale)
	}
	pw, ph := w.PreviewSize(scale)
	if max(pw, ph) > MaxPreviewEdge {
		return nil, fmt.Errorf("a %dx%d overview is larger than %d pixels a side; lower the preview scale", pw, ph, MaxPreviewEdge)
	}
	img := image.NewRGBA(image.Rect(0, 0, pw, ph))
	fill(img, img.Rect, previewBackground)
	m := 2 * scale
	tileRect := func(x, y int) image.Rectangle {
		return image.Rect(m+x*scale, m+y*scale, m+(x+1)*scale, m+(y+1)*scale)
	}
	// paint draws tile (x, y) of room ri: its zone's floor or wall colour, or the tile from the sheet tinted halfway to that colour, so zones keep their look with a one-terrain tileset.
	paint := func(ri, x, y int) {
		r := &w.Rooms[ri]
		th := ThemeOf(r.Zone)
		p := r.Plan
		i := y*p.Width + x
		c := th.Wall
		if p.Open[i] {
			c = th.Floor
		}
		ox, oy, _, _ := w.RoomTiles(ri)
		dst := tileRect(ox+x, oy+y)
		fill(img, dst, c)
		if maps != nil && sheet != nil {
			drawTile(img, dst, maps[ri], sheet, i, c)
		}
	}
	for ri, r := range w.Rooms {
		for y := range r.Plan.Height {
			for x := range r.Plan.Width {
				paint(ri, x, y)
			}
		}
	}
	if scale >= 2 {
		for ri := range w.Rooms {
			x, y, wd, ht := w.RoomTiles(ri)
			outline(img, image.Rect(m+x*scale, m+y*scale, m+(x+wd)*scale, m+(y+ht)*scale), previewOutline)
		}
		// Doorways cut through the outlines.
		for di, d := range w.Doors {
			for _, r := range []int{d.A, d.B} {
				for _, c := range w.DoorCells(di, r) {
					paint(r, c[0], c[1])
				}
			}
		}
	}

	// centre is the middle of room r's middle tile, and doorAt the middle of a door's opening, in preview pixels.
	centre := func(r int) [2]float64 {
		x, y, wd, ht := w.RoomTiles(r)
		return [2]float64{float64(m) + (float64(x+wd/2)+0.5)*float64(scale), float64(m) + (float64(y+ht/2)+0.5)*float64(scale)}
	}
	doorAt := func(d Door) [2]float64 {
		x, y := w.DoorMid(d)
		k := float64(scale) / float64(w.TileSize)
		return [2]float64{float64(m) + float64(x)*k, float64(m) + float64(y)*k}
	}
	width := max(1, float64(scale)/2)
	for i := 1; i < len(w.CriticalPath); i++ {
		a, b := w.CriticalPath[i-1], w.CriticalPath[i]
		for _, d := range w.Doors {
			if d.A == a && d.B == b || d.A == b && d.B == a {
				line(img, centre(a), doorAt(d), width, previewPath)
				line(img, doorAt(d), centre(b), width, previewPath)
				break
			}
		}
	}
	for ki, k := range w.Keys {
		col := ItemColors[ki%len(ItemColors)]
		d := w.Doors[k.Door]
		x, y := d.X, d.Y
		var bar image.Rectangle
		if d.Vertical {
			bar = image.Rect(m+(x-1)*scale, m+y*scale, m+(x+1)*scale, m+(y+d.Span)*scale)
		} else {
			bar = image.Rect(m+x*scale, m+(y-1)*scale, m+(x+d.Span)*scale, m+(y+1)*scale)
		}
		fill(img, bar, col)
		rx, ry, _, _ := w.RoomTiles(k.Room)
		c := [2]float64{float64(m) + (float64(rx+k.X)+0.5)*float64(scale), float64(m) + (float64(ry+k.Y)+0.5)*float64(scale)}
		rad := max(1, 1.5*float64(scale))
		disc(img, c, rad+max(1, float64(scale)/3), previewInk)
		disc(img, c, rad, col)
	}
	sx, sy, _, _ := w.RoomTiles(w.Start)
	sc := [2]float64{float64(m) + (float64(sx+w.StartAt[0])+0.5)*float64(scale), float64(m) + (float64(sy+w.StartAt[1])+0.5)*float64(scale)}
	disc(img, sc, max(1, 2*float64(scale))+max(1, float64(scale)/3), previewInk)
	disc(img, sc, max(1, 2*float64(scale)), previewStart)
	gx, gy, _, _ := w.RoomTiles(w.Goal)
	gc := image.Pt(m+(gx+w.GoalAt[0])*scale+scale/2, m+(gy+w.GoalAt[1])*scale+scale/2)
	h := max(1, 2*scale)
	fill(img, image.Rect(gc.X-h-1, gc.Y-h-1, gc.X+h+1, gc.Y+h+1), previewInk)
	fill(img, image.Rect(gc.X-h, gc.Y-h, gc.X+h, gc.Y+h), previewGoal)
	return img, nil
}

// drawTile composites cell i of map m into dst from the sheet, the walls layer over the ground, sampling the tile down to dst's size and tinting it halfway to tint.
func drawTile(img *image.RGBA, dst image.Rectangle, m *tilemap.Map, sheet image.Image, i int, tint color.RGBA) {
	ts := m.Tileset
	b := sheet.Bounds()
	n := dst.Dx()
	for _, l := range m.Layers {
		c := l.Cells[i]
		if c.Empty() {
			continue
		}
		col, row := ts.Coords(c.Tile)
		for y := range n {
			for x := range n {
				sx := col*ts.TileWidth + (2*x+1)*ts.TileWidth/(2*n)
				sy := row*ts.TileHeight + (2*y+1)*ts.TileHeight/(2*n)
				p := color.RGBAModel.Convert(sheet.At(b.Min.X+sx, b.Min.Y+sy)).(color.RGBA)
				if p.A == 0 {
					continue
				}
				q := over(p, img.RGBAAt(dst.Min.X+x, dst.Min.Y+y))
				img.SetRGBA(dst.Min.X+x, dst.Min.Y+y, color.RGBA{uint8((uint16(q.R) + uint16(tint.R)) / 2), uint8((uint16(q.G) + uint16(tint.G)) / 2), uint8((uint16(q.B) + uint16(tint.B)) / 2), 0xff})
			}
		}
	}
}

// over composites premultiplied colour p over opaque colour q.
func over(p, q color.RGBA) color.RGBA {
	a := 0xff - uint32(p.A)
	return color.RGBA{uint8(uint32(p.R) + uint32(q.R)*a/0xff), uint8(uint32(p.G) + uint32(q.G)*a/0xff), uint8(uint32(p.B) + uint32(q.B)*a/0xff), 0xff}
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func outline(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	fill(img, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), c)
	fill(img, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), c)
	fill(img, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), c)
	fill(img, image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), c)
}

// disc fills the pixels whose centres lie within radius of c.
func disc(img *image.RGBA, c [2]float64, radius float64, col color.RGBA) {
	r := image.Rect(int(math.Floor(c[0]-radius)), int(math.Floor(c[1]-radius)), int(math.Ceil(c[0]+radius)), int(math.Ceil(c[1]+radius))).Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			dx, dy := float64(x)+0.5-c[0], float64(y)+0.5-c[1]
			if dx*dx+dy*dy <= radius*radius {
				img.SetRGBA(x, y, col)
			}
		}
	}
}

// line fills the pixels whose centres lie within width/2 of the segment from a to b.
func line(img *image.RGBA, a, b [2]float64, width float64, col color.RGBA) {
	h := width / 2
	r := image.Rect(int(math.Floor(min(a[0], b[0])-h)), int(math.Floor(min(a[1], b[1])-h)), int(math.Ceil(max(a[0], b[0])+h)), int(math.Ceil(max(a[1], b[1])+h))).Intersect(img.Rect)
	dx, dy := b[0]-a[0], b[1]-a[1]
	l2 := dx*dx + dy*dy
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			t := 0.0
			if l2 > 0 {
				t = min(1, max(0, ((px-a[0])*dx+(py-a[1])*dy)/l2))
			}
			ex, ey := px-(a[0]+t*dx), py-(a[1]+t*dy)
			if ex*ex+ey*ey <= h*h {
				img.SetRGBA(x, y, col)
			}
		}
	}
}
