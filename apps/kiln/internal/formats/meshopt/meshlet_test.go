package meshopt

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
)

// testSphere is an icosphere subdivided n times, its vertices shared.
func testSphere(n int) ([]uint32, [][3]float32) {
	t := (1 + math.Sqrt(5)) / 2
	raw := [][3]float64{{-1, t, 0}, {1, t, 0}, {-1, -t, 0}, {1, -t, 0}, {0, -1, t}, {0, 1, t}, {0, -1, -t}, {0, 1, -t}, {t, 0, -1}, {t, 0, 1}, {-t, 0, -1}, {-t, 0, 1}}
	idx := []uint32{0, 11, 5, 0, 5, 1, 0, 1, 7, 0, 7, 10, 0, 10, 11, 1, 5, 9, 5, 11, 4, 11, 10, 2, 10, 7, 6, 7, 1, 8, 3, 9, 4, 3, 4, 2, 3, 2, 6, 3, 6, 8, 3, 8, 9, 4, 9, 5, 2, 4, 11, 6, 2, 10, 8, 6, 7, 9, 8, 1}
	pos := raw
	for range n {
		mid := map[[2]uint32]uint32{}
		at := func(a, b uint32) uint32 {
			k := [2]uint32{min(a, b), max(a, b)}
			if v, ok := mid[k]; ok {
				return v
			}
			pos = append(pos, scale(add(pos[a], pos[b]), 0.5))
			mid[k] = uint32(len(pos) - 1)
			return mid[k]
		}
		var next []uint32
		for i := 0; i < len(idx); i += 3 {
			a, b, c := idx[i], idx[i+1], idx[i+2]
			ab, bc, ca := at(a, b), at(b, c), at(c, a)
			next = append(next, a, ab, ca, b, bc, ab, c, ca, bc, ab, bc, ca)
		}
		idx = next
	}
	out := make([][3]float32, len(pos))
	for i, p := range pos {
		out[i] = vec32(scale(p, 1/length(p)))
	}
	return idx, out
}

// testGrid is an n x n quad grid in the XZ plane facing +Y.
func testGrid(n int) ([]uint32, [][3]float32) {
	var pos [][3]float32
	for z := 0; z <= n; z++ {
		for x := 0; x <= n; x++ {
			pos = append(pos, [3]float32{float32(x), 0, float32(z)})
		}
	}
	var idx []uint32
	w := uint32(n + 1)
	for z := range uint32(n) {
		for x := range uint32(n) {
			a, b, c, d := z*w+x, z*w+x+1, (z+1)*w+x, (z+1)*w+x+1
			idx = append(idx, a, c, b, b, c, d)
		}
	}
	return idx, pos
}

// testSheet is a grid with a back face for every front face over the same vertices.
func testSheet(n int) ([]uint32, [][3]float32) {
	idx, pos := testGrid(n)
	m := len(idx)
	for i := 0; i < m; i += 3 {
		idx = append(idx, idx[i], idx[i+2], idx[i+1])
	}
	return idx, pos
}

func checkMeshlets(t *testing.T, name string, idx []uint32, pos [][3]float32, ms Meshlets, maxV, maxT int) {
	t.Helper()
	// Every input triangle, as an ordered corner triple, appears exactly once.
	want := map[[3]uint32]int{}
	for i := 0; i < len(idx); i += 3 {
		want[[3]uint32{idx[i], idx[i+1], idx[i+2]}]++
	}
	got := 0
	for mi, m := range ms.Meshlets {
		if m.VertexCount == 0 || int(m.VertexCount) > maxV || m.TriangleCount == 0 || int(m.TriangleCount) > maxT {
			t.Fatalf("%s: meshlet %d has %d vertices and %d triangles, limits %d/%d", name, mi, m.VertexCount, m.TriangleCount, maxV, maxT)
		}
		verts := ms.Vertices[m.VertexOffset : m.VertexOffset+m.VertexCount]
		seen := map[uint32]bool{}
		for _, v := range verts {
			if seen[v] {
				t.Fatalf("%s: meshlet %d lists vertex %d twice", name, mi, v)
			}
			seen[v] = true
		}
		referenced := make([]bool, len(verts))
		for k := range m.TriangleCount {
			var tri [3]uint32
			for c := range uint32(3) {
				l := ms.Triangles[m.TriangleOffset+3*k+c]
				if int(l) >= len(verts) {
					t.Fatalf("%s: meshlet %d local index %d out of %d", name, mi, l, len(verts))
				}
				referenced[l] = true
				tri[c] = verts[l]
			}
			want[tri]--
			if want[tri] < 0 {
				t.Fatalf("%s: triangle %v emitted more often than it occurs", name, tri)
			}
			got++
		}
		for l, ok := range referenced {
			if !ok {
				t.Fatalf("%s: meshlet %d vertex %d is unreferenced", name, mi, l)
			}
		}
		b := ComputeMeshletBounds(ms, m, pos)
		for _, v := range verts {
			if d := length(sub(vec64(pos[v]), vec64(b.Center))); d > float64(b.Radius) {
				t.Fatalf("%s: meshlet %d vertex %d at %g lies outside radius %g", name, mi, v, d, b.Radius)
			}
		}
	}
	if got != len(idx)/3 {
		t.Fatalf("%s: %d triangles in meshlets, want %d", name, got, len(idx)/3)
	}
}

