package scenelodshell

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"testing"
)

// point is a corner of a lathe's profile: its radius and height, and whether the surface turns sharply there.
type point struct {
	r, y  float64
	sharp bool
}

// shape collects a source mesh.
type shape struct{ Source }

func (s *shape) tri(part int32, at [3]Vec, n [3]Vec, uv [3][2]float64) {
	base := int32(len(s.Pos))
	s.Pos = append(s.Pos, at[:]...)
	s.Normals = append(s.Normals, n[:]...)
	s.UVs = append(s.UVs, uv[:]...)
	s.Tris = append(s.Tris, [3]int32{base, base + 1, base + 2})
	s.Parts = append(s.Parts, part)
}

// lathe adds the closed body the profile, from bottom to top, makes when turned around the axis through at in n sides, its ends closed with flat caps where they do not come to a point.
func (s *shape) lathe(at Vec, profile []point, n int) {
	spot := func(p point, i int) Vec {
		a := 2 * math.Pi * float64(i) / float64(n)
		return add(at, Vec{p.r * math.Cos(a), p.y, p.r * math.Sin(a)})
	}
	for k := range len(profile) - 1 {
		lo, hi := profile[k], profile[k+1]
		slope := unit(Vec{hi.y - lo.y, lo.r - hi.r})
		blend := func(k int, own Vec) Vec {
			if k <= 0 || k >= len(profile)-1 || profile[k].sharp {
				return own
			}
			a, b := profile[k-1], profile[k+1]
			return unit(Vec{b.y - a.y, a.r - b.r})
		}
		from, to := blend(k, slope), blend(k+1, slope)
		for i := range n {
			normal := func(m Vec, i int) Vec {
				a := 2 * math.Pi * float64(i) / float64(n)
				return Vec{m[0] * math.Cos(a), m[1], m[0] * math.Sin(a)}
			}
			u0, u1 := float64(i)/float64(n), float64(i+1)/float64(n)
			q := [4]Vec{spot(lo, i), spot(hi, i), spot(hi, i+1), spot(lo, i+1)}
			nq := [4]Vec{normal(from, i), normal(to, i), normal(to, i+1), normal(from, i+1)}
			uv := [4][2]float64{{u0, lo.y}, {u0, hi.y}, {u1, hi.y}, {u1, lo.y}}
			if hi.r > 0 {
				s.tri(0, [3]Vec{q[0], q[1], q[2]}, [3]Vec{nq[0], nq[1], nq[2]}, [3][2]float64{uv[0], uv[1], uv[2]})
			}
			if lo.r > 0 {
				s.tri(0, [3]Vec{q[0], q[2], q[3]}, [3]Vec{nq[0], nq[2], nq[3]}, [3][2]float64{uv[0], uv[2], uv[3]})
			}
		}
	}
	for end, p := range [2]point{profile[0], profile[len(profile)-1]} {
		if p.r == 0 {
			continue
		}
		down := Vec{0, float64(2*end - 1), 0}
		for i := 1; i+1 < n; i++ {
			t := [3]Vec{spot(p, 0), spot(p, i), spot(p, i+1)}
			if end == 1 {
				t[1], t[2] = t[2], t[1]
			}
			s.tri(0, t, [3]Vec{down, down, down}, [3][2]float64{})
		}
	}
}

// box adds a box between lo and hi whose edges are cut off by cut.
func (s *shape) box(lo, hi Vec, cut float64) {
	corner := func(a, sa, sb, sc int) Vec {
		// The corner's spot on the face square to axis a.
		at := [3]int{sa, sb, sc}
		var p Vec
		for k := range 3 {
			p[k] = lo[k] + cut
			if at[k] > 0 {
				p[k] = hi[k] - cut
			}
		}
		if at[a] > 0 {
			p[a] = hi[a]
		} else {
			p[a] = lo[a]
		}
		return p
	}
	center := scale(add(lo, hi), 0.5)
	face := func(ps ...Vec) {
		n := unit(cross(sub(ps[1], ps[0]), sub(ps[2], ps[0])))
		if dot(n, sub(mean(ps), center)) < 0 {
			reverse := make([]Vec, len(ps))
			for i := range ps {
				reverse[i] = ps[len(ps)-1-i]
			}
			ps, n = reverse, scale(n, -1)
		}
		for i := 1; i+1 < len(ps); i++ {
			s.tri(0, [3]Vec{ps[0], ps[i], ps[i+1]}, [3]Vec{n, n, n}, [3][2]float64{})
		}
	}
	at := func(a int, side [3]int) Vec { return corner(a, side[0], side[1], side[2]) }
	for a := range 3 {
		b, c := (a+1)%3, (a+2)%3
		for end := range 2 {
			var ring []Vec
			for _, q := range [4][2]int{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
				var side [3]int
				side[a], side[b], side[c] = end, q[0], q[1]
				ring = append(ring, at(a, side))
			}
			face(ring...)
		}
		if cut == 0 {
			continue
		}
		for _, q := range [4][2]int{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
			var from, to [3]int
			from[a], from[b], from[c] = 0, q[0], q[1]
			to = from
			to[a] = 1
			face(at(b, from), at(b, to), at(c, to), at(c, from))
		}
	}
	for m := range 8 {
		if cut > 0 {
			side := [3]int{m & 1, m >> 1 & 1, m >> 2 & 1}
			face(at(0, side), at(1, side), at(2, side))
		}
	}
}

