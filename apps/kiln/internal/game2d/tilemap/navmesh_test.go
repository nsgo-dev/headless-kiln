package tilemap

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind/navbake"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/navmesh2d"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// navRooms is two rooms joined by a door one tile wide, and a pocket no opening reaches.
var navRooms = []string{
	"############",
	"#@...#.....#",
	"#....D.....#",
	"#....#.....#",
	"############",
	"#..#########",
	"#..#########",
	"############",
}

// bakeParsed bakes m for radius and reads the file back with NSGo Game's own parser, which must give back the same bytes.
func bakeParsed(t *testing.T, m *Map, radius float64) (*navmesh2d.Result, *navbake.Mesh) {
	t.Helper()
	r, err := navmesh2d.Bake(m.NavSource(), radius)
	if err != nil {
		t.Fatal(err)
	}
	mesh, err := navbake.Parse(r.YAML)
	if err != nil {
		t.Fatalf("navbake.Parse: %v\n%s", err, r.YAML)
	}
	again, err := mesh.Encode()
	if err != nil || !bytes.Equal(again, r.YAML) {
		t.Fatalf("the parsed mesh encodes to other bytes (%v):\n%s\nwant\n%s", err, again, r.YAML)
	}
	if mesh.Version != navbake.FormatVersion || float64(mesh.Radius) != radius || len(mesh.Polygons) == 0 {
		t.Fatalf("mesh version %d radius %v with %d polygons", mesh.Version, mesh.Radius, len(mesh.Polygons))
	}
	return r, mesh
}

// TestNavmeshPaths bakes the rooms for an agent of radius 4 on 16-pixel tiles and searches the parsed mesh: a path runs from the player through the door to the far room and keeps the radius from every solid cell, the walled-off pocket has no path, the door polygons carry the door area and flags so a filter that excludes doors finds no way through, and the pocket is reported as an island.
func TestNavmeshPaths(t *testing.T) {
	const radius = 4
	m := build(t, fullTileset(tileset.Blob), gridPlan(t, navRooms...), Options{Layers: []string{Ground, Decor}})
	r, mesh := bakeParsed(t, m, radius)
	nav := mesh.NavMesh()
	centre := func(x, y int) core.Point {
		c := m.Centre(x, y)
		return core.Point{X: core.Points(c[0]), Y: core.Points(c[1])}
	}
	start, goal := centre(1, 1), centre(9, 2)
	path, ok := nav.FindPath(start, goal)
	if !ok || len(path) < 2 {
		t.Fatalf("no path from %v to %v", start, goal)
	}
	if path[0] != start || path[len(path)-1] != goal {
		t.Errorf("the path runs from %v to %v, want %v to %v", path[0], path[len(path)-1], start, goal)
	}
	near := math.Inf(1)
	for k := 1; k < len(path); k++ {
		a, b := path[k-1], path[k]
		n := int(math.Ceil(navmesh2d.PathLength(path[k-1:k+1]))) + 1
		for s := 0; s <= n; s++ {
			f := float64(s) / float64(n)
			p := [2]float64{float64(a.X) + f*float64(b.X-a.X), float64(a.Y) + f*float64(b.Y-a.Y)}
			for y := range m.SolidHeight {
				for x := range m.SolidWidth {
					if m.Solid[y*m.SolidWidth+x] {
						near = min(near, rectDistance(p, float64(x)*16, float64(y)*16, 16, 16))
					}
				}
			}
		}
	}
	if near < radius-1e-3 {
		t.Errorf("the path comes %.3f pixels from a wall, want at least the radius %d", near, radius)
	}
	if _, ok := nav.FindPath(start, centre(1, 5)); ok {
		t.Error("found a path into the walled-off pocket")
	}

	doors := 0
	for i, a := range mesh.PolygonAreas {
		if a == pathfind.NavAreaDoor {
			doors++
			if mesh.PolygonFlags[i] != pathfind.NavFlagWalk|pathfind.NavFlagDoor {
				t.Errorf("door polygon %d has flags %v", i, mesh.PolygonFlags[i])
			}
		}
	}
	if doors == 0 {
		t.Fatalf("no polygon carries the door area: %v", mesh.PolygonAreas)
	}
	if _, ok := nav.FindPathWithFilter(start, goal, pathfind.NavFilter{ExcludeFlags: pathfind.NavFlagDoor}); ok {
		t.Error("a filter excluding doors still found a path through the door")
	}

	ds := navmesh2d.Diagnostics(r, "-nav-radius")
	if len(r.Islands) != 2 || len(ds) != 1 || ds[0].Code != diag.CodeNavmeshIslands || ds[0].Severity != diag.Warning {
		t.Errorf("%d islands, diagnostics %+v; want the rooms and the pocket, reported", len(r.Islands), ds)
	}
}