func TestBuildMeshletsCoverageAndLimits(t *testing.T) {
	cases := []struct {
		name       string
		build      func() ([]uint32, [][3]float32)
		maxV, maxT int
		cone       float32
	}{
		{"sphere", func() ([]uint32, [][3]float32) { return testSphere(4) }, 64, 124, 0},
		{"sphere-cone", func() ([]uint32, [][3]float32) { return testSphere(4) }, 64, 124, 0.5},
		{"grid", func() ([]uint32, [][3]float32) { return testGrid(40) }, 64, 124, 0},
		{"grid-small", func() ([]uint32, [][3]float32) { return testGrid(17) }, 3, 4, 0},
		{"sheet", func() ([]uint32, [][3]float32) { return testSheet(20) }, 64, 124, 0.25},
		{"sheet-max", func() ([]uint32, [][3]float32) { return testSheet(20) }, 256, 512, 1},
	}
	for _, tc := range cases {
		idx, pos := tc.build()
		ms, err := BuildMeshlets(idx, pos, tc.maxV, tc.maxT, tc.cone)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		checkMeshlets(t, tc.name, idx, pos, ms, tc.maxV, tc.maxT)
	}
}

func TestBuildMeshletsFill(t *testing.T) {
	idx, pos := testSphere(4)
	ms, err := BuildMeshlets(idx, pos, 64, 124, 0)
	if err != nil {
		t.Fatal(err)
	}
	// A 64-vertex patch of a closed triangle mesh holds about 2*64 - perimeter triangles; greedy clustering should reach most of the triangle budget.
	tris := len(idx) / 3
	if lower := (tris + 123) / 124; len(ms.Meshlets) > lower*3/2 {
		t.Fatalf("%d meshlets for %d triangles, the triangle limit alone needs %d", len(ms.Meshlets), tris, lower)
	}
}

func TestBuildMeshletsDeterministic(t *testing.T) {
	idx, pos := testSheet(12)
	a, err := BuildMeshlets(idx, pos, 64, 124, 0.25)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := BuildMeshlets(idx, pos, 64, 124, 0.25)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two builds of one mesh differ")
	}
}

func TestBuildMeshletsRejectsBadLimits(t *testing.T) {
	idx, pos := testGrid(2)
	for _, l := range [][2]int{{2, 124}, {257, 124}, {64, 0}, {64, 126}, {64, 516}} {
		if _, err := BuildMeshlets(idx, pos, l[0], l[1], 0); err == nil {
			t.Fatalf("limits %v accepted", l)
		}
	}
	if _, err := BuildMeshlets(idx, pos, 64, 124, 1.5); err == nil {
		t.Fatal("cone weight 1.5 accepted")
	}
	if _, err := BuildMeshlets([]uint32{0, 1, 99}, pos, 64, 124, 0); err == nil {
		t.Fatal("out-of-range index accepted")
	}
}

