package sceneplume

import (
	"math"
	"testing"
)

// brick is the surface of a box from lo to hi.
func brick(lo, hi Vec) (tris [][3]Vec) {
	for a := range 3 {
		b, c := (a+1)%3, (a+2)%3
		for _, out := range []bool{false, true} {
			at := func(u, v bool) (p Vec) {
				p = lo
				if out {
					p[a] = hi[a]
				}
				if u {
					p[b] = hi[b]
				}
				if v {
					p[c] = hi[c]
				}
				return p
			}
			p, q, r, s := at(false, false), at(true, false), at(true, true), at(false, true)
			if !out {
				q, s = s, q
			}
			tris = append(tris, [3]Vec{p, q, r}, [3]Vec{p, r, s})
		}
	}
	return tris
}

// TestMeshBody measures a box made of triangles, off its faces, its edges and its corners, where the triangles that meet there disagree on the side.
func TestMeshBody(t *testing.T) {
	half := Vec{.3, .2, .1}
	b := MeshBody(brick(mul(half, -1), half))
	if b.Lo != mul(half, -1) || b.Hi != half {
		t.Errorf("the body goes from %v to %v", b.Lo, b.Hi)
	}
	for i := range 4000 {
		var p, over Vec
		in := math.Inf(-1)
		for a := range 3 {
			p[a] = (rnd(3, i, a) - .5) * 1.2
			d := math.Abs(p[a]) - half[a]
			over[a], in = max(d, 0), max(in, d)
		}
		want := norm(over)
		if in < 0 {
			want = in
		}
		if got := b.Solid(p); math.Abs(got-want) > 1e-9 {
			t.Fatalf("%v is %.6f m off the box, want %.6f", p, got, want)
		}
	}
}

// TestPieces grows crystals on a box of triangles and takes them apart: each is a closed body whose corners meet exactly, and more than half of it stands out of the box.
func TestPieces(t *testing.T) {
	b := MeshBody(brick(Vec{-.3, 0, -.3}, Vec{.3, .2, .3}))
	p := grown(t, Druse{Length: .12, At: &Vec{0, .2, 0}, Radius: .25, Most: 3000}, b)
	all := p.Pieces()
	if p.Triangles() > 3000 || len(all) != len(p.crystals) || len(all) < 40 {
		t.Errorf("%d pieces of %d crystals with %d triangles", len(all), len(p.crystals), p.Triangles())
	}
	edges, open := 0, 0
	for i, piece := range all {
		sides := map[[2]Vec]int{}
		for _, f := range piece {
			for k := range 3 {
				sides[[2]Vec{f[k], f[(k+1)%3]}]++
			}
		}
		for e := range sides {
			edges++
			if sides[[2]Vec{e[1], e[0]}] == 0 {
				open++
			}
		}
		g := p.crystals[i]
		if b.Solid(g.world(Vec{0, 0, g.long / 2})) < 0 {
			t.Errorf("crystal %d is half under", i)
		}
	}
	if open > 0 {
		t.Errorf("%d of %d edges are open", open, edges)
	}
}
