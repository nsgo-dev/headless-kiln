package authornormal

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mextCapBuilt returns a UV sphere whose vertices above y = 0.3 are masked, the kind of mask a sculptor paints to pull a helmet off a head.
func mextCapBuilt() (*scenemodel.Built, MaskExtractOptions) {
	b := makeBuiltFromParts(scenemodel.Part{Mesh: makeTestUVSphere(1, 24, 32)})
	p := &b.Drawables[0].Parts[0]
	w := make([]float64, len(p.Mesh.Positions))
	for i, v := range p.Mesh.Positions {
		if v.Y > 0.3 {
			w[i] = 1
		}
	}
	return b, MaskExtractOptions{
		Weights:   map[*scenemodel.Part][]float64{p: w},
		Threshold: DefaultMaskExtractThreshold,
		Smooth:    DefaultMaskExtractSmooth,
		Thickness: DefaultMaskExtractThickness,
		Offset:    DefaultMaskExtractOffset,
	}
}

func TestMaskExtractClosedShell(t *testing.T) {
	b, opts := mextCapBuilt()
	rep, err := MaskExtractBuilt(b, opts)
	if err != nil {
		t.Fatalf("MaskExtractBuilt: %v", err)
	}
	if rep.TrianglesExtracted == 0 || rep.TrianglesExtracted >= rep.TrianglesBefore {
		t.Fatalf("extracted %d of %d triangles, want a proper subset", rep.TrianglesExtracted, rep.TrianglesBefore)
	}
	if rep.BorderEdges == 0 || rep.RimQuads != rep.BorderEdges {
		t.Fatalf("border edges %d, rim quads %d: want a rim stitched along every border edge", rep.BorderEdges, rep.RimQuads)
	}
	m := b.Drawables[0].Parts[0].Mesh
	if boundary, nonManifold := meshPosManifoldStats(m); boundary != 0 || nonManifold != 0 {
		t.Fatalf("shell has %d boundary and %d non-manifold edges, want a closed 2-manifold", boundary, nonManifold)
	}
	if v := bevelSignedVolume(m); v <= 0 {
		t.Fatalf("shell signed volume %v, want positive (outward winding)", v)
	}
	for i, p := range m.Positions {
		r := math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z))
		if p.Y < 0.25 || r < 0.95 || r > 1+opts.Thickness*1.5 {
			t.Fatalf("vertex %d at %v (radius %.4f) is outside the masked cap or the shell over it", i, p, r)
		}
	}
}

func TestMaskExtractDeterministic(t *testing.T) {
	b1, o1 := mextCapBuilt()
	b2, o2 := mextCapBuilt()
	if _, err := MaskExtractBuilt(b1, o1); err != nil {
		t.Fatal(err)
	}
	if _, err := MaskExtractBuilt(b2, o2); err != nil {
		t.Fatal(err)
	}
	m1, m2 := b1.Drawables[0].Parts[0].Mesh, b2.Drawables[0].Parts[0].Mesh
	if !slices.Equal(m1.Positions, m2.Positions) || !slices.Equal(m1.Indices, m2.Indices) || !slices.Equal(m1.UVs, m2.UVs) {
		t.Fatal("two runs on the same input differ")
	}
}

func TestMaskExtractOpenSurfaceAndInvert(t *testing.T) {
	b, opts := mextCapBuilt()
	opts.Thickness = 0
	rep, err := MaskExtractBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	m := b.Drawables[0].Parts[0].Mesh
	if boundary, nonManifold := meshPosManifoldStats(m); boundary != 32 || nonManifold != 0 || rep.BorderEdges != 32 {
		t.Fatalf("open cap has %d boundary (report %d) and %d non-manifold edges, want one 32-edge loop", boundary, rep.BorderEdges, nonManifold)
	}

	bi, oi := mextCapBuilt()
	oi.Invert, oi.Thickness = true, 0
	ri, err := MaskExtractBuilt(bi, oi)
	if err != nil {
		t.Fatal(err)
	}
	if ri.TrianglesExtracted+rep.TrianglesExtracted >= rep.TrianglesBefore {
		t.Fatalf("cap %d + inverted %d triangles, want fewer than %d: the band straddling the threshold belongs to neither", rep.TrianglesExtracted, ri.TrianglesExtracted, rep.TrianglesBefore)
	}
	for _, p := range bi.Drawables[0].Parts[0].Mesh.Positions {
		if p.Y > 0.31 {
			t.Fatalf("inverted extract kept masked vertex %v", p)
		}
	}
}

