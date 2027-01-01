package scenemesh

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// roughField is an n by n field of low hills covered with bumps four cells wide, finer than the triangles a twentieth of it is left with. It is shaded smooth where triangles meet at less than 30 degrees, so it has short hard edges all over.
func roughField(n int) render3d.Mesh {
	at := func(i, j int) math3d.Vec3 {
		x, z := 2*float64(i)/float64(n)-1, 2*float64(j)/float64(n)-1
		y := .12*math.Sin(3*x)*math.Cos(2.5*z) + .006*math.Sin(97*x+3*math.Sin(9*z))*math.Sin(89*z+2*math.Sin(11*x))
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}
	var flat render3d.Mesh
	for j := range n {
		for i := range n {
			for _, t := range [2][3][2]int{{{i, j}, {i, j + 1}, {i + 1, j}}, {{i + 1, j}, {i, j + 1}, {i + 1, j + 1}}} {
				a, b, c := at(t[0][0], t[0][1]), at(t[1][0], t[1][1]), at(t[2][0], t[2][1])
				face := b.Sub(a).Cross(c.Sub(a)).Norm()
				for _, p := range []math3d.Vec3{a, b, c} {
					flat.Indices = append(flat.Indices, uint32(len(flat.Positions)))
					flat.Positions, flat.Normals = append(flat.Positions, p), append(flat.Normals, face)
				}
			}
		}
	}
	fan := newCornerFans(len(flat.Indices))
	for _, e := range meshEdges(flat) {
		if e.faces == 2 && flat.Normals[e.at[0][0]].Dot(flat.Normals[e.at[1][0]]) > .866 {
			fan.join(e.at[0][0], e.at[1][0])
			fan.join(e.at[0][1], e.at[1][1])
		}
	}
	var m render3d.Mesh
	index := map[int32]uint32{}
	for c := range flat.Indices {
		r := fan.root(int32(c))
		v, ok := index[r]
		if !ok {
			v = uint32(len(m.Positions))
			index[r] = v
			m.Positions, m.Normals = append(m.Positions, flat.Positions[c]), append(m.Normals, math3d.Vec3{})
		}
		m.Normals[v] = m.Normals[v].Add(flat.Normals[c])
		m.Indices = append(m.Indices, v)
	}
	for i, n := range m.Normals {
		m.Normals[i] = n.Norm()
	}
	return m
}

// areaNormalError is the mean angle in degrees between the normal in the middle of each triangle of m and the average of src's face normals around it, over as much of src as the triangle covers.
func areaNormalError(src, m render3d.Mesh) float64 {
	sum, count := 0.0, 0.0
	for t := 0; t < len(m.Indices); t += 3 {
		var p, n [3]math3d.Vec3
		for k := range 3 {
			p[k], n[k] = m.Positions[m.Indices[t+k]], m.Normals[m.Indices[t+k]]
		}
		mid := p[0].Add(p[1]).Add(p[2]).Scale(1. / 3)
		area := p[1].Sub(p[0]).Cross(p[2].Sub(p[0])).Len() / 2
		var want math3d.Vec3
		for s := 0; s < len(src.Indices); s += 3 {
			a, b, c := src.Positions[src.Indices[s]], src.Positions[src.Indices[s+1]], src.Positions[src.Indices[s+2]]
			if d := a.Add(b).Add(c).Scale(1. / 3).Sub(mid); math.Pi*d.LenSq() < area {
				want = want.Add(b.Sub(a).Cross(c.Sub(a)))
			}
		}
		if want.LenSq() == 0 {
			continue
		}
		got := n[0].Add(n[1]).Add(n[2]).Norm()
		sum += math.Acos(min(float64(got.Dot(want.Norm())), 1)) * 180 / math.Pi
		count++
	}
	return sum / count
}

func hardEdges(m render3d.Mesh) int {
	n := 0
	for _, e := range meshEdges(m) {
		if e.faces == 2 && (!alike(m, e.at[0][0], e.at[1][0]) || !alike(m, e.at[0][1], e.at[1][1])) {
			n++
		}
	}
	return n
}

