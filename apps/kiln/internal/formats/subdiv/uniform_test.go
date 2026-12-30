package subdiv

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// grid is an n by n sheet of quads with one of them split into two triangles and, with a hole, another left out.
func grid(n int32, hole bool) (Mesh, [][3]float64) {
	var p [][3]float64
	for y := range n + 1 {
		for x := range n + 1 {
			p = append(p, [3]float64{float64(x), float64(y), math.Sin(float64(x)) * math.Cos(2*float64(y))})
		}
	}
	m := Mesh{NumVerts: len(p), FaceOffsets: []int32{0}}
	face := func(vs ...int32) {
		m.CornerVerts = append(m.CornerVerts, vs...)
		m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
	}
	for y := range n {
		for x := range n {
			a := y*(n+1) + x
			b, c, d := a+1, a+n+2, a+n+1
			switch {
			case x == 1 && y == 1:
				face(a, b, c)
				face(a, c, d)
			case hole && x == 2 && y == 2:
			default:
				face(a, b, c, d)
			}
		}
	}
	return m, p
}

// TestUniformMatchesSurface checks Refine against the levels Surface refines, which are numbered alike, on closed, open, creased and mixed meshes, with and without the limit surface.
func TestUniformMatchesSurface(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	cubeMesh, cubeP := cube()
	sheet, sheetP := grid(5, true)
	creased, creasedP := grid(4, false)
	for i, v := range creased.CornerVerts {
		if i%7 == 0 {
			creased.Edges = append(creased.Edges, [2]int32{v, creased.CornerVerts[i+1]})
			creased.EdgeSharpness = append(creased.EdgeSharpness, []float64{0.4, 1.7, 2.5, Infinite}[rng.IntN(4)])
		}
	}
	creased.VertexSharpness = make([]float64, creased.NumVerts)
	creased.VertexSharpness[7], creased.VertexSharpness[12], creased.VertexSharpness[17] = 0.6, 1.5, Infinite
	for name, c := range map[string]struct {
		m Mesh
		p [][3]float64
	}{"cube": {cubeMesh, cubeP}, "sheet": {sheet, sheetP}, "creased": {creased, creasedP}} {
		for levels := 1; levels <= 4; levels++ {
			for _, limit := range []bool{false, true} {
				o := Options{Levels: levels, Limit: limit, Quality: 3}
				s, err := Subdivide(c.m, o)
				if err != nil {
					t.Fatal(err)
				}
				u, err := Refine(c.m, o)
				if err != nil {
					t.Fatal(err)
				}
				data := make([]float64, 3*len(c.p))
				for i, x := range c.p {
					copy(data[3*i:], x[:])
				}
				for i, l := range s.levels[:len(s.levels)-1] {
					data = l.vertex(s.levels[i+1], data, 3)
				}
				last := s.levels[len(s.levels)-1]
				if limit {
					data = last.limit(data, 3, true)
				}
				if got := s.levels[levels]; u.NumVerts != got.nv || !slices.Equal(u.Corners, got.fv) {
					t.Fatalf("%s level %d: the topology differs", name, levels)
				}
				for v, x := range u.Positions(c.p) {
					// OpenSubdiv keeps boundary corners where the isolation level left them; Uniform takes them to their limit.
					if limit && len(last.vertFaces(v)) == 1 {
						continue
					}
					if want := [3]float64(data[3*v : 3*v+3]); !near(x, want) {
						t.Fatalf("%s level %d limit %v: vertex %d at %v, want %v", name, levels, limit, v, x, want)
					}
				}
			}
		}
	}
}

// TestUniformLimitIsSettled checks that the limit surface does not depend on how often the mesh is refined, which the refined positions do: a cube's corners, creases and boundaries stay where level 1 puts them.
func TestUniformLimitIsSettled(t *testing.T) {
	cubeMesh, cubeP := cube()
	sheet, sheetP := grid(4, true)
	sheet.Edges, sheet.EdgeSharpness = [][2]int32{{10, 11}, {11, 12}, {12, 13}, {13, 14}}, []float64{Infinite, Infinite, Infinite, Infinite}
	for name, c := range map[string]struct {
		m Mesh
		p [][3]float64
	}{"cube": {cubeMesh, cubeP}, "sheet": {sheet, sheetP}} {
		var first [][3]float64
		for levels := 1; levels <= 6; levels++ {
			u, err := Refine(c.m, Options{Levels: levels, Limit: true, Quality: 3})
			if err != nil {
				t.Fatal(err)
			}
			p := u.Positions(c.p)
			if first == nil {
				first = p
			}
			for v := range first {
				if !near(p[v], first[v]) {
					t.Fatalf("%s: vertex %d at %v on level %d and %v on level 1", name, v, p[v], levels, first[v])
				}
			}
		}
	}
	// The corner's limit by hand: 1/(n(n+5)) of n*n itself, 4 its edge neighbours and 1 its face neighbours, n = 3.
	u, err := Refine(cubeMesh, Options{Levels: 1, Limit: true})
	if err != nil {
		t.Fatal(err)
	}
	if c, got := (9.0+4*1-1)/24, u.Positions(cubeP)[6]; !near(got, [3]float64{c, c, c}) {
		t.Errorf("cube corner at %v on the limit surface, want (%v, %v, %v)", got, c, c, c)
	}
}

