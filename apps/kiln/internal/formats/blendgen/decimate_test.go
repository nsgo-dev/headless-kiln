package blendgen

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// decimateClose bounds the objects of testdata/decimate_b52 whose decimation kiln does not match exactly: how many faces kiln's may have more or fewer than Blender's, and how far apart, in object units, the two surfaces may lie (the larger of each mesh's farthest vertex from the other's surface).
var decimateClose = map[string]struct {
	faces int
	dist  float64
}{
	// Planar: Blender keeps some vertices between two faces, or on a curved face's boundary, that kiln dissolves (Suzanne keeps 446 vertices to kiln's 467 on the same faces), and breaks ties between equal angles its own way.
	"PlanarMonkey":     {faces: 0, dist: 0.02},
	"PlanarSphereTies": {faces: 2, dist: 0.001},
	// Un-Subdivide: Blender also removes the centres of subdivided triangles and n-gons and finds grids in meshes that were not subdivided.
	"UnsubIco":      {faces: 20, dist: 0.06},
	"UnsubCylinder": {faces: 24, dist: 0.001},
	"UnsubMonkey":   {faces: 25, dist: 0.12},
	// Collapse: kiln's quadric collapses leave Blender's triangle count but pick their own edges and places, and pair fewer triangles into quads than Blender.
	"CollapseSphere":   {faces: 0, dist: 0.075},
	"CollapseMonkey":   {faces: 0, dist: 0.075},
	"CollapseQuads":    {faces: 80, dist: 0.015},
	"CollapseSymmetry": {faces: 1, dist: 0.055},
	"CollapseGroup":    {faces: 0, dist: 0.12},
}

// TestDecimateMatchesBlender evaluates the Decimate modifier on every object of testdata/decimate_b52, holding the exact ones to Blender's vertices (within 1e-4) and faces, both up to their order, and the others to decimateClose.
func TestDecimateMatchesBlender(t *testing.T) {
	raw, err := readGzip("testdata/decimate_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]struct {
		Match     string
		Positions [][3]float64
		Polygons  [][]int32
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/decimate_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		w, ok := want[o.Name]
		if !ok {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := Decimate(o, o.Mesh, o.Modifiers[0])
			if err != nil {
				t.Fatal(err)
			}
			if w.Match == "exact" {
				if err := sameMeshUnordered(m, w.Positions, w.Polygons); err != nil {
					t.Fatal(err)
				}
				return
			}
			bound, ok := decimateClose[o.Name]
			if !ok {
				t.Fatal("no bound for a close match")
			}
			dist := math.Max(meshToSurface(m.Positions, w.Positions, w.Polygons, nil), meshToSurface(blendPositions(w.Positions), floatPositions(m.Positions), nil, m))
			t.Logf("%d faces, Blender %d; %d vertices, Blender %d; surfaces at most %.4f apart", m.Faces(), len(w.Polygons), len(m.Positions), len(w.Positions), dist)
			if d := m.Faces() - len(w.Polygons); d > bound.faces || -d > bound.faces {
				t.Errorf("%d faces, Blender %d", m.Faces(), len(w.Polygons))
			}
			if dist > bound.dist {
				t.Errorf("surfaces %.4f apart, more than %.4f", dist, bound.dist)
			}
		})
	}
	if seen != len(want) {
		t.Errorf("the fixture has %d of the %d objects golden records", seen, len(want))
	}
}

// TestDecimateUnsupported holds the Decimate settings kiln does not evaluate, Planar's All Boundaries, to errors the importer reports.
func TestDecimateUnsupported(t *testing.T) {
	data, err := os.ReadFile("testdata/decimate_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		if !strings.HasPrefix(o.Name, "Unsupported") {
			continue
		}
		seen++
		if _, err := Decimate(o, o.Mesh, o.Modifiers[0]); err == nil {
			t.Errorf("%s: no error", o.Name)
		}
	}
	if seen != 1 {
		t.Fatalf("%d unsupported objects, want 1", seen)
	}
}