func TestMeshletConesConservative(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	randDir := func() [3]float64 {
		for {
			d := [3]float64{rng.Float64()*2 - 1, rng.Float64()*2 - 1, rng.Float64()*2 - 1}
			if l := length(d); l > 0.1 && l <= 1 {
				return scale(d, 1/l)
			}
		}
	}
	for _, tc := range []struct {
		name  string
		build func() ([]uint32, [][3]float32)
	}{
		{"sphere", func() ([]uint32, [][3]float32) { return testSphere(4) }},
		{"grid", func() ([]uint32, [][3]float32) { return testGrid(30) }},
		{"sheet", func() ([]uint32, [][3]float32) { return testSheet(20) }},
	} {
		idx, pos := tc.build()
		ms, err := BuildMeshlets(idx, pos, 64, 124, 0.5)
		if err != nil {
			t.Fatal(err)
		}
		culled := 0
		for _, m := range ms.Meshlets {
			b := ComputeMeshletBounds(ms, m, pos)
			verts := ms.Vertices[m.VertexOffset : m.VertexOffset+m.VertexCount]
			tris := ms.Triangles[m.TriangleOffset : m.TriangleOffset+3*m.TriangleCount]
			axis := vec64(b.ConeAxis)
			for range 200 {
				// Orthographic: the view direction d sees a triangle's back when dot(n, d) >= 0.
				d := randDir()
				if dot(d, axis) >= float64(b.ConeCutoff) {
					culled++
					for k := 0; k < len(tris); k += 3 {
						p0, p1, p2 := vec64(pos[verts[tris[k]]]), vec64(pos[verts[tris[k+1]]]), vec64(pos[verts[tris[k+2]]])
						if n := cross(sub(p1, p0), sub(p2, p0)); length(n) > 0 && dot(n, d) < -1e-9*length(n) {
							t.Fatalf("%s: cone culls a meshlet for direction %v with a front-facing triangle", tc.name, d)
						}
					}
				}
				// Perspective: a camera at c sees a triangle's back when dot(p0 - c, n) >= 0.
				c := add(vec64(b.Center), scale(randDir(), float64(b.Radius)*(1+rng.Float64()*8)))
				toApex := sub(vec64(b.ConeApex), c)
				if l := length(toApex); l > 0 && dot(scale(toApex, 1/l), axis) >= float64(b.ConeCutoff) {
					culled++
					for k := 0; k < len(tris); k += 3 {
						p0, p1, p2 := vec64(pos[verts[tris[k]]]), vec64(pos[verts[tris[k+1]]]), vec64(pos[verts[tris[k+2]]])
						n := cross(sub(p1, p0), sub(p2, p0))
						if l := length(n); l > 0 && dot(sub(p0, c), n) < -1e-9*l {
							t.Fatalf("%s: apex test culls a meshlet seen from %v with a front-facing triangle", tc.name, c)
						}
					}
				}
			}
		}
		if culled == 0 {
			t.Fatalf("%s: no random view culled any meshlet", tc.name)
		}
	}
}

func TestMeshletConesTightOnSphere(t *testing.T) {
	idx, pos := testSphere(4)
	ms, err := BuildMeshlets(idx, pos, 64, 124, 0.25)
	if err != nil {
		t.Fatal(err)
	}
	sum := 0.0
	for _, m := range ms.Meshlets {
		b := ComputeMeshletBounds(ms, m, pos)
		if b.ConeCutoff >= 0.75 {
			t.Fatalf("sphere meshlet cone cutoff %g, want a tight cone under 0.75", b.ConeCutoff)
		}
		sum += float64(b.ConeCutoff)
	}
	if avg := sum / float64(len(ms.Meshlets)); avg > 0.5 {
		t.Fatalf("average sphere cone cutoff %g, want under 0.5", avg)
	}
}

func TestMeshletConeWeightSeparatesSheetSides(t *testing.T) {
	idx, pos := testSheet(20)
	// The front and back of the sheet share every vertex; only the cone weight keeps opposite faces in different meshlets.
	ms, err := BuildMeshlets(idx, pos, 64, 124, 1)
	if err != nil {
		t.Fatal(err)
	}
	cullable := 0
	for _, m := range ms.Meshlets {
		if ComputeMeshletBounds(ms, m, pos).ConeCutoff < 0.01 {
			cullable++
		}
	}
	if cullable*10 < len(ms.Meshlets)*9 {
		t.Fatalf("%d of %d sheet meshlets are single-sided", cullable, len(ms.Meshlets))
	}
}
