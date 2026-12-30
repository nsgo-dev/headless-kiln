package cadcore

import (
	"math"
	"math/rand/v2"
	"testing"
)

// TestInsideMatchesWindingNumber holds Inside to WindingNumber's answer at points in, on and around closed, open, inverted, self-intersecting and torn meshes, and to far fewer solid angles than the mesh has triangles.
func TestInsideMatchesWindingNumber(t *testing.T) {
	sphere := func() *PolyMesh {
		m, err := Sphere(2, 48, 24)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	meshes := map[string]*PolyMesh{"closed": sphere()}
	inverted := sphere()
	inverted.FlipWinding()
	meshes["inverted"] = inverted
	open := sphere()
	open.Faces = open.Faces[:len(open.Faces)*2/3]
	meshes["open"] = open
	crossing, second := sphere(), sphere()
	second.Transform(Mat4Translate(Vec3{X: 1.5}))
	crossing.Merge(second)
	meshes["self-intersecting"] = crossing
	torn := sphere()
	r := rand.New(rand.NewPCG(1, 2))
	for i := range torn.Verts {
		torn.Verts[i].Y += 0.05 * r.Float64()
	}
	kept := torn.Faces[:0]
	for i, f := range torn.Faces {
		if i%3 != 0 {
			kept = append(kept, f)
		}
	}
	torn.Faces = kept
	meshes["torn"] = torn
	for name, m := range meshes {
		_, tris := meshToCSGTris(m, 0, newPointWelder(csgWeldEps))
		b := NewTriBVH(tris)
		check := func(p Vec3) bool {
			got, w := b.Inside(p), b.WindingNumber(p)
			if got != (w > 0.5) {
				t.Errorf("%s: Inside(%v) = %v, winding number %v", name, p, got, w)
			}
			return got
		}
		in, n := 0, 0
		for range 2000 {
			p := Vec3{X: -2.2 + 6*r.Float64(), Y: -2.2 + 4.4*r.Float64(), Z: -2.2 + 4.4*r.Float64()}
			if n++; check(p) {
				in++
			}
		}
		if name != "inverted" && (in == 0 || in == n) {
			t.Errorf("%s: %d of %d points inside", name, in, n)
		}
		// Points on a corner, on a face, and just off it on both sides.
		for i := 0; i < len(tris); i += 7 {
			tr := &tris[i]
			c := tr.V[0].Add(tr.V[1]).Add(tr.V[2]).Scale(1.0 / 3.0)
			check(tr.V[0])
			check(c)
			for _, d := range []float64{1e-9, 1e-6, 1e-3} {
				check(c.Add(tr.Normal.Scale(d)))
				check(c.Sub(tr.Normal.Scale(d)))
			}
		}
	}
	// The caps a point sums are far smaller than the mesh.
	_, tris := meshToCSGTris(meshes["closed"], 0, newPointWelder(csgWeldEps))
	b := NewTriBVH(tris)
	b.Inside(Vec3{})
	for ni, c := range b.caps {
		if c.ok && ni > 0 && float64(len(c.edges)) > 8*math.Sqrt(float64(len(tris))) {
			t.Errorf("node %d has a cap of %d edges for a mesh of %d triangles", ni, len(c.edges), len(tris))
		}
	}
	if !b.caps[0].ok || len(b.caps[0].edges) != 0 {
		t.Errorf("the closed mesh has %d open edges", len(b.caps[0].edges))
	}
}

// TestInsideOfMatchesInside holds the inside test that spreads from triangle to triangle to one test a triangle, for the pieces of a sphere against a torus and a sphere that cross it, whose answers change along the seam, and against one that hides wholly in it.
func TestInsideOfMatchesInside(t *testing.T) {
	ball, err := Sphere(2, 64, 32)
	if err != nil {
		t.Fatal(err)
	}
	ring, err := Torus(2, 0.6, 60, 24)
	if err != nil {
		t.Fatal(err)
	}
	second, small := ball.Clone(), ball.Clone()
	second.Transform(Mat4Translate(Vec3{X: 1.3, Y: 0.4}))
	small.Transform(Mat4Scale(Vec3{0.4, 0.4, 0.4}))
	for name, other := range map[string]*PolyMesh{"torus": ring, "sphere": second, "small sphere": small} {
		w := newPointWelder(csgWeldEps)
		tris, _ := meshToCSGTris(ball, 0, w)
		_, others := meshToCSGTris(other, 1, w)
		b := NewTriBVH(others)
		if !b.closedSurface() {
			t.Fatalf("%s: not closed", name)
		}
		edges, edgesOf := triEdges(tris, len(w.pts))
		in, got := 0, insideOf(tris, b, w, edges.len(), edgesOf)
		for i, tr := range tris {
			c := w.pts[tr.V[0]].Add(w.pts[tr.V[1]]).Add(w.pts[tr.V[2]]).Scale(1.0 / 3.0)
			want := b.WindingNumber(c) > 0.5
			if got(i) != want {
				t.Errorf("%s: triangle %d inside %v, want %v", name, i, !want, want)
			}
			if want {
				in++
			}
		}
		if (in == 0) != (name == "small sphere") {
			t.Errorf("%s: %d of %d triangles inside", name, in, len(tris))
		}
	}
}
