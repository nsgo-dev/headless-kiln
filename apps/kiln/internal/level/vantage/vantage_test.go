package vantage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

func TestParseSource(t *testing.T) {
	for in, want := range map[string]string{"cameras": Cameras, "Playbounds": Playbounds, "navmesh": NavMesh, "navmesh:nav.json": NavMesh, "ground": Ground, "ground:-1.5": Ground, "1,2,3;4 5 6": Points, "eyes.txt": Points} {
		s, err := ParseSource(in)
		if err != nil || s.Kind != want {
			t.Errorf("%q: %+v %v, want %s", in, s, err, want)
		}
	}
	if s, _ := ParseSource("1,2,3;4 5 6"); len(s.Points) != 2 || s.Points[1] != [3]float64{4, 5, 6} {
		t.Errorf("inline points %v", s.Points)
	}
	if s, _ := ParseSource("ground:-1.5"); s.Height == nil || *s.Height != -1.5 {
		t.Errorf("ground height %v", s.Height)
	}
	for _, bad := range []string{"", "cameras:1", "ground:up", "navmesh:"} {
		if _, err := ParseSource(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestResolvePointsFiles(t *testing.T) {
	dir := t.TempDir()
	js := filepath.Join(dir, "eyes.json")
	txt := filepath.Join(dir, "eyes.txt")
	if err := os.WriteFile(js, []byte(`{"points": [[0, 1, 2], [3, 4, 5]]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txt, []byte("# eyes\n0,1,2\n6 7 8 # another\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var srcs []Source
	for _, f := range []string{js, txt, "ground:2"} {
		s, err := ParseSource(f)
		if err != nil {
			t.Fatal(err)
		}
		srcs = append(srcs, s)
	}
	r, err := Resolve(nil, srcs, Sampling{})
	if err != nil {
		t.Fatal(err)
	}
	// The point both files list is one viewpoint.
	if len(r.Eyes) != 3 || r.Ground == nil || *r.Ground != 2 {
		t.Errorf("resolved %+v", r)
	}
	if _, err := Resolve(nil, append(srcs, Source{Kind: Ground}), Sampling{}); err == nil {
		t.Error("two ground planes resolved")
	}
	if _, err := Resolve(nil, []Source{{Kind: Cameras}}, Sampling{}); err == nil {
		t.Error("cameras resolved without a scene")
	}
}

// TestSampleFloors holds the floor sampling to the grid points inside a polygon and its centroid, at every eye height, on the polygon's slope.
func TestSampleFloors(t *testing.T) {
	// A 4 x 2 m floor rising 1 m along +X, and a second region left out.
	nm := &scenescatter.NavMeshData{
		Vertices: [][3]float64{{0, 0, 0}, {4, 1, 0}, {4, 1, 2}, {0, 0, 2}, {10, 0, 0}, {11, 0, 0}, {11, 0, 1}},
		Polys: []scenescatter.NavPoly{
			{Vertices: []int{0, 1, 2, 3}, Centroid: [3]float64{2, 0.5, 1}, Normal: [3]float64{-0.2425, 0.9701, 0}, RegionID: 0},
			{Vertices: []int{4, 5, 6}, Centroid: [3]float64{10.67, 0, 0.33}, Normal: [3]float64{0, 1, 0}, RegionID: 1},
		},
	}
	pts := sampleFloors(nm, func(r int) bool { return r == 0 }, Sampling{Spacing: 2, Eyes: []float64{1, 2}})
	// The grid points x in {0, 2, 4} by z in {0, 2}, and the centroid, each at two heights.
	if len(pts) != 2*(6+1) {
		t.Fatalf("%d viewpoints: %v", len(pts), pts)
	}
	for _, p := range pts {
		floor := p[0] / 4
		if d := p[1] - floor; (d < 0.99 || d > 1.01) && (d < 1.99 || d > 2.01) {
			t.Errorf("viewpoint %v stands %g above the floor", p, d)
		}
		if p[0] > 5 {
			t.Errorf("viewpoint %v on the region left out", p)
		}
	}
}
