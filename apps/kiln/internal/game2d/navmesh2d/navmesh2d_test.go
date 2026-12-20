package navmesh2d

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind/navbake"
	"github.com/nsgo-dev/nsgo/core"
)

func rect(x0, y0, x1, y1 float32) []core.Point {
	return []core.Point{{X: core.Points(x0), Y: core.Points(y0)}, {X: core.Points(x1), Y: core.Points(y0)}, {X: core.Points(x1), Y: core.Points(y1)}, {X: core.Points(x0), Y: core.Points(y1)}}
}

// TestIslandsAndLongestPath bakes a large room and a small one apart: the large one is the first island, the longest path from its corner ends in its far half, and the preview is drawn about 1024 pixels wide.
func TestIslandsAndLongestPath(t *testing.T) {
	src := navbake.Source{Outlines: [][]core.Point{rect(0, 0, 100, 40), rect(120, 0, 140, 20)}}
	r, err := Bake(src, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Islands) != 2 || IslandArea(r.Nav, r.Islands[0]) <= IslandArea(r.Nav, r.Islands[1]) {
		t.Fatalf("islands %v, want the large room first", r.Islands)
	}
	if c := Centroid(r.Nav, r.Islands[1][0]); c.X < 120 {
		t.Errorf("the second island lies at %v, want the small room", c)
	}
	path, ok := LongestPath(r.Nav, core.Point{X: 1, Y: 1})
	if !ok || len(path) < 2 || path[len(path)-1].X < 50 {
		t.Fatalf("longest path %v", path)
	}
	if path[0].X < 2 || path[0].Y < 2 {
		t.Errorf("the path starts at %v, want the start moved onto the mesh, the radius from the walls", path[0])
	}
	img := Preview([4]float64{0, 0, 140, 40}, []Shape{{Points: [][2]float64{{0, 0}, {140, 0}, {140, 40}, {0, 40}}}}, r.Nav, path)
	if w := img.Bounds().Dx(); w < 1024 || w > 1050 {
		t.Errorf("preview %d pixels wide", w)
	}
	rep := r.Report("level.navmesh.yaml")
	if rep.Polygons != r.Nav.PolygonCount() || rep.Islands != 2 || rep.Radius != 2 || rep.Doors != 0 {
		t.Errorf("report %+v", rep)
	}
}

// TestBakePrecision bakes a level far past the 65536 units navbake's default precision holds, on a coarser grid, and refuses a negative or huge radius.
func TestBakePrecision(t *testing.T) {
	r, err := Bake(navbake.Source{Outlines: [][]core.Point{rect(0, 0, 100000, 50000)}}, 8)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := navbake.Parse(r.YAML); err != nil || len(r.Islands) != 1 {
		t.Fatalf("parse %v, %d islands", err, len(r.Islands))
	}
	for _, radius := range []float64{-1, MaxRadius + 1} {
		if _, err := Bake(navbake.Source{Outlines: [][]core.Point{rect(0, 0, 10, 10)}}, radius); err == nil {
			t.Errorf("radius %v baked", radius)
		}
	}
}
