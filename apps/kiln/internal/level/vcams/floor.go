package vcams

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/ground"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/raised"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/spawnwaves"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// NavMesh builds the navigation mesh of a level's triangles, each of the kind kinds gives it (nil for all solid), with kiln navmesh's defaults and no erosion, so the floor keeps its edges where the camera must stop.
func NavMesh(tris [][3][3]float64, kinds []ground.Kind) (*scenescatter.NavMeshData, error) {
	nav := scenescatter.DefaultNavMeshOptions()
	nav.MaxPolyVerts = scenescatter.DefaultNavMaxPolyVerts
	nav.MergeMaxAngleDeg = scenescatter.DefaultNavMergeMaxAngleDeg
	nav.AgentRadius = 0
	return sceneobject.BuildNavMeshGround(tris, kinds, nav)
}

// Cell is one floor sample: its rectangle in the plane, its height in 3D and the walkable region it lies in.
type Cell struct {
	Rect   Rect
	Y      float64
	Region int
}

// Floor is a level's walkable floor as samples in its plane: in 3D a grid of samples over a navigation mesh, in 2D the walkable tiles. Regions counts the connected walkable regions and Bounds3DY the heights the samples span in 3D.
type Floor struct {
	Dim       string
	Cells     []Cell
	Bounds    Rect
	Regions   int
	Bounds3DY [2]float64
	route     func(a, b [3]float64) [][3]float64
}

func (f *Floor) finish() {
	f.Bounds = emptyRect()
	f.Bounds3DY = [2]float64{math.Inf(1), math.Inf(-1)}
	for _, c := range f.Cells {
		f.Bounds = f.Bounds.union(c.Rect)
		f.Bounds3DY = [2]float64{math.Min(f.Bounds3DY[0], c.Y), math.Max(f.Bounds3DY[1], c.Y)}
	}
	if f.Dim == Dim2D {
		f.Bounds3DY = [2]float64{}
	}
}

// FloorFromNavMesh samples nm's polygons every sample metres in X and Z, at the middle of each grid square, clipped to the polygon's bounds so a floor's edge stays where it is; a polygon too small to hold a grid middle is sampled at its centroid. The regions that cannot be walked up to from the floor beside them, such as the tops of a level's walls, are no floor, unless nothing else is left.
func FloorFromNavMesh(nm *scenescatter.NavMeshData, sample float64) (*Floor, error) {
	if nm == nil || len(nm.Polys) == 0 {
		return nil, errors.New("vcams: the level has no walkable floor")
	}
	if !(sample > 0) {
		return nil, fmt.Errorf("vcams: sample spacing must be positive, got %v", sample)
	}
	f := &Floor{Dim: Dim3D, Regions: len(nm.Regions)}
	f.route = func(a, b [3]float64) [][3]float64 {
		if p := nm.FindPath(a, b); p.Found && len(p.Waypoints) > 1 {
			return p.Waypoints
		}
		return nil
	}
	type key struct{ i, j, region int }
	seen := map[key]bool{}
	for _, p := range nm.Polys {
		if len(p.Vertices) < 3 || math.Abs(p.Normal[1]) < 1e-6 {
			continue
		}
		pts := make([][2]float64, len(p.Vertices))
		bb := emptyRect()
		for k, vi := range p.Vertices {
			if vi < 0 || vi >= len(nm.Vertices) {
				return nil, fmt.Errorf("vcams: polygon %d has vertex %d of %d", p.ID, vi, len(nm.Vertices))
			}
			v := nm.Vertices[vi]
			pts[k] = [2]float64{v[0], v[2]}
			bb = bb.union(Rect{Min: pts[k], Max: pts[k]})
		}
		height := func(x, z float64) float64 {
			n, c := p.Normal, p.Centroid
			return c[1] - (n[0]*(x-c[0])+n[2]*(z-c[2]))/n[1]
		}
		got := false
		for j := int(math.Floor(bb.Min[1] / sample)); float64(j)*sample < bb.Max[1]; j++ {
			for i := int(math.Floor(bb.Min[0] / sample)); float64(i)*sample < bb.Max[0]; i++ {
				x, z := (float64(i)+0.5)*sample, (float64(j)+0.5)*sample
				if !inConvex(pts, x, z) {
					continue
				}
				got = true
				k := key{i, j, p.RegionID}
				if seen[k] {
					continue
				}
				seen[k] = true
				r := Rect{Min: [2]float64{float64(i) * sample, float64(j) * sample}, Max: [2]float64{float64(i+1) * sample, float64(j+1) * sample}}.intersect(bb)
				f.Cells = append(f.Cells, Cell{Rect: r, Y: height(x, z), Region: p.RegionID})
			}
		}
		if !got {
			c := p.Centroid
			r := Rect{Min: [2]float64{c[0] - sample/2, c[2] - sample/2}, Max: [2]float64{c[0] + sample/2, c[2] + sample/2}}.intersect(bb)
			if r.empty() {
				r = Rect{Min: [2]float64{c[0], c[2]}, Max: [2]float64{c[0], c[2]}}
			}
			f.Cells = append(f.Cells, Cell{Rect: r, Y: c[1], Region: p.RegionID})
		}
	}
	if len(f.Cells) == 0 {
		return nil, errors.New("vcams: the level has no walkable floor")
	}
	slices.SortStableFunc(f.Cells, func(a, b Cell) int {
		return cmp.Or(cmp.Compare(a.Rect.Min[1], b.Rect.Min[1]), cmp.Compare(a.Rect.Min[0], b.Rect.Min[0]), cmp.Compare(a.Region, b.Region), cmp.Compare(a.Y, b.Y))
	})
	f.dropRaised(sample, excludedColumns(nm, sample))
	f.finish()
	return f, nil
}

