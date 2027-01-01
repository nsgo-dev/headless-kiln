package cadcore

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// A ray parallel to a slab of a box and starting exactly on that face lies in the slab for every t, so the box test must not reject it, and one beside the slab must still miss.
func TestRayHitsBoxOnAParallelFace(t *testing.T) {
	negZero := math.Copysign(0, -1)
	bb := BBox{Min: Vec3{X: 1}, Max: Vec3{X: 2, Y: 1, Z: 1}}
	cases := []struct {
		name string
		o, d Vec3
		want bool
	}{
		{"on the high face", Vec3{Y: 1, Z: 0.5}, Vec3{X: 1}, true},
		{"on the low face, negative zero", Vec3{Z: 0.5}, Vec3{X: 1, Y: negZero}, true},
		{"beside the slab", Vec3{Y: 1.5, Z: 0.5}, Vec3{X: 1}, false},
	}
	for _, c := range cases {
		inv := Vec3{X: safeInv(c.d.X), Y: safeInv(c.d.Y), Z: safeInv(c.d.Z)}
		if got := rayHitsBox(c.o, inv, bb, 1e-9, 10); got != c.want {
			t.Errorf("%s: rayHitsBox = %v, want %v", c.name, got, c.want)
		}
	}
}

// Raycast finds a triangle whose edge lies on the face of its box that the ray starts on and runs parallel to.
func TestTriBVHRaycastOnAParallelFace(t *testing.T) {
	v := [3]Vec3{{X: 1, Y: 1, Z: -1}, {X: 1, Y: 1, Z: 1}, {X: 1}}
	b := NewTriBVH([]BVHTri{{V: v, Normal: Vec3{X: 1}, Bounds: BBox{Min: Vec3{X: 1, Z: -1}, Max: Vec3{X: 1, Y: 1, Z: 1}}}})
	hit := b.Raycast(Vec3{Y: 1, Z: 0.5}, Vec3{X: 1}, 1e-9, 10)
	if !hit.Hit || math.Abs(hit.Dist-1) > 1e-12 {
		t.Errorf("Raycast = hit %v at %v, want a hit at 1", hit.Hit, hit.Dist)
	}
}

// After finds what QueryBox finds, in the same order, less the triangles of the same part, before the one asked for or turned another way.
func TestFacingIndexAfter(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3, 4))
	tris, part := make([]BVHTri, 3000), make([]int32, 3000)
	for i := range tris {
		// Patches of parts lying on axis-aligned and slanted planes, as a model of boxes has them.
		n := Vec3{}
		switch rnd.IntN(4) {
		case 0:
			n.X = 1
		case 1:
			n.Y = -1
		case 2:
			n.Z = 1
		default:
			n = Vec3{X: rnd.Float64() - .5, Y: rnd.Float64() - .5, Z: .2}.Norm()
		}
		at := Vec3{X: 4 * rnd.Float64(), Y: 4 * rnd.Float64(), Z: 4 * rnd.Float64()}
		bb := EmptyBBox()
		for k := range tris[i].V {
			tris[i].V[k] = at.Add(Vec3{X: rnd.Float64() * .4, Y: rnd.Float64() * .4, Z: rnd.Float64() * .4})
			bb.Expand(tris[i].V[k])
		}
		tris[i].Normal, tris[i].Bounds, tris[i].Index = n, bb, i
		part[i] = int32(at.X) + 4*int32(at.Y*2)/3
	}
	b := NewTriBVH(tris)
	f := NewFacingIndex(b, part)
	const eps, turn = .01, .05
	found := 0
	for i := range tris {
		var want []int
		for _, j := range b.QueryBox(tris[i].Bounds, eps, nil) {
			n, m := tris[i].Normal, tris[j].Normal
			if j > i && part[j] != part[i] && math.Abs(n.X-m.X) <= turn && math.Abs(n.Y-m.Y) <= turn && math.Abs(n.Z-m.Z) <= turn {
				want = append(want, j)
			}
		}
		got := f.After(i, eps, turn, nil)
		if !slices.Equal(got, want) {
			t.Fatalf("triangle %d: %v, want %v", i, got, want)
		}
		found += len(got)
	}
	if found < 100 {
		t.Errorf("only %d pairs", found)
	}
}