// TestReshadeRough checks that a rough surface decimated to a twentieth is shaded like the surface under it and has lost the creases that were short cracks.
func TestReshadeRough(t *testing.T) {
	src := roughField(120)
	m, err := render3d.SimplifyMesh(src, render3d.SimplifyOptions{Ratio: .05})
	if err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(m.Normals)
	got := ReshadeDecimated(src, m)
	if !slices.Equal(m.Normals, before) {
		t.Fatal("the decimated mesh was changed in place")
	}
	was, is := areaNormalError(src, m), areaNormalError(src, got)
	wasHard, isHard := hardEdges(m), hardEdges(got)
	t.Logf("%d of %d triangles: normals off by %.2f, were %.2f degrees; %d hard edges, were %d, source %d", len(m.Indices)/3, len(src.Indices)/3, is, was, isHard, wasHard, hardEdges(src))
	if is > .7*was {
		t.Errorf("normals are off by %.2f degrees, want clearly less than the %.2f before", is, was)
	}
	if isHard > wasHard/3 {
		t.Errorf("%d hard edges are left of %d", isHard, wasHard)
	}
	if again := ReshadeDecimated(src, m); !slices.Equal(again.Normals, got.Normals) {
		t.Error("two runs give different normals")
	}
}

// TestReshadeMachined checks that a turned part keeps the hard edges and the exact normals of its caps, and round sides.
func TestReshadeMachined(t *testing.T) {
	const seg, rings = 96, 24
	var src render3d.Mesh
	vertex := func(x, y, z float64, n math3d.Vec3) {
		src.Positions, src.Normals = append(src.Positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}), append(src.Normals, n)
	}
	round := func(s int) (float64, float64) {
		a := 2 * math.Pi * float64(s%seg) / seg
		return math.Cos(a), math.Sin(a)
	}
	for r := range rings + 1 {
		for s := range seg {
			c, w := round(s)
			vertex(c, float64(r)/rings, w, math3d.Vec3{X: float32(c), Z: float32(w)})
		}
	}
	for r := range uint32(rings) {
		for s := range uint32(seg) {
			a, b := r*seg+s, r*seg+(s+1)%seg
			src.Indices = append(src.Indices, a, a+seg, b, b, a+seg, b+seg)
		}
	}
	for _, y := range []float64{0, 1} {
		up := math3d.Vec3{Y: float32(2*y - 1)}
		mid := uint32(len(src.Positions))
		vertex(0, y, 0, up)
		for ring := 1; ring <= 8; ring++ {
			for s := range seg {
				c, w := round(s)
				f := float64(ring) / 8
				vertex(c*f, y, w*f, up)
			}
		}
		tri := func(a, b, c uint32) {
			if y == 0 {
				b, c = c, b
			}
			src.Indices = append(src.Indices, a, b, c)
		}
		for s := range uint32(seg) {
			n := (s + 1) % seg
			tri(mid, mid+1+n, mid+1+s)
			for ring := range uint32(7) {
				a, b := mid+1+ring*seg, mid+1+(ring+1)*seg
				tri(a+s, a+n, b+s)
				tri(a+n, b+n, b+s)
			}
		}
	}
	m, err := render3d.SimplifyMesh(src, render3d.SimplifyOptions{Ratio: .05})
	if err != nil {
		t.Fatal(err)
	}
	got := ReshadeDecimated(src, m)
	if was, is := hardEdges(m), hardEdges(got); is != was || was == 0 {
		t.Errorf("%d hard edges, were %d", is, was)
	}
	for i, n := range got.Normals {
		p := got.Positions[i]
		if math.Abs(float64(m.Normals[i].Y)) > .99 {
			if n != m.Normals[i] {
				t.Fatalf("the cap's normal at %v is %v, was %v", p, n, m.Normals[i])
			}
			continue
		}
		if d := float64(n.Dot(math3d.Vec3{X: p.X, Z: p.Z}.Norm())); d < .985 {
			t.Fatalf("the side's normal at %v is %v", p, n)
		}
	}
}