// TestUniformLayout checks linear data and edge paths on a sheet split along a seam.
func TestUniformLayout(t *testing.T) {
	m, p := grid(4, false)
	u, err := Refine(m, Options{Levels: 3, Bilinear: true})
	if err != nil {
		t.Fatal(err)
	}
	// Give the faces of the sheet's upper half vertices of their own.
	corners := slices.Clone(m.CornerVerts)
	split := map[int32]int32{}
	vals := make([]float64, m.NumVerts)
	for v, x := range p {
		vals[v] = x[0] + 10*x[1]
	}
	first := int(m.FaceOffsets[8])
	for i := first; i < len(corners); i++ {
		v, ok := split[corners[i]]
		if !ok {
			v = int32(len(vals))
			split[corners[i]] = v
			vals = append(vals, vals[corners[i]]+100)
		}
		corners[i] = v
	}
	l := u.Split(corners, len(vals))
	mean := func(vals []float64, of []int32) float64 {
		s := 0.0
		for _, v := range of {
			s += vals[v]
		}
		return s / float64(len(of))
	}
	split1 := Interpolate(l, vals, mean)
	whole := Interpolate(&u.Layout, vals[:m.NumVerts], mean)
	if len(l.Corners) != len(u.Corners) {
		t.Fatalf("%d corners, want %d", len(l.Corners), len(u.Corners))
	}
	for c, v := range l.Corners {
		want := whole[u.Corners[c]]
		// Each corner makes sixteen quads.
		if c >= 64*first {
			want += 100
		}
		if math.Abs(split1[v]-want) > 1e-9 {
			t.Fatalf("corner %d is %v, want %v", c, split1[v], want)
		}
	}
	for e, ends := range u.levels[0].ev {
		path := u.EdgePath(int32(e))
		if len(path) != 9 {
			t.Fatalf("edge %d has %d vertices, want 9", e, len(path))
		}
		for i, v := range path {
			f := float64(i) / 8
			if want := vals[ends[0]]*(1-f) + vals[ends[1]]*f; math.Abs(whole[v]-want) > 1e-9 {
				t.Fatalf("vertex %d of edge %d has %v, want %v", i, e, whole[v], want)
			}
		}
	}
}

func TestRefineRefusesHugeMeshes(t *testing.T) {
	m, _ := grid(40, false)
	if _, err := Refine(m, Options{Levels: 10}); err == nil {
		t.Fatal("no error for a mesh of half a billion quads")
	}
}

func TestLimitDepth(t *testing.T) {
	for _, c := range []struct {
		corners, levels int
		deepest         float64
		want            int
	}{
		{24, 1, 0, 1}, {24, 1, 1.5, 2}, {24, 1, 9, 3}, {24, 5, 9, 5},
		// Creases on a mesh of a million quads do not refine it to tens of millions.
		{4 << 20, 1, 2.5, 2}, {8 << 20, 2, 9, 2},
	} {
		if got := limitDepth(c.corners, Options{Levels: c.levels, Quality: 3}, c.deepest); got != c.want {
			t.Errorf("%d corners, level %d, sharpness %v: depth %d, want %d", c.corners, c.levels, c.deepest, got, c.want)
		}
	}
}

// BenchmarkRefine takes a torus of 32,768 quads to 2.1 million on the limit surface.
func BenchmarkRefine(b *testing.B) {
	const n, k = 256, 128
	var p [][3]float64
	m := Mesh{NumVerts: n * k, FaceOffsets: []int32{0}}
	for i := range int32(n) {
		for j := range int32(k) {
			a, c := 2*math.Pi*float64(i)/n, 2*math.Pi*float64(j)/k
			r := 1 + 0.35*math.Cos(c)
			p = append(p, [3]float64{r * math.Cos(a), r * math.Sin(a), 0.35 * math.Sin(c)})
			i1, j1 := (i+1)%n, (j+1)%k
			m.CornerVerts = append(m.CornerVerts, i*k+j, i1*k+j, i1*k+j1, i*k+j1)
			m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
		}
	}
	for b.Loop() {
		u, err := Refine(m, Options{Levels: 3, Limit: true, Quality: 3})
		if err != nil {
			b.Fatal(err)
		}
		u.Positions(p)
	}
}