// dropRaised removes the regions raised over the floor beside them with no step or slope up to them and renumbers the others in order. The navigation mesh has no word on what lies between its polygons, so a gap within the floor's bounds counts as a slope too steep to walk, except in the open columns, where it left out a liquid at the given height.
func (f *Floor) dropRaised(sample float64, open map[[2]int]float64) {
	cells := make([]raised.Cell, len(f.Cells))
	lo, hi := [2]int{math.MaxInt, math.MaxInt}, [2]int{math.MinInt, math.MinInt}
	for i, c := range f.Cells {
		at := [2]int{int(math.Floor((c.Rect.Min[0] + c.Rect.Max[0]) / 2 / sample)), int(math.Floor((c.Rect.Min[1] + c.Rect.Max[1]) / 2 / sample))}
		cells[i] = raised.Cell{I: at[0], J: at[1], Y: c.Y, Surface: c.Region}
		for k := range at {
			lo[k], hi[k] = min(lo[k], at[k]), max(hi[k], at[k])
		}
	}
	step := raised.Step(scenescatter.DefaultNavMaxStep, scenescatter.DefaultNavMeshOptions().MaxSlopeDeg, sample)
	surfaces := raised.FromCells(cells, f.Regions, step, func(i, j int) bool {
		_, left := open[[2]int{i, j}]
		return i >= lo[0] && i <= hi[0] && j >= lo[1] && j <= hi[1] && !left
	})
	if len(open) > 0 {
		surfaces.AddShores(cells, func(i, j int) (float64, bool) {
			y, ok := open[[2]int{i, j}]
			return y, ok
		})
	}
	under := surfaces.Under()
	kept := make([]int, f.Regions)
	n := 0
	for id := range kept {
		kept[id] = -1
		if under[id] == 0 {
			kept[id] = n
			n++
		}
	}
	if n == 0 || n == f.Regions {
		return
	}
	f.Regions = n
	f.Cells = slices.DeleteFunc(f.Cells, func(c Cell) bool { return kept[c.Region] < 0 })
	for i := range f.Cells {
		f.Cells[i].Region = kept[f.Cells[i].Region]
	}
}