// mextGrid returns an n x n grid of unit quads in the XZ plane, facing +Y, masked on the vertices where masked(x, z) holds.
func mextGrid(n int, masked func(x, z float32) bool) (*scenemodel.Built, MaskExtractOptions) {
	var m render3d.Mesh
	for z := 0; z <= n; z++ {
		for x := 0; x <= n; x++ {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Z: float32(z)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
		}
	}
	for z := range n {
		for x := range n {
			a := uint32(z*(n+1) + x)
			m.Indices = append(m.Indices, a, a+uint32(n+1), a+1, a+1, a+uint32(n+1), a+uint32(n+2))
		}
	}
	b := makeBuiltFromParts(scenemodel.Part{Mesh: m})
	p := &b.Drawables[0].Parts[0]
	w := make([]float64, len(m.Positions))
	for i, v := range m.Positions {
		if masked(v.X, v.Z) {
			w[i] = 1
		}
	}
	return b, MaskExtractOptions{Weights: map[*scenemodel.Part][]float64{p: w}, Threshold: 0.5}
}

// TestMaskExtractDropsBowtie masks two quads that touch only at a corner: solidifying both would stitch two rims to the corner's edge, so the extract keeps one fan and stays a closed shell.
func TestMaskExtractDropsBowtie(t *testing.T) {
	b, opts := mextGrid(6, func(x, z float32) bool {
		return (x >= 2 && x <= 3 && z >= 2 && z <= 3) || (x >= 3 && x <= 4 && z >= 3 && z <= 4)
	})
	opts.Thickness, opts.Offset = 0.1, 1
	rep, err := MaskExtractBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.TrianglesExtracted != 3 {
		t.Fatalf("extracted %d triangles, want the 4 of both quads less the one bow-tie fan", rep.TrianglesExtracted)
	}
	if boundary, nonManifold := meshPosManifoldStats(b.Drawables[0].Parts[0].Mesh); boundary != 0 || nonManifold != 0 {
		t.Fatalf("shell has %d boundary and %d non-manifold edges, want a closed 2-manifold", boundary, nonManifold)
	}
}

// TestMaskExtractSmoothsStaircase cuts a grid along its diagonal, which leaves a staircase border, and checks the relaxation pulls the border onto the diagonal.
func TestMaskExtractSmoothsStaircase(t *testing.T) {
	const n = 16
	grid := func() (*scenemodel.Built, MaskExtractOptions) {
		return mextGrid(n, func(x, z float32) bool { return x >= z })
	}
	// diagonalError is the mean deviation of the interior border vertices from the straight line x - z = c through them.
	diagonalError := func(b *scenemodel.Built) float64 {
		m := b.Drawables[0].Parts[0].Mesh
		sm := authorseamrepair.NewSeamMesh(m, nil, nil)
		pid := authormeshchair.BuildPositionIDs(sm.Positions)
		seen := map[uint32]bool{}
		var offs []float64
		for _, e := range authorsolidify.SolidFindBoundaryEdges(sm.Tris, pid) {
			for _, v := range []uint32{e.A, e.B} {
				p := m.Positions[v]
				if seen[pid[v]] || p.X < 2 || p.X > n-2 || p.Z < 2 || p.Z > n-2 {
					continue
				}
				seen[pid[v]] = true
				offs = append(offs, float64(p.X-p.Z)/math.Sqrt2)
			}
		}
		if len(offs) == 0 {
			t.Fatal("no diagonal border vertices")
		}
		var mean, dev float64
		for _, o := range offs {
			mean += o / float64(len(offs))
		}
		for _, o := range offs {
			dev += math.Abs(o-mean) / float64(len(offs))
		}
		return dev
	}
	b0, o0 := grid()
	if _, err := MaskExtractBuilt(b0, o0); err != nil {
		t.Fatal(err)
	}
	b1, o1 := grid()
	o1.Smooth = 8
	if _, err := MaskExtractBuilt(b1, o1); err != nil {
		t.Fatal(err)
	}
	if e0, e1 := diagonalError(b0), diagonalError(b1); e1 >= e0*0.5 {
		t.Fatalf("border distance from the diagonal %.4f after smoothing, %.4f before: want at least halved", e1, e0)
	}
}

func TestMaskExtractDropsUnmaskedParts(t *testing.T) {
	b, opts := mextCapBuilt()
	other := scene3d.NewNode("other")
	b.Drawables = append(b.Drawables, &scenemodel.Drawable{Object: "other", Node: other, Parts: []scenemodel.Part{{Mesh: makeTestUVSphere(0.5, 8, 8)}}})
	rep, err := MaskExtractBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Drawables) != 1 || rep.Parts != 1 {
		t.Fatalf("%d drawables and %d parts left, want only the masked one", len(b.Drawables), rep.Parts)
	}

	none, no := mextCapBuilt()
	no.Threshold = 1
	for _, w := range no.Weights {
		clear(w)
	}
	if _, err := MaskExtractBuilt(none, no); err == nil {
		t.Fatal("want an error when nothing is masked")
	}
}
