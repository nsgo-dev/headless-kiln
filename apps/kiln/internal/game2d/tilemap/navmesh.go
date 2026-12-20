package tilemap

import (
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind/navbake"
	"github.com/nsgo-dev/nsgo/core"
)

// DoorMarker is the kind of the plan's door markers, whose cells NavSource tags as doors.
const DoorMarker = "door"

// NavSource is the map as the source of a navigation mesh, in pixels of the map's frame: the map's area as the outline (a parallelogram on an orthogonal or isometric map, every cell on a staggered or hexagonal one, whose edges are ragged), the collision shapes as obstacles, and each door marker's open cells as a region of area pathfind.NavAreaDoor with flags walk and door, so a game can close it with NavMesh.SetPolygonFlags. A wang-corner map's door covers the four quarter cells around the corner it marks.
func (m *Map) NavSource() navbake.Source {
	var src navbake.Source
	switch m.Grid.Orientation {
	case Orthogonal, Isometric:
		w, h := float64(m.Width), float64(m.Height)
		src.Outlines = [][]core.Point{navPoints([][2]float64{m.latticePoint(0, 0), m.latticePoint(w, 0), m.latticePoint(w, h), m.latticePoint(0, h)})}
	default:
		for y := range m.SolidHeight {
			for x := range m.SolidWidth {
				src.Outlines = append(src.Outlines, navPoints(m.CellPolygon(x, y)))
			}
		}
	}
	for _, r := range m.Collision {
		src.Obstacles = append(src.Obstacles, navPoints(m.CollisionPolygon(r)))
	}
	for _, c := range m.doorCells() {
		src.Regions = append(src.Regions, navbake.AreaPolygon{
			Polygon: navPoints(m.CellPolygon(c[0], c[1])),
			Area:    pathfind.NavAreaDoor,
			Flags:   pathfind.NavFlagWalk | pathfind.NavFlagDoor,
		})
	}
	return src
}

// doorCells are the open collision cells of the door markers, in marker order, each once.
func (m *Map) doorCells() [][2]int {
	var out [][2]int
	seen := map[[2]int]bool{}
	add := func(x, y int) {
		c := [2]int{x, y}
		if x < 0 || y < 0 || x >= m.SolidWidth || y >= m.SolidHeight || m.Solid[y*m.SolidWidth+x] || seen[c] {
			return
		}
		seen[c] = true
		out = append(out, c)
	}
	for _, mk := range m.Markers {
		if mk.Kind != DoorMarker {
			continue
		}
		x, y := mk.Cell[0], mk.Cell[1]
		if m.Unit == 1 {
			add(x, y)
			continue
		}
		// A wang-corner plan cell is a tile's corner, held by the quarter cells 2x-1 to 2x and 2y-1 to 2y.
		for _, j := range []int{2*y - 1, 2 * y} {
			for _, i := range []int{2*x - 1, 2 * x} {
				add(i, j)
			}
		}
	}
	return out
}

// NavBounds is the box the map's cells span in pixels of the map's frame: min x, min y, max x, max y.
func (m *Map) NavBounds() [4]float64 {
	b := [4]float64{}
	first := true
	for y := range m.SolidHeight {
		for x := range m.SolidWidth {
			for _, p := range m.CellPolygon(x, y) {
				if first {
					b, first = [4]float64{p[0], p[1], p[0], p[1]}, false
				}
				b = [4]float64{min(b[0], p[0]), min(b[1], p[1]), max(b[2], p[0]), max(b[3], p[1])}
			}
		}
	}
	return b
}

func navPoints(pts [][2]float64) []core.Point {
	out := make([]core.Point, len(pts))
	for i, p := range pts {
		out[i] = core.Point{X: core.Points(p[0]), Y: core.Points(p[1])}
	}
	return out
}