// excludedColumns are the grid squares of sample metres whose middle lies on a surface nm left out, with the height of the highest.
func excludedColumns(nm *scenescatter.NavMeshData, sample float64) map[[2]int]float64 {
	out := map[[2]int]float64{}
	for _, loop := range nm.Excluded {
		pts := make([][2]float64, len(loop))
		bb := emptyRect()
		y := 0.0
		for k, v := range loop {
			y += v[1] / float64(len(loop))
			pts[k] = [2]float64{v[0], v[2]}
			bb = bb.union(Rect{Min: pts[k], Max: pts[k]})
		}
		for j := int(math.Floor(bb.Min[1] / sample)); float64(j)*sample < bb.Max[1]; j++ {
			for i := int(math.Floor(bb.Min[0] / sample)); float64(i)*sample < bb.Max[0]; i++ {
				if inConvex(pts, (float64(i)+0.5)*sample, (float64(j)+0.5)*sample) {
					if h, ok := out[[2]int{i, j}]; !ok || y > h {
						out[[2]int{i, j}] = y
					}
				}
			}
		}
	}
	return out
}

// inConvex reports whether (x, z) lies in the convex polygon pts, of either winding.
func inConvex(pts [][2]float64, x, z float64) bool {
	sign := 0.0
	for k := range pts {
		a, b := pts[k], pts[(k+1)%len(pts)]
		c := (b[0]-a[0])*(z-a[1]) - (b[1]-a[1])*(x-a[0])
		if math.Abs(c) < 1e-12 {
			continue
		}
		if sign == 0 {
			sign = math.Copysign(1, c)
		} else if c*sign < 0 {
			return false
		}
	}
	return true
}

// FloorFromMap is m's walkable tiles in world pixels, each region the tiles joined side by side.
func FloorFromMap(m *spawnwaves.Map) (*Floor, error) {
	if m == nil || m.Width == 0 || m.Height == 0 {
		return nil, errors.New("vcams: the map is empty")
	}
	f := &Floor{Dim: Dim2D}
	label := make([]int, m.Width*m.Height)
	for i := range label {
		label[i] = -1
	}
	for y := range m.Height {
		for x := range m.Width {
			if !m.Walkable(x, y) || label[y*m.Width+x] >= 0 {
				continue
			}
			id := f.Regions
			f.Regions++
			stack := [][2]int{{x, y}}
			label[y*m.Width+x] = id
			for len(stack) > 0 {
				t := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					nx, ny := t[0]+d[0], t[1]+d[1]
					if m.Walkable(nx, ny) && label[ny*m.Width+nx] < 0 {
						label[ny*m.Width+nx] = id
						stack = append(stack, [2]int{nx, ny})
					}
				}
			}
		}
	}
	for y := range m.Height {
		for x := range m.Width {
			if id := label[y*m.Width+x]; id >= 0 {
				x0, y0 := m.OriginX+float64(x)*m.TileWidth, m.OriginY+float64(y)*m.TileHeight
				f.Cells = append(f.Cells, Cell{Rect: Rect{Min: [2]float64{x0, y0}, Max: [2]float64{x0 + m.TileWidth, y0 + m.TileHeight}}, Region: id})
			}
		}
	}
	if len(f.Cells) == 0 {
		return nil, errors.New("vcams: the map has no walkable tile")
	}
	grid := pathfind.NewBoolGrid(m.Width, m.Height)
	for y := range m.Height {
		for x := range m.Width {
			grid.SetWalkable(x, y, m.Walkable(x, y))
		}
	}
	astar := pathfind.NewAStar()
	smooth := pathfind.GridPathOptions{CellWidth: float32(m.TileWidth), CellHeight: float32(m.TileHeight), Radius: float32(0.45 * min(m.TileWidth, m.TileHeight))}
	f.route = func(a, b [3]float64) [][3]float64 {
		tile := func(p [3]float64) pathfind.Cell {
			return pathfind.Cell{Col: int(math.Floor((p[0] - m.OriginX) / m.TileWidth)), Row: int(math.Floor((p[2] - m.OriginY) / m.TileHeight))}
		}
		cells, _, ok := astar.Find(grid, tile(a), tile(b))
		if !ok {
			return nil
		}
		pts := pathfind.SmoothGridPath(grid, cells, smooth)
		if len(pts) < 2 {
			return nil
		}
		out := [][3]float64{a}
		for _, q := range pts[1 : len(pts)-1] {
			out = append(out, [3]float64{m.OriginX + float64(q.X), 0, m.OriginY + float64(q.Y)})
		}
		return append(out, b)
	}
	f.finish()
	return f, nil
}
