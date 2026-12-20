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

// cellSize is a map cell's size in pixels: the tile's width by its floor's height.
func (m *Map) cellSize() (w, h float64) {
	return float64(m.Tileset.TileWidth), float64(m.Tileset.FloorHeight)
}

// staggered reports whether row or column k of a staggered or hexagonal map is the shifted kind.
func (g Grid) staggered(k int) bool {
	return (k&1 != 0) != (g.StaggerIndex == Even)
}

// Centre is the middle of map cell (x, y) in pixels of the map's frame, as Godot's TileMapLayer places it (TileSet::map_to_local in scene/resources/2d/tile_set.cpp, 4.3-stable) and Tiled draws it: cell 0,0's bounding box has its top-left corner at the origin, diamonds of an isometric map run x down-right and y down-left, and the rows (or columns) of a staggered map overlap by half a cell, a hexagonal map's by a quarter, its sides a quarter of the cell from its middle.
func (m *Map) Centre(x, y int) [2]float64 {
	w, h := m.cellSize()
	fx, fy := float64(x), float64(y)
	g := m.Grid
	switch g.Orientation {
	case Isometric:
		return [2]float64{(fx-fy)/2*w + w/2, (fx+fy)/2*h + h/2}
	case Staggered, Hexagonal:
		step := 0.5
		if g.Orientation == Hexagonal {
			step = 0.75
		}
		if g.StaggerAxis == AxisX {
			if g.staggered(x) {
				fy += 0.5
			}
			return [2]float64{(fx*step + 0.5) * w, (fy + 0.5) * h}
		}
		if g.staggered(y) {
			fx += 0.5
		}
		return [2]float64{(fx + 0.5) * w, (fy*step + 0.5) * h}
	}
	return [2]float64{(fx + 0.5) * w, (fy + 0.5) * h}
}

// latticePoint is point (a, b) of the lattice in pixels of the map's frame: on an orthogonal map a cell's corner, and on an isometric or staggered one a corner of the diamond lattice (Grid.Lattice), whose cell a, b spans a to a+1 and b to b+1.
func (m *Map) latticePoint(a, b float64) [2]float64 {
	w, h := m.cellSize()
	if m.Grid.Orientation == Orthogonal {
		return [2]float64{a * w, b * h}
	}
	a0, b0 := m.Grid.Lattice(0, 0)
	c := m.Centre(0, 0)
	da, db := a-float64(a0)-0.5, b-float64(b0)-0.5
	return [2]float64{c[0] + (da-db)*w/2, c[1] + (da+db)*h/2}
}

// hexCorners are a hexagon's corners from its middle in cells, clockwise on screen from the top (pointy) or the left (flat).
var hexCorners = map[Shape][6][2]float64{
	HexPointy: {{0, -0.5}, {0.5, -0.25}, {0.5, 0.25}, {0, 0.5}, {-0.5, 0.25}, {-0.5, -0.25}},
	HexFlat:   {{-0.5, 0}, {-0.25, -0.5}, {0.25, -0.5}, {0.5, 0}, {0.25, 0.5}, {-0.25, 0.5}},
}

// hexCorner is corner k of hexagonal cell (x, y) in pixels.
func (m *Map) hexCorner(x, y, k int) [2]float64 {
	w, h := m.cellSize()
	c, d := m.Centre(x, y), hexCorners[m.Tileset.Shape][k]
	return [2]float64{c[0] + d[0]*w, c[1] + d[1]*h}
}

// mergeSolid covers the solid cells with the shapes Collision describes.
func (m *Map) mergeSolid() []Rect {
	g := m.Grid
	switch g.Orientation {
	case Staggered:
		// A staggered map's diamonds lie on the diamond lattice, where they merge into rectangles as an isometric map's do.
		lo, hi := [2]int{}, [2]int{}
		for y := range m.Height {
			for x := range m.Width {
				a, b := g.Lattice(x, y)
				if x == 0 && y == 0 {
					lo, hi = [2]int{a, b}, [2]int{a, b}
				}
				lo = [2]int{min(lo[0], a), min(lo[1], b)}
				hi = [2]int{max(hi[0], a), max(hi[1], b)}
			}
		}
		w, h := hi[0]-lo[0]+1, hi[1]-lo[1]+1
		cells := make([]bool, w*h)
		for y := range m.Height {
			for x := range m.Width {
				if m.Solid[y*m.Width+x] {
					a, b := g.Lattice(x, y)
					cells[(b-lo[1])*w+a-lo[0]] = true
				}
			}
		}
		m.LatticeMin = lo
		return MergeRects(cells, w, h)
	case Hexagonal:
		// Hexagons beside each other along a row (pointy tops) or a column (flat tops) share a side, so each run of solid ones is one shape.
		var out []Rect
		along, across := m.Width, m.Height
		if g.StaggerAxis == AxisX {
			along, across = across, along
		}
		for j := range across {
			for i := 0; i < along; i++ {
				solid := func(i int) bool {
					if g.StaggerAxis == AxisX {
						return m.Solid[i*m.Width+j]
					}
					return m.Solid[j*m.Width+i]
				}
				if !solid(i) {
					continue
				}
				n := 1
				for i+n < along && solid(i+n) {
					n++
				}
				if g.StaggerAxis == AxisX {
					out = append(out, Rect{X: j, Y: i, W: 1, H: n})
				} else {
					out = append(out, Rect{X: i, Y: j, W: n, H: 1})
				}
				i += n - 1
			}
		}
		return out
	}
	return MergeRects(m.Solid, m.SolidWidth, m.SolidHeight)
}

