package tilemap

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
)

// TraceOccluders sets Occluders from the tileset's sheet img: every tile the walls layer places, traced by spritephysics as kiln spritephysics traces a sprite by default, keeps the outline of its largest opaque island, the shape that blocks light where the wall is drawn. A tile with no opaque pixels has none.
func (m *Map) TraceOccluders(img image.Image) error {
	li := slices.IndexFunc(m.Layers, func(l TileLayer) bool { return l.Name == Walls })
	if li < 0 {
		return fmt.Errorf("tilemap: occluders block light at the walls layer's tiles; add walls to the layers")
	}
	var ids []int
	for _, c := range m.Layers[li].Cells {
		if !c.Empty() && !slices.Contains(ids, c.Tile) {
			ids = append(ids, c.Tile)
		}
	}
	slices.Sort(ids)
	ts := m.Tileset
	// A tile's cell middle, where Godot centres the cell, is the middle of its floor at the bottom of its image.
	pivot := spritephysics.Vec{float64(ts.TileWidth) / 2, float64(ts.TileHeight) - float64(ts.FloorHeight)/2}
	frames := make([]spritephysics.Frame, len(ids))
	for i, id := range ids {
		col, row := ts.Coords(id)
		frames[i] = spritephysics.Frame{
			Name: strconv.Itoa(id), Rect: image.Rect(col*ts.TileWidth, row*ts.TileHeight, (col+1)*ts.TileWidth, (row+1)*ts.TileHeight),
			SourceW: ts.TileWidth, SourceH: ts.TileHeight, Pivot: pivot,
		}
	}
	sheet, err := spritephysics.Trace(img, ts.Image, frames, spritephysics.DefaultOptions())
	if err != nil {
		return fmt.Errorf("tilemap: occluders: %w", err)
	}
	m.Occluders = map[int][][2]float64{}
	for i, f := range sheet.Frames {
		best, bestArea := -1, 0.0
		for j, p := range f.Polygons {
			if a := math.Abs(polygonArea(p.Outer)); a > bestArea {
				best, bestArea = j, a
			}
		}
		if best < 0 {
			continue
		}
		out := slices.Clone(f.Polygons[best].Outer)
		for k := range out {
			out[k] = [2]float64{out[k][0] - pivot[0], out[k][1] - pivot[1]}
		}
		m.Occluders[ids[i]] = out
	}
	return nil
}

// polygonArea is the signed area of a closed polygon, positive when it runs clockwise on screen.
func polygonArea(p [][2]float64) float64 {
	a := 0.0
	for i, v := range p {
		w := p[(i+1)%len(p)]
		a += v[0]*w[1] - w[0]*v[1]
	}
	return a / 2
}

// FlipPoint applies a cell's flips to a point in pixels from the cell's middle as Godot and Tiled flip a tile's shapes with its image: across the diagonal, then horizontally, then vertically.
func FlipPoint(p [2]float64, c Cell) [2]float64 {
	if c.FlipD {
		p = [2]float64{p[1], p[0]}
	}
	if c.FlipH {
		p[0] = -p[0]
	}
	if c.FlipV {
		p[1] = -p[1]
	}
	return p
}

// OccluderPolygons places each walls tile's occluder on the map: in pixels of the map's frame, flipped with its cell, row by row.
func (m *Map) OccluderPolygons() [][][2]float64 {
	var out [][][2]float64
	for _, l := range m.Layers {
		if l.Name != Walls {
			continue
		}
		for i, c := range l.Cells {
			occ, ok := m.Occluders[c.Tile]
			if c.Empty() || !ok {
				continue
			}
			mid := m.Centre(i%m.Width, i/m.Width)
			pts := make([][2]float64, len(occ))
			for k, p := range occ {
				q := FlipPoint(p, c)
				pts[k] = [2]float64{mid[0] + q[0], mid[1] + q[1]}
			}
			out = append(out, pts)
		}
	}
	return out
}