// checkSolid fails t unless faces make a closed surface no farther than bound from s either way, each of its triangles near a surface of s that faces the same way and shaded about the way it faces.
func checkSolid(t *testing.T, s *Source, tris []int32, faces []Face, bound float64) {
	t.Helper()
	out := &Source{}
	for _, f := range faces {
		base := int32(len(out.Pos))
		for _, v := range f.V {
			out.Pos = append(out.Pos, v.Pos)
			w := 0.0
			for _, x := range v.Weight {
				w += x
			}
			if math.Abs(w-1) > 1e-6 {
				t.Fatalf("a corner blends weights of %g", w)
			}
			if n := unit(cross(sub(f.V[1].Pos, f.V[0].Pos), sub(f.V[2].Pos, f.V[0].Pos))); dot(n, v.Normal) < 0.3 {
				t.Errorf("a face at %v that faces %v is shaded as if it faced %v", v.Pos, n, v.Normal)
			}
		}
		out.Tris, out.Parts = append(out.Tris, [3]int32{base, base + 1, base + 2}), append(out.Parts, 0)
	}
	all := make([]int32, len(out.Tris))
	for i := range all {
		all[i] = int32(i)
	}
	if !out.Closed(all) {
		t.Error("the redrawn shell is open")
	}
	corners := func(s *Source, i int32) (Vec, Vec, Vec) {
		q := s.Tris[i]
		return s.Pos[q[0]], s.Pos[q[1]], s.Pos[q[2]]
	}
	// far is how far p lies from the triangles of s that face n's way, or from any for a zero n.
	far := func(s *Source, tris []int32, p, n Vec) float64 {
		best := math.Inf(1)
		for _, i := range tris {
			a, b, c := corners(s, i)
			if n == (Vec{}) || dot(n, unit(cross(sub(b, a), sub(c, a)))) > 0.3 {
				best = min(best, triDist(p, a, b, c))
			}
		}
		return best
	}
	for _, i := range all {
		a, b, c := corners(out, i)
		m := mean([]Vec{a, b, c})
		n := unit(cross(sub(b, a), sub(c, a)))
		if d := far(s, tris, m, n); d > bound {
			t.Errorf("the face at %v that faces %v lies %.4f from any surface that faces its way, want at most %.4f", m, n, d, bound)
		}
	}
	for _, i := range tris {
		a, b, c := corners(s, i)
		for _, p := range [2]Vec{a, mean([]Vec{a, b, c})} {
			if d := far(out, all, p, Vec{}); d > bound {
				t.Errorf("the source at %v lies %.4f from the redrawn shell, want at most %.4f", p, d, bound)
			}
		}
	}
}

var profiles = map[string][]point{
	"bolt":   {{0.1, 0, true}, {0.1, 0.05, true}, {0.06, 0.05, true}, {0.06, 0.2, true}},
	"cone":   {{0.5, 0, true}, {0.4, 0.3, false}, {0.3, 0.6, false}, {0.2, 0.9, false}, {0.1, 1.2, false}, {0, 1.5, true}},
	"flange": {{0.5, 0, true}, {0.5, 0.08, true}, {0.3, 0.08, true}, {0.3, 0.5, true}, {0.42, 0.5, true}, {0.42, 0.56, true}, {0.3, 0.56, true}, {0.3, 1, true}},
	"dome": func() []point {
		out := []point{{0.5, 0, true}}
		for i := range 12 {
			a := math.Pi / 2 * float64(i) / 12
			out = append(out, point{0.5 * math.Cos(a), 0.6 + 0.5*math.Sin(a), false})
		}
		return append(out, point{0, 1.1, false})
	}(),
	"vase": func() []point {
		out := []point{}
		for i := range 25 {
			y := float64(i) / 24
			out = append(out, point{0.25 + 0.12*math.Sin(2*math.Pi*y), y, i == 0 || i == 24})
		}
		return out
	}(),
}