// TestNavmeshRadiusClosesDoor widens the agent until it no longer fits the door one tile wide, which splits the rooms into islands of their own, and then until no room holds it, which leaves the mesh empty.
func TestNavmeshRadiusClosesDoor(t *testing.T) {
	m := build(t, fullTileset(tileset.Blob), gridPlan(t, navRooms...), Options{Layers: []string{Ground}})
	r, mesh := bakeParsed(t, m, 9)
	if len(r.Islands) != 3 {
		t.Errorf("%d islands at radius 9, want 3: the door is 16 pixels wide", len(r.Islands))
	}
	c := m.Centre(1, 1)
	g := m.Centre(9, 2)
	if _, ok := mesh.NavMesh().FindPath(core.Point{X: core.Points(c[0]), Y: core.Points(c[1])}, core.Point{X: core.Points(g[0]), Y: core.Points(g[1])}); ok {
		t.Error("an agent wider than the door went through it")
	}
	r, err := navmesh2d.Bake(m.NavSource(), 30)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := navbake.Parse(r.YAML); err != nil {
		t.Fatalf("the empty mesh does not parse: %v", err)
	}
	ds := navmesh2d.Diagnostics(r, "-nav-radius")
	if len(ds) != 1 || ds[0].Code != diag.CodeNavmeshEmpty || ds[0].Severity != diag.Error {
		t.Errorf("diagnostics %+v, want navmesh-empty", ds)
	}
}

// TestNavmeshEveryGrid bakes a plan on every grid, and with a wang-corner tileset, twice: both bakes give the same bytes, navbake.Parse reads them, and no polygon's middle lies in a solid cell.
func TestNavmeshEveryGrid(t *testing.T) {
	cases := grids()
	cases = append(cases, struct {
		g  Grid
		ts *Tileset
	}{Grid{Orientation: Orthogonal}, fullTileset(tileset.WangCorner)}, struct {
		g  Grid
		ts *Tileset
	}{Grid{Orientation: Isometric}, isoTileset(tileset.WangCorner)})
	for _, c := range cases {
		name := string(c.g.Orientation) + "-" + c.g.StaggerAxis + c.g.StaggerIndex + "-" + string(c.ts.Layout)
		t.Run(name, func(t *testing.T) {
			m := build(t, c.ts, gridPlan(t, navRooms...), Options{Grid: c.g})
			r, mesh := bakeParsed(t, m, 1)
			again, err := navmesh2d.Bake(m.NavSource(), 1)
			if err != nil || !bytes.Equal(again.YAML, r.YAML) {
				t.Fatalf("a second bake differs (%v)", err)
			}
			nav := mesh.NavMesh()
			for i := range nav.PolygonCount() {
				p := navmesh2d.Centroid(nav, i)
				for y := range m.SolidHeight {
					for x := range m.SolidWidth {
						if m.Solid[y*m.SolidWidth+x] && insideConvex(m.CellPolygon(x, y), [2]float64{float64(p.X), float64(p.Y)}) {
							t.Fatalf("polygon %d's middle %v lies in solid cell %d,%d", i, p, x, y)
						}
					}
				}
			}
			if len(r.Islands) < 2 {
				t.Errorf("%d islands, want the pocket apart", len(r.Islands))
			}
		})
	}
}

// rectDistance is the distance from p to the rectangle at x, y of size w by h, 0 inside it.
func rectDistance(p [2]float64, x, y, w, h float64) float64 {
	dx := max(x-p[0], 0, p[0]-(x+w))
	dy := max(y-p[1], 0, p[1]-(y+h))
	return math.Hypot(dx, dy)
}

// insideConvex reports whether p lies strictly inside the convex polygon poly, wound either way.
func insideConvex(poly [][2]float64, p [2]float64) bool {
	sign := 0
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		c := (b[0]-a[0])*(p[1]-a[1]) - (b[1]-a[1])*(p[0]-a[0])
		if math.Abs(c) < 1e-9 {
			return false
		}
		s := 1
		if c < 0 {
			s = -1
		}
		if sign != 0 && s != sign {
			return false
		}
		sign = s
	}
	return true
}