// sameMeshUnordered reports how m differs from the mesh of positions and faces, matching vertices by position and faces by their corners from any first one.
func sameMeshUnordered(m *blend.Mesh, positions [][3]float64, faces [][]int32) error {
	if len(m.Positions) != len(positions) || m.Faces() != len(faces) {
		return fmt.Errorf("%d vertices and %d faces, want %d and %d", len(m.Positions), m.Faces(), len(positions), len(faces))
	}
	to := make([]int32, len(m.Positions))
	taken := make([]bool, len(positions))
	for v, p := range m.Positions {
		to[v] = -1
		for i, q := range positions {
			if !taken[i] && math.Abs(float64(p[0])-q[0]) <= 1e-4 && math.Abs(float64(p[1])-q[1]) <= 1e-4 && math.Abs(float64(p[2])-q[2]) <= 1e-4 {
				to[v], taken[i] = int32(i), true
				break
			}
		}
		if to[v] < 0 {
			return fmt.Errorf("vertex %d at %v is not one of Blender's", v, p)
		}
	}
	key := func(loop []int32) string {
		s := slices.Index(loop, slices.Min(loop))
		return fmt.Sprint(append(slices.Clone(loop[s:]), loop[:s]...))
	}
	count := map[string]int{}
	for _, f := range faces {
		count[key(f)]++
	}
	for f := range m.Faces() {
		a, b := m.Face(f)
		loop := make([]int32, b-a)
		for i, v := range m.CornerVerts[a:b] {
			loop[i] = to[v]
		}
		k := key(loop)
		if count[k] == 0 {
			return fmt.Errorf("face %d %v is not one of Blender's", f, loop)
		}
		count[k]--
	}
	return nil
}

func blendPositions(p [][3]float64) [][3]float32 {
	out := make([][3]float32, len(p))
	for i, q := range p {
		out[i] = [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
	}
	return out
}

func floatPositions(p [][3]float32) [][3]float64 {
	out := make([][3]float64, len(p))
	for i, q := range p {
		out[i] = [3]float64{float64(q[0]), float64(q[1]), float64(q[2])}
	}
	return out
}

// meshToSurface is the greatest distance from a point of from to the surface of the faces over positions, fanned from their first corners, or of mesh's triangles when mesh is set.
func meshToSurface(from [][3]float32, positions [][3]float64, faces [][]int32, mesh *blend.Mesh) float64 {
	var tris [][3]vec3
	if mesh != nil {
		for f := range mesh.Faces() {
			for _, t := range mesh.Triangles(f) {
				tris = append(tris, [3]vec3{f64(mesh.Positions[mesh.CornerVerts[t[0]]]), f64(mesh.Positions[mesh.CornerVerts[t[1]]]), f64(mesh.Positions[mesh.CornerVerts[t[2]]])})
			}
		}
	} else {
		for _, f := range faces {
			for i := 1; i+1 < len(f); i++ {
				tris = append(tris, [3]vec3{positions[f[0]], positions[f[i]], positions[f[i+1]]})
			}
		}
	}
	worst := 0.0
	for _, p := range from {
		best := math.Inf(1)
		for _, t := range tris {
			best = math.Min(best, len3(sub3(f64(p), closestOnTri(f64(p), t[0], t[1], t[2]))))
		}
		worst = math.Max(worst, best)
	}
	return worst
}

// closestOnTri is the point of triangle abc nearest p (Ericson, Real-Time Collision Detection, 5.1.5).
func closestOnTri(p, a, b, c vec3) vec3 {
	ab, ac, ap := sub3(b, a), sub3(c, a), sub3(p, a)
	d1, d2 := dot3(ab, ap), dot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}
	bp := sub3(p, b)
	d3, d4 := dot3(ab, bp), dot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}
	if vc := d1*d4 - d3*d2; vc <= 0 && d1 >= 0 && d3 <= 0 {
		return add3(a, scale3(ab, d1/(d1-d3)))
	}
	cp := sub3(p, c)
	d5, d6 := dot3(ab, cp), dot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}
	if vb := d5*d2 - d1*d6; vb <= 0 && d2 >= 0 && d6 <= 0 {
		return add3(a, scale3(ac, d2/(d2-d6)))
	}
	if va := d3*d6 - d5*d4; va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		return add3(b, scale3(sub3(c, b), (d4-d3)/((d4-d3)+(d5-d6))))
	}
	vc, vb, va := d1*d4-d3*d2, d5*d2-d1*d6, d3*d6-d5*d4
	denom := 1 / (va + vb + vc)
	return add3(a, add3(scale3(ab, vb*denom), scale3(ac, vc*denom)))
}