// TestRingsRedraw holds a turned body to losing whole sides and rings: what comes out stays closed, faces the way the body did and keeps to the bound, with a good part of its triangles gone, and its normals follow its faces.
func TestRingsRedraw(t *testing.T) {
	run := func(name string, profile []point, textured bool, bound float64) {
		t.Run(fmt.Sprintf("%s-%v-%g", name, textured, bound), func(t *testing.T) {
			s := &shape{}
			s.lathe(Vec{0.2, -0.1, 0.4}, profile, 32)
			if !textured {
				s.UVs = nil
			}
			shells := s.Shells()
			if len(shells) != 1 || !s.Closed(shells[0]) {
				t.Fatalf("%s: %d shells, want a closed one", name, len(shells))
			}
			r := FindRings(&s.Source, shells[0])
			if r == nil {
				t.Fatalf("%s is no stack of rings", name)
			}
			fit, ok := r.At(context.Background(), Look{Bound: bound, Shape: 0.1, Front: r.Front()})
			if !ok || fit.Whole {
				t.Errorf("%s keeps its %d triangles at an error of %g", name, len(s.Tris), bound)
				return
			}
			faces := fit.Faces()
			if len(faces) != fit.Triangles || len(faces) > len(s.Tris)*7/10 {
				t.Errorf("%s has %d of %d triangles at an error of %g and says %d", name, len(faces), len(s.Tris), bound, fit.Triangles)
			}
			checkSolid(t, &s.Source, shells[0], faces, 1.25*bound)
			if again, _ := r.At(context.Background(), Look{Bound: bound, Shape: 0.1, Front: r.Front()}); !reflect.DeepEqual(again.Faces(), faces) {
				t.Errorf("%s comes out differently the second time", name)
			}
		})
	}
	for name, profile := range profiles {
		for _, textured := range []bool{false, true} {
			for _, bound := range []float64{0.004, 0.015, 0.04} {
				run(name, profile, textured, bound)
			}
		}
	}
}

// TestRingsKeepSharpSteps holds the steps of a flange to staying where they are, as sharp as they were.
func TestRingsKeepSharpSteps(t *testing.T) {
	s := &shape{}
	s.lathe(Vec{}, profiles["flange"], 32)
	s.UVs = nil
	r := FindRings(&s.Source, s.Shells()[0])
	fit, ok := r.At(context.Background(), Look{Bound: 0.03, Shape: 0.1})
	if !ok {
		t.Fatal("the flange does not fit")
	}
	for _, f := range fit.Faces() {
		for _, v := range f.V {
			near := math.Inf(1)
			for _, p := range profiles["flange"] {
				near = min(near, math.Abs(v.Pos[1]-p.y))
			}
			if near > 0.02 {
				t.Errorf("a ring lies at %.3f, off every step", v.Pos[1])
			}
		}
	}
}

// TestTorusRedraw holds a ring of rings to staying one.
func TestTorusRedraw(t *testing.T) {
	const n, m = 32, 12
	s := &shape{}
	at := func(i, j int) (Vec, Vec) {
		a, b := 2*math.Pi*float64(i%n)/n, 2*math.Pi*float64(j%m)/m
		dir := Vec{math.Cos(a), 0, math.Sin(a)}
		normal := add(scale(dir, math.Cos(b)), Vec{0, math.Sin(b), 0})
		return add(dir, scale(normal, 0.2)), normal
	}
	for i := range n {
		for j := range m {
			a, na := at(i, j)
			b, nb := at(i, j+1)
			c, nc := at(i+1, j+1)
			d, nd := at(i+1, j)
			s.tri(0, [3]Vec{a, b, c}, [3]Vec{na, nb, nc}, [3][2]float64{})
			s.tri(0, [3]Vec{a, c, d}, [3]Vec{na, nc, nd}, [3][2]float64{})
		}
	}
	s.UVs = nil
	shells := s.Shells()
	r := FindRings(&s.Source, shells[0])
	if r == nil {
		t.Fatal("the torus is no stack of rings")
	}
	fit, ok := r.At(context.Background(), Look{Bound: 0.06, Shape: 0.1})
	if !ok || fit.Triangles > len(s.Tris)/3 {
		t.Fatalf("the torus keeps %d of %d triangles", fit.Triangles, len(s.Tris))
	}
	checkSolid(t, &s.Source, shells[0], fit.Faces(), 0.075)
}

