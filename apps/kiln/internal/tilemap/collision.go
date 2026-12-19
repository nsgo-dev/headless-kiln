package tilemap

// MergeRects covers the set cells of a w by h grid (row by row from the top) with rectangles that do not overlap and cover nothing else. Scanning row by row, each rectangle starts at the first cell not yet covered, runs as far right as the row stays set and then down while every cell under that run is set and uncovered, so long walls become one rectangle each.
func MergeRects(cells []bool, w, h int) []Rect {
	used := make([]bool, len(cells))
	free := func(x, y int) bool { return cells[y*w+x] && !used[y*w+x] }
	var out []Rect
	for y := range h {
		for x := 0; x < w; x++ {
			if !free(x, y) {
				continue
			}
			rw := 1
			for x+rw < w && free(x+rw, y) {
				rw++
			}
			rh := 1
		grow:
			for y+rh < h {
				for i := range rw {
					if !free(x+i, y+rh) {
						break grow
					}
				}
				rh++
			}
			for j := range rh {
				for i := range rw {
					used[(y+j)*w+x+i] = true
				}
			}
			out = append(out, Rect{X: x, Y: y, W: rw, H: rh})
			x += rw - 1
		}
	}
	return out
}

// navMesh is the walkable area as one quad per open collision cell, the quads sharing the corners they meet at so a navigation mesh joins them: vertices in pixels and each quad's four vertex indices, clockwise on screen.
func (m *Map) navMesh() (verts [][2]float64, quads [][4]int) {
	w := m.SolidWidth
	index := map[[2]int]int{}
	vertex := func(x, y int) int {
		k := [2]int{x, y}
		if i, ok := index[k]; ok {
			return i
		}
		index[k] = len(verts)
		verts = append(verts, [2]float64{float64(x) * m.Unit * float64(m.Tileset.TileWidth), float64(y) * m.Unit * float64(m.Tileset.TileHeight)})
		return index[k]
	}
	for y := range m.SolidHeight {
		for x := range w {
			if m.Solid[y*w+x] {
				continue
			}
			quads = append(quads, [4]int{vertex(x, y), vertex(x+1, y), vertex(x+1, y+1), vertex(x, y+1)})
		}
	}
	return verts, quads
}

// rectPixels is r in pixels: its top-left corner and size.
func (m *Map) rectPixels(r Rect) (x, y, w, h float64) {
	uw, uh := m.Unit*float64(m.Tileset.TileWidth), m.Unit*float64(m.Tileset.TileHeight)
	return float64(r.X) * uw, float64(r.Y) * uh, float64(r.W) * uw, float64(r.H) * uh
}
