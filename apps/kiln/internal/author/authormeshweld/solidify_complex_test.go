package authormeshweld

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// makeSolidifyTJunction builds a floor of two quads, x in [-1,0] and [0,1], y in [-1,1] at z = 0 facing +Z, and a wall at x = 0, y in [-1,1], z in [0,1] facing +X, so the edge x = z = 0 is shared by three faces. Each panel has its own vertices, as a glTF export splits them.
func makeSolidifyTJunction() render3d.Mesh {
	var m render3d.Mesh
	panel := func(n math3d.Vec3, p [4]math3d.Vec3) {
		base := uint32(len(m.Positions))
		for i, q := range p {
			m.Positions = append(m.Positions, q)
			m.Normals = append(m.Normals, n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i & 1), Y: float32(i >> 1)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	panel(math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -1, Y: -1}, {X: 0, Y: -1}, {X: 0, Y: 1}, {X: -1, Y: 1}})
	panel(math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: 0, Y: -1}, {X: 1, Y: -1}, {X: 1, Y: 1}, {X: 0, Y: 1}})
	panel(math3d.Vec3{X: 1}, [4]math3d.Vec3{{Y: -1}, {Y: 1}, {Y: 1, Z: 1}, {Y: -1, Z: 1}})
	return m
}

// solidOpenEdges counts, over positions welded within the seam tolerance, the edges not used exactly twice in opposite directions.
func solidOpenEdges(m render3d.Mesh) int {
	pid := authormeshchair.BuildPositionIDs(m.Positions)
	uses := map[[2]uint32]int{}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		for k := range 3 {
			a, b := pid[m.Indices[i+k]], pid[m.Indices[i+(k+1)%3]]
			uses[[2]uint32{a, b}]++
		}
	}
	bad := 0
	for e, n := range uses {
		if n != 1 || uses[[2]uint32{e[1], e[0]}] != 1 {
			bad++
		}
	}
	return bad
}

func TestSolidifyComplexTJunctionUniformAndWatertight(t *testing.T) {
	const thick = 0.1
	in := makeSolidifyTJunction()
	opts := authorsolidify.DefaultSolidifyOptions()
	opts.Thickness = thick
	opts.Offset = 0
	opts.Complex = true
	out, rep, err := authorsolidify.SolidifyMesh(in, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.NonManifold != 1 || rep.RimCaps != 2 || rep.Mode != "complex" {
		t.Errorf("report %+v, want one non-manifold edge and a cap at each end in complex mode", rep)
	}
	if bad := solidOpenEdges(out); bad != 0 {
		t.Errorf("complex shell has %d open or non-manifold edges", bad)
	}

	// The first 6 triangles are the fronts of the input faces, the next 6 their backs: every corner lies half the thickness off its face's plane.
	faces := len(in.Indices) / 3
	for f := range 2 * faces {
		inN := in.Normals[in.Indices[3*(f%faces)]]
		want := thick / 2
		if f >= faces {
			want = -want
		}
		for k := range 3 {
			p := out.Positions[out.Indices[3*f+k]]
			d := float64(inN.X*p.X + inN.Y*p.Y + inN.Z*p.Z)
			if math.Abs(d-want) > 1e-5 {
				t.Errorf("triangle %d corner %d at %v lies %v off its plane, want %v", f, k, p, d, want)
			}
		}
	}

	// Floor 2 x 2 x 0.1 plus the wall above the floor's top, 2 x 0.1 x 0.95.
	if vol := solidSignedVolume(out); math.Abs(vol-0.59) > 1e-4 {
		t.Errorf("volume %v, want 0.59", vol)
	}

	// Simple mode leaves the three-face edge non-manifold.
	simple := opts
	simple.Complex = false
	sOut, _, err := authorsolidify.SolidifyMesh(in, simple)
	if err != nil {
		t.Fatal(err)
	}
	if solidOpenEdges(sOut) == 0 {
		t.Error("simple mode unexpectedly closed the T-junction; the test no longer shows the gap")
	}

	again, _, _ := authorsolidify.SolidifyMesh(makeSolidifyTJunction(), opts)
	if !slices.Equal(out.Positions, again.Positions) || !slices.Equal(out.Indices, again.Indices) || !slices.Equal(out.Normals, again.Normals) {
		t.Error("complex solidify is not deterministic")
	}
}

func TestSolidifyComplexClosedBoxAndPlane(t *testing.T) {
	const thick = 0.05
	opts := authorsolidify.DefaultSolidifyOptions()
	opts.Thickness = thick
	opts.Complex = true

	// A closed hard-edged box (offset -1, inward): every corner meets three planes, so the inner box is exactly smaller by the thickness and no rim is needed.
	box, rep, err := authorsolidify.SolidifyMesh(mwldMakeHardBox24(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.BoundaryEdges != 0 || rep.RimQuads != 0 || solidOpenEdges(box) != 0 {
		t.Errorf("box: %+v, open edges %d", rep, solidOpenEdges(box))
	}
	want := 1 - math.Pow(1-2*thick, 3)
	if vol := solidSignedVolume(box); math.Abs(vol-want) > 1e-4 {
		t.Errorf("box shell volume %v, want %v", vol, want)
	}

	// An open plane matches simple mode's watertight slab with rims.
	plane, prep, err := authorsolidify.SolidifyMesh(makeSolidifyFlatPlane(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if prep.RimQuads != 4 || solidOpenEdges(plane) != 0 {
		t.Errorf("plane: %+v, open edges %d", prep, solidOpenEdges(plane))
	}
	if vol := solidSignedVolume(plane); math.Abs(vol-thick) > 1e-5 {
		t.Errorf("plane volume %v, want %v", vol, thick)
	}
}