// TestTouchingBoxesStayApart holds two boxes that share an edge to staying two closed shells, and a bevelled one to coming down to the plain box it stands for.
func TestTouchingBoxesStayApart(t *testing.T) {
	s := &shape{}
	s.box(Vec{0, 0, 0}, Vec{1, 1, 1}, 0)
	s.box(Vec{1, 1, 0}, Vec{2, 2, 1}, 0)
	s.box(Vec{4, 0, 0}, Vec{5, 2, 3}, 0.05)
	s.UVs = nil
	shells := s.Shells()
	if len(shells) != 3 {
		t.Fatalf("%d shells, want 3", len(shells))
	}
	for i, sh := range shells {
		if want := []int{12, 12, 44}[i]; len(sh) != want || !s.Closed(sh) {
			t.Errorf("shell %d has %d triangles, closed %v, want %d of a closed one", i, len(sh), s.Closed(sh), want)
		}
	}
	b := FindBox(&s.Source, shells[2])
	if b == nil {
		t.Fatal("the bevelled box is no box")
	}
	if b.Error > 0.06 {
		t.Errorf("the plain box lies %.3f from the bevelled one", b.Error)
	}
	checkSolid(t, &s.Source, shells[2], b.Faces(0), 0.06)
	round := &shape{}
	round.lathe(Vec{}, profiles["vase"], 32)
	round.UVs = nil
	if FindBox(&round.Source, round.Shells()[0]) != nil {
		t.Error("a vase counts as a box")
	}
}

// TestRingsTextureStaysOnItsSide holds the faces of a coarse level to one side of the seam of a texture: a face that ran across it would show the whole texture squeezed into it.
func TestRingsTextureStaysOnItsSide(t *testing.T) {
	s := &shape{}
	s.lathe(Vec{}, profiles["vase"], 32)
	r := FindRings(&s.Source, s.Shells()[0])
	fit, ok := r.At(context.Background(), Look{Bound: 0.02, Shape: 0.1})
	if !ok {
		t.Fatal("the vase does not fit")
	}
	for _, f := range fit.Faces() {
		var u [3]float64
		capped := true
		for k, v := range f.V {
			for i, src := range v.Src {
				u[k] += v.Weight[i] * s.UVs[src][0]
			}
			capped = capped && math.Abs(v.Normal[1]) > 0.99
		}
		if span := max(u[0], u[1], u[2]) - min(u[0], u[1], u[2]); !capped && span > 0.35 {
			t.Errorf("a face covers %.2f of the texture's width", span)
		}
	}
}

// TestRingsStop holds a search that is called off to finding nothing, and the next one to finding what it would have without it.
func TestRingsStop(t *testing.T) {
	s := &shape{}
	s.lathe(Vec{}, profiles["vase"], 32)
	s.UVs = nil
	look := Look{Bound: 0.015, Shape: 0.1}
	want, _ := FindRings(&s.Source, s.Shells()[0]).At(context.Background(), look)
	r := FindRings(&s.Source, s.Shells()[0])
	stopped, stop := context.WithCancel(context.Background())
	stop()
	if _, ok := r.At(stopped, look); ok {
		t.Error("a search that is called off finds something")
	}
	if got, ok := r.At(context.Background(), look); !ok || !reflect.DeepEqual(got.Faces(), want.Faces()) {
		t.Errorf("after a search that was called off the vase comes out with %d triangles, want %d", got.Triangles, want.Triangles)
	}
}

// TestRingsLongHose holds a coiled hose of a thousand rings to a search that looks at a small part of the pairs of rings in it.
func TestRingsLongHose(t *testing.T) {
	const rings, sides = 1000, 16
	s := &shape{}
	at := func(k, i int) Vec {
		a, b := 2*math.Pi*float64(k)/100, 2*math.Pi*float64(i%sides)/sides
		out := Vec{math.Cos(a), 0, math.Sin(a)}
		return add(add(out, Vec{0, float64(k) / 200, 0}), scale(add(scale(out, math.Cos(b)), Vec{0, math.Sin(b), 0}), 0.1))
	}
	for k := range rings - 1 {
		for i := range sides {
			a, b, c, d := at(k, i), at(k, i+1), at(k+1, i+1), at(k+1, i)
			s.tri(0, [3]Vec{a, b, c}, [3]Vec{}, [3][2]float64{})
			s.tri(0, [3]Vec{a, c, d}, [3]Vec{}, [3][2]float64{})
		}
	}
	s.UVs, s.Normals = nil, nil
	r := FindRings(&s.Source, s.Shells()[0])
	if r == nil {
		t.Fatal("the hose is no stack of rings")
	}
	fit, ok := r.At(context.Background(), Look{Bound: 0.02, Shape: 0.1})
	if !ok || fit.Triangles > len(s.Tris)/8 {
		t.Fatalf("the hose keeps %d of %d triangles", fit.Triangles, len(s.Tris))
	}
	if pairs := len(r.nodes) * len(r.nodes) / 2; len(r.costs) > pairs/20 {
		t.Errorf("%d of the hose's %d pairs of rings are looked at", len(r.costs), pairs)
	}
}