// TestReshadeLedge checks that a step of a rough surface, where the surface itself turns, keeps hard edges that cracks as short as its triangles lose.
func TestReshadeLedge(t *testing.T) {
	src := roughField(120)
	lift := func(x float32) float32 { return .5 * max(0, min(1, (x-.5)*60)) }
	lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
	for _, p := range src.Positions {
		lo, hi = min(lo, p.X), max(hi, p.X)
	}
	for i := range src.Positions {
		src.Positions[i].Y += lift((src.Positions[i].X-lo)/(hi-lo)) * (hi - lo)
	}
	flat, err := render3d.SimplifyMesh(roughField(120), render3d.SimplifyOptions{Ratio: .05})
	if err != nil {
		t.Fatal(err)
	}
	m, err := render3d.SimplifyMesh(src, render3d.SimplifyOptions{Ratio: .05})
	if err != nil {
		t.Fatal(err)
	}
	without, with := hardEdges(ReshadeDecimated(roughField(120), flat)), hardEdges(ReshadeDecimated(src, m))
	t.Logf("%d hard edges with a ledge, %d without", with, without)
	if with < without+8 {
		t.Errorf("%d hard edges are left of a surface with a ledge, %d of one without", with, without)
	}
}

// TestShadingError checks the error of a surface against itself and that reshading a decimation lowers it.
func TestShadingError(t *testing.T) {
	src := roughField(120)
	if deg, area := ShadingError(src, src); deg > .5 || !(area > 0) {
		t.Errorf("a surface is %.2f degrees off itself over %.3f", deg, area)
	}
	m, err := render3d.SimplifyMesh(src, render3d.SimplifyOptions{Ratio: .05})
	if err != nil {
		t.Fatal(err)
	}
	was, _ := ShadingError(src, m)
	is, _ := ShadingError(src, ReshadeDecimated(src, m))
	t.Logf("%.2f degrees, %.2f reshaded", was, is)
	if is < 2 || is > was {
		t.Errorf("the decimation is %.2f degrees off, %.2f reshaded", was, is)
	}
}

// TestMeshEdgesAgainstMap holds the edges to a map of them, on a surface that welds, one that does not and one whose edges three triangles share.
func TestMeshEdgesAgainstMap(t *testing.T) {
	field := roughField(24)
	fan := render3d.Mesh{}
	for i := range 40 {
		sin, cos := math.Sincos(float64(i%7) * .9)
		fan.Positions = append(fan.Positions, math3d.Vec3{}, math3d.Vec3{Y: 1}, math3d.Vec3{X: float32(cos), Z: float32(sin)})
		fan.Indices = append(fan.Indices, uint32(3*i), uint32(3*i+1+i%2), uint32(3*i+2-i%2))
	}
	for name, m := range map[string]render3d.Mesh{"field": field, "fan": fan} {
		type key [2]math3d.Vec3
		var order []key
		want := map[key][][2]int32{}
		first := map[math3d.Vec3]int{}
		for i, p := range m.Positions {
			if _, ok := first[p]; !ok {
				first[p] = i
			}
		}
		for c := range m.Indices {
			d := c + 1
			if c%3 == 2 {
				d = c - 2
			}
			p, q, at := m.Positions[m.Indices[c]], m.Positions[m.Indices[d]], [2]int32{int32(c), int32(d)}
			if p == q {
				continue
			}
			if first[p] > first[q] {
				p, q, at = q, p, [2]int32{int32(d), int32(c)}
			}
			if want[key{p, q}] == nil {
				order = append(order, key{p, q})
			}
			want[key{p, q}] = append(want[key{p, q}], at)
		}
		got := meshEdges(m)
		if len(got) != len(order) {
			t.Fatalf("%s: %d edges, want %d", name, len(got), len(order))
		}
		for i, e := range got {
			w := want[order[i]]
			if int(e.faces) != len(w) || !slices.Equal(e.at[:min(len(w), 2)], w[:min(len(w), 2)]) {
				t.Fatalf("%s: edge %d is %v, want %v", name, i, e, w)
			}
		}
	}
}
