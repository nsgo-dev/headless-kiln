package scenemesh

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestSubdivideSkinBlendsParentCorners checks a lone triangle, whose corners Loop subdivision keeps and whose edges are open borders: each edge vertex takes the even blend of its edge's corner influences and the corners keep their own.
func TestSubdivideSkinBlendsParentCorners(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	ps := &scenemodel.PartSkin{
		Joints:  [][4]uint16{{3, 0, 0, 0}, {1, 0, 0, 0}, {2, 5, 0, 0}},
		Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 0.5, Y: 0.5}},
	}
	sm, _, out, err := SubdivideSkinnedPart(m, 1, ps, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Joints) != len(sm.Positions) || len(out.Weights) != len(sm.Positions) {
		t.Fatalf("subdivided skin has %d/%d entries for %d vertices", len(out.Joints), len(out.Weights), len(sm.Positions))
	}
	type infl map[uint16]float32
	get := func(v int) infl {
		r := infl{}
		ws := [4]float32{out.Weights[v].X, out.Weights[v].Y, out.Weights[v].Z, out.Weights[v].W}
		for k, j := range out.Joints[v] {
			if ws[k] > 0 {
				r[j] += ws[k]
			}
		}
		return r
	}
	find := func(p math3d.Vec3) int {
		best, bd := -1, float32(math.Inf(1))
		for i, q := range sm.Positions {
			if d := q.Sub(p).LenSq(); d < bd {
				best, bd = i, d
			}
		}
		return best
	}
	// A plane keeps its corners and puts edge vertices on the edge midpoints.
	for _, c := range []struct {
		at   math3d.Vec3
		want infl
	}{
		{math3d.Vec3{}, infl{3: 1}},
		{math3d.Vec3{X: 0.5}, infl{3: 0.5, 1: 0.5}},
		{math3d.Vec3{X: 0.5, Y: 0.5}, infl{1: 0.5, 2: 0.25, 5: 0.25}},
		{math3d.Vec3{Y: 0.5}, infl{3: 0.5, 2: 0.25, 5: 0.25}},
	} {
		got := get(find(c.at))
		if len(got) != len(c.want) {
			t.Errorf("vertex at %v: influences %v, want %v", c.at, got, c.want)
			continue
		}
		for j, w := range c.want {
			if math.Abs(float64(got[j]-w)) > 1e-5 {
				t.Errorf("vertex at %v: influences %v, want %v", c.at, got, c.want)
				break
			}
		}
	}
}
