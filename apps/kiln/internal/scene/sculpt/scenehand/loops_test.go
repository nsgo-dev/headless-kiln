package scenehand

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestLoops bends a finger of eight long quads at its middle: the rings round the joint keep it round and closed, and stay within the triangles there are.
func TestLoops(t *testing.T) {
	const round, r, long = 8, 1.0, 8.0
	var m render3d.Mesh
	for k := range round {
		s, c := math.Sincos(2 * math.Pi * float64(k) / round)
		for _, x := range []float32{0, long} {
			m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: float32(r * c), Z: float32(r * s)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: float32(c), Z: float32(s)})
		}
		a, b := uint32(2*k), uint32(2*((k+1)%round))
		m.Indices = append(m.Indices, a, a+1, b, b, a+1, b+1)
	}
	joint := []Joint{{At: math3d.Vec3{X: long / 2}, Along: math3d.Vec3{X: 1}, R: r}}
	got := Loops(m, joint, 800)
	if n := len(got.Indices) / 3; n <= 40 || n > 800 {
		t.Fatalf("%d triangles", n)
	}
	if len(m.Indices) != 6*round {
		t.Error("the mesh it was given changed")
	}
	edges := map[[2]uint32]int{}
	for i, a := range got.Indices {
		b := got.Indices[i-i%3+(i+1)%3]
		edges[[2]uint32{a, b}]++
		p, q := got.Positions[a], got.Positions[b]
		if mid := p.Add(q).Scale(.5); mid.Sub(joint[0].At).Len() < loopReach*r && math.Abs(float64(p.X-q.X)) > loopEvery*r*1.001 {
			t.Errorf("an edge %g long runs past the joint at %v", p.X-q.X, mid)
		}
	}
	open := 0
	for e, n := range edges {
		if n != 1 {
			t.Errorf("edge %v is there %d times", e, n)
		}
		if edges[[2]uint32{e[1], e[0]}] == 0 {
			open++
		}
	}
	if open != 2*round {
		t.Errorf("%d open edges, want the %d of its ends", open, 2*round)
	}
	for _, p := range got.Positions {
		if d := math.Hypot(float64(p.Y), float64(p.Z)); d < .9*r || d > 1.05*r {
			t.Errorf("%v lies %g off the axis", p, d)
		}
	}
	if n := len(Loops(m, joint, 24).Indices) / 3; n > 24 {
		t.Errorf("%d triangles of at most 24", n)
	}
}

// TestEven turns the diagonal of a flat kite to the short one and leaves that of a roof along its ridge.
func TestEven(t *testing.T) {
	for _, c := range []struct {
		lift  float32
		turns bool
	}{{0, true}, {1.5, false}} {
		m := render3d.Mesh{
			Positions: []math3d.Vec3{{X: -2, Z: c.lift}, {X: 2, Z: c.lift}, {Y: 1}, {Y: -1}},
			Indices:   []uint32{0, 1, 2, 1, 0, 3},
		}
		for _, p := range m.Positions {
			m.Normals = append(m.Normals, math3d.Vec3{Y: p.Y * c.lift, Z: 1}.Norm())
		}
		even(&m, func(math3d.Vec3) bool { return true })
		ridge := false
		for i, a := range m.Indices {
			ridge = ridge || a == 0 && m.Indices[i-i%3+(i+1)%3] == 1
		}
		if ridge == c.turns {
			t.Errorf("lifted by %g: the diagonal turned is %v, want %v", c.lift, !ridge, c.turns)
		}
	}
}