// CollisionPolygon is collision shape r in pixels of the map's frame, clockwise on screen: a rectangle on an orthogonal map, a parallelogram of the diamond lattice on an isometric or staggered one, and the outline of a run of hexagons on a hexagonal one.
func (m *Map) CollisionPolygon(r Rect) [][2]float64 {
	switch m.Grid.Orientation {
	case Hexagonal:
		var top, bottom [][2]float64
		if m.Grid.StaggerAxis == AxisX {
			// Down the right side of the column and up its left.
			top = append(top, m.hexCorner(r.X, r.Y, 1), m.hexCorner(r.X, r.Y, 2))
			for k := range r.H {
				top = append(top, m.hexCorner(r.X, r.Y+k, 3), m.hexCorner(r.X, r.Y+k, 4))
			}
			bottom = append(bottom, m.hexCorner(r.X, r.Y+r.H-1, 5))
			for k := r.H - 1; k >= 0; k-- {
				bottom = append(bottom, m.hexCorner(r.X, r.Y+k, 0))
				if k > 0 {
					bottom = append(bottom, m.hexCorner(r.X, r.Y+k, 1))
				}
			}
			return append(top, bottom...)
		}
		// Along the top of the row and back along its bottom.
		top = append(top, m.hexCorner(r.X, r.Y, 5))
		for k := range r.W {
			top = append(top, m.hexCorner(r.X+k, r.Y, 0), m.hexCorner(r.X+k, r.Y, 1))
		}
		bottom = append(bottom, m.hexCorner(r.X+r.W-1, r.Y, 2))
		for k := r.W - 1; k >= 0; k-- {
			bottom = append(bottom, m.hexCorner(r.X+k, r.Y, 3), m.hexCorner(r.X+k, r.Y, 4))
		}
		return append(top, bottom...)
	case Isometric, Staggered:
		u := m.Unit
		x0, y0 := float64(r.X+m.LatticeMin[0])*u, float64(r.Y+m.LatticeMin[1])*u
		x1, y1 := x0+float64(r.W)*u, y0+float64(r.H)*u
		return [][2]float64{m.latticePoint(x0, y0), m.latticePoint(x1, y0), m.latticePoint(x1, y1), m.latticePoint(x0, y1)}
	}
	x, y, w, h := m.rectPixels(r)
	return [][2]float64{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
}

// navMesh is the walkable area as one polygon per open collision cell, the polygons sharing the corners they meet at so a navigation mesh joins them: vertices in pixels of the map's frame and each polygon's vertex indices, clockwise on screen.
func (m *Map) navMesh() (verts [][2]float64, polys [][]int) {
	index := map[[2]float64]int{}
	poly := func(pts ...[2]float64) {
		var p []int
		for _, v := range pts {
			i, ok := index[v]
			if !ok {
				i = len(verts)
				index[v] = i
				verts = append(verts, v)
			}
			p = append(p, i)
		}
		polys = append(polys, p)
	}
	for y := range m.SolidHeight {
		for x := range m.SolidWidth {
			if !m.Solid[y*m.SolidWidth+x] {
				poly(m.CellPolygon(x, y)...)
			}
		}
	}
	return verts, polys
}

// CellPolygon is collision cell (x, y), of the SolidWidth by SolidHeight grid Solid marks, in pixels of the map's frame, clockwise on screen: a square or a quarter tile on an orthogonal map, a diamond on an isometric or staggered one and a hexagon on a hexagonal one.
func (m *Map) CellPolygon(x, y int) [][2]float64 {
	g := m.Grid
	switch g.Orientation {
	case Hexagonal:
		pts := make([][2]float64, 6)
		for k := range 6 {
			pts[k] = m.hexCorner(x, y, k)
		}
		return pts
	case Staggered:
		a, b := g.Lattice(x, y)
		fa, fb := float64(a), float64(b)
		return [][2]float64{m.latticePoint(fa, fb), m.latticePoint(fa+1, fb), m.latticePoint(fa+1, fb+1), m.latticePoint(fa, fb+1)}
	}
	u := m.Unit
	fa, fb := float64(x)*u, float64(y)*u
	return [][2]float64{m.latticePoint(fa, fb), m.latticePoint(fa+u, fb), m.latticePoint(fa+u, fb+u), m.latticePoint(fa, fb+u)}
}

// rectPixels is collision rectangle r of an orthogonal map in pixels: its top-left corner and size.
func (m *Map) rectPixels(r Rect) (x, y, w, h float64) {
	uw, uh := m.Unit*float64(m.Tileset.TileWidth), m.Unit*float64(m.Tileset.FloorHeight)
	return float64(r.X) * uw, float64(r.Y) * uh, float64(r.W) * uw, float64(r.H) * uh
}

// tiledPoint is p, in pixels of the map's frame, where a Tiled object at it sits: the same point on an orthogonal, staggered or hexagonal map, and on an isometric one the point of the unprojected space Tiled keeps objects in, where every cell is the tile's height square (IsometricRenderer::pixelToScreenCoords in src/libtiled/isometricrenderer.cpp).
func (m *Map) tiledPoint(p [2]float64) [2]float64 {
	if m.Grid.Orientation != Isometric {
		return p
	}
	w, h := m.cellSize()
	// Undo latticePoint, which puts lattice point a, b at w/2 + (a-b)·w/2 across and (a+b)·h/2 down.
	u, v := (p[0]-w/2)/(w/2), p[1]/(h/2)
	return [2]float64{(u + v) / 2 * h, (v - u) / 2 * h}
}
