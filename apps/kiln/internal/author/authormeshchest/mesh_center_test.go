package authormeshchest

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mctrMakeTestBoxBuilt constructs an asymmetric box in world space spanning:
// X: [2, 6] (width 4, mid 4), Y: [1, 5] (height 4, mid 3), Z: [-3, -1] (depth 2, mid -2),
// with an extra vertex cluster at (2, 1, -3) so vertex centroid differs from bounds midpoint.
func mctrMakeTestBoxBuilt(asymmetric bool) *scenemodel.Built {
	positions := []math3d.Vec3{
		{X: 2, Y: 1, Z: -3},
		{X: 6, Y: 1, Z: -3},
		{X: 6, Y: 5, Z: -3},
		{X: 2, Y: 5, Z: -3},
		{X: 2, Y: 1, Z: -1},
		{X: 6, Y: 1, Z: -1},
		{X: 6, Y: 5, Z: -1},
		{X: 2, Y: 5, Z: -1},
	}
	indices := []uint32{
		0, 1, 2, 0, 2, 3,
		4, 6, 5, 4, 7, 6,
		0, 4, 5, 0, 5, 1,
		3, 2, 6, 3, 6, 7,
	}
	if asymmetric {
		// Add four extra vertices near the min corner to pull the centroid toward (2, 1, -3).
		for range 4 {
			positions = append(positions, math3d.Vec3{X: 2, Y: 1, Z: -3})
		}
	}
	normals := make([]math3d.Vec3, len(positions))
	uvs := make([]math3d.Vec2, len(positions))
	for i := range positions {
		normals[i] = math3d.Vec3{Y: 1}
		uvs[i] = math3d.Vec2{X: float32(i) * 0.1, Y: 0.5}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "prop",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "crate",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.5, Z: 0.3, W: 1},
							Roughness: 0.8,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func mctrAssertClose(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %.6f, want %.6f (tol=%g)", label, got, want, tol)
	}
}

func TestMeshCenterAnchors(t *testing.T) {
	cases := []struct {
		anchor   string
		wantMinY float64
		wantMaxY float64
	}{
		{anchor: "bottom", wantMinY: 0, wantMaxY: 4},
		{anchor: "center", wantMinY: -2, wantMaxY: 2},
		{anchor: "top", wantMinY: -4, wantMaxY: 0},
		{anchor: "keep", wantMinY: 1, wantMaxY: 5},
	}

	for _, tc := range cases {
		t.Run(tc.anchor, func(t *testing.T) {
			b := mctrMakeTestBoxBuilt(false)
			opts := DefaultMeshCenterOptions()
			opts.Anchor = tc.anchor
			rep, err := CenterMeshBuilt(b, opts)
			if err != nil {
				t.Fatalf("CenterMeshBuilt(%s): %v", tc.anchor, err)
			}
			if rep.Anchor != tc.anchor || rep.Mode != "bounds" || rep.PrimitivesProcessed != 1 || rep.VerticesProcessed != 8 {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			mctrAssertClose(t, "scale", rep.ScaleApplied, 1.0, 1e-9)
			// XZ centered by bounds: width 4 -> [-2, 2], depth 2 -> [-1, 1].
			mctrAssertClose(t, "minX", rep.BoundsMinAfter[0], -2, 1e-5)
			mctrAssertClose(t, "maxX", rep.BoundsMaxAfter[0], 2, 1e-5)
			mctrAssertClose(t, "minZ", rep.BoundsMinAfter[2], -1, 1e-5)
			mctrAssertClose(t, "maxZ", rep.BoundsMaxAfter[2], 1, 1e-5)
			mctrAssertClose(t, "minY", rep.BoundsMinAfter[1], tc.wantMinY, 1e-5)
			mctrAssertClose(t, "maxY", rep.BoundsMaxAfter[1], tc.wantMaxY, 1e-5)
			mctrAssertClose(t, "sizeX", rep.SizeAfter[0], 4, 1e-5)
			mctrAssertClose(t, "sizeY", rep.SizeAfter[1], 4, 1e-5)
			mctrAssertClose(t, "sizeZ", rep.SizeAfter[2], 2, 1e-5)
		})
	}
}

func TestMeshCenterModesBoundsVsCentroid(t *testing.T) {
	// Bounds mode: midpoint X=4, Z=-2 regardless of extra vertices at (2, 1, -3).
	bBounds := mctrMakeTestBoxBuilt(true)
	repBounds, err := CenterMeshBuilt(bBounds, MeshCenterOptions{Anchor: "bottom", Mode: "bounds"})
	if err != nil {
		t.Fatalf("bounds mode: %v", err)
	}
	mctrAssertClose(t, "bounds midX", 0.5*(repBounds.BoundsMinAfter[0]+repBounds.BoundsMaxAfter[0]), 0, 1e-5)
	mctrAssertClose(t, "bounds midZ", 0.5*(repBounds.BoundsMinAfter[2]+repBounds.BoundsMaxAfter[2]), 0, 1e-5)

	// Centroid mode: 8 box vertices (mean X=4, Z=-2) + 4 vertices at (2, 1, -3)
	// => centroid X = (8*4 + 4*2)/12 = 40/12 = 10/3, Z = (8*(-2) + 4*(-3))/12 = -28/12 = -7/3.
	bCentroid := mctrMakeTestBoxBuilt(true)
	repCentroid, err := CenterMeshBuilt(bCentroid, MeshCenterOptions{Anchor: "bottom", Mode: "centroid"})
	if err != nil {
		t.Fatalf("centroid mode: %v", err)
	}
	var sumX, sumZ float64
	positions := bCentroid.Drawables[0].Parts[0].Mesh.Positions
	for _, p := range positions {
		sumX += float64(p.X)
		sumZ += float64(p.Z)
	}
	mctrAssertClose(t, "centroid meanX", sumX/float64(len(positions)), 0, 1e-5)
	mctrAssertClose(t, "centroid meanZ", sumZ/float64(len(positions)), 0, 1e-5)
	// Bounding box midpoint in centroid mode should NOT be zero because centroid != bounds midpoint.
	midX := 0.5 * (repCentroid.BoundsMinAfter[0] + repCentroid.BoundsMaxAfter[0])
	if math.Abs(midX) < 0.5 {
		t.Fatalf("expected centroid mode bounds midpoint to differ from 0, got %v", midX)
	}

	// Keep mode: XZ stays untouched at [2, 6] and [-3, -1].
	bKeep := mctrMakeTestBoxBuilt(false)
	repKeep, err := CenterMeshBuilt(bKeep, MeshCenterOptions{Anchor: "bottom", Mode: "keep"})
	if err != nil {
		t.Fatalf("keep mode: %v", err)
	}
	mctrAssertClose(t, "keep minX", repKeep.BoundsMinAfter[0], 2, 1e-5)
	mctrAssertClose(t, "keep maxX", repKeep.BoundsMaxAfter[0], 6, 1e-5)
	mctrAssertClose(t, "keep minZ", repKeep.BoundsMinAfter[2], -3, 1e-5)
	mctrAssertClose(t, "keep maxZ", repKeep.BoundsMaxAfter[2], -1, 1e-5)
	mctrAssertClose(t, "keep minY", repKeep.BoundsMinAfter[1], 0, 1e-5)
}

func TestMeshCenterFitSizeAndAxis(t *testing.T) {
	// Box before: X=[2,6] (size 4), Y=[1,5] (size 4), Z=[-3,-1] (size 2).
	// Stretch X to [2,10] (size 8) so max != y != z.
	makeRect := func() *scenemodel.Built {
		b := mctrMakeTestBoxBuilt(false)
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		for i := range pos {
			if pos[i].X == 6 {
				pos[i].X = 10 // X: [2, 10] -> size 8
			}
		}
		return b
	}

	// -fit-size 2.0 -fit-axis y: height becomes 2.0m (scale = 0.5), grounded at minY == 0.
	bY := makeRect()
	repY, err := CenterMeshBuilt(bY, MeshCenterOptions{
		Anchor:  "bottom",
		Mode:    "bounds",
		FitSize: 2.0,
		FitAxis: "y",
	})
	if err != nil {
		t.Fatalf("fit-axis y: %v", err)
	}
	mctrAssertClose(t, "fit-y scale", repY.ScaleApplied, 0.5, 1e-6)
	mctrAssertClose(t, "fit-y minY", repY.BoundsMinAfter[1], 0, 1e-5)
	mctrAssertClose(t, "fit-y maxY", repY.BoundsMaxAfter[1], 2.0, 1e-5)
	mctrAssertClose(t, "fit-y sizeX", repY.SizeAfter[0], 4.0, 1e-5)
	mctrAssertClose(t, "fit-y sizeY", repY.SizeAfter[1], 2.0, 1e-5)
	mctrAssertClose(t, "fit-y sizeZ", repY.SizeAfter[2], 1.0, 1e-5)

	// -fit-size 1.0 -fit-axis max: longest axis (X=8) scales to 1.0 (scale = 0.125).
	bMax := makeRect()
	repMax, err := CenterMeshBuilt(bMax, MeshCenterOptions{
		Anchor:  "bottom",
		Mode:    "bounds",
		FitSize: 1.0,
		FitAxis: "max",
	})
	if err != nil {
		t.Fatalf("fit-axis max: %v", err)
	}
	mctrAssertClose(t, "fit-max scale", repMax.ScaleApplied, 0.125, 1e-6)
	mctrAssertClose(t, "fit-max minY", repMax.BoundsMinAfter[1], 0, 1e-5)
	mctrAssertClose(t, "fit-max sizeX", repMax.SizeAfter[0], 1.0, 1e-5)
	mctrAssertClose(t, "fit-max sizeY", repMax.SizeAfter[1], 0.5, 1e-5)
	mctrAssertClose(t, "fit-max sizeZ", repMax.SizeAfter[2], 0.25, 1e-5)

	// -fit-size 4.0 -fit-axis z: Z (size 2) scales to 4.0 (scale = 2.0).
	bZ := makeRect()
	repZ, err := CenterMeshBuilt(bZ, MeshCenterOptions{
		Anchor:  "center",
		Mode:    "bounds",
		FitSize: 4.0,
		FitAxis: "z",
	})
	if err != nil {
		t.Fatalf("fit-axis z: %v", err)
	}
	mctrAssertClose(t, "fit-z scale", repZ.ScaleApplied, 2.0, 1e-6)
	mctrAssertClose(t, "fit-z sizeZ", repZ.SizeAfter[2], 4.0, 1e-5)
	mctrAssertClose(t, "fit-z midY", 0.5*(repZ.BoundsMinAfter[1]+repZ.BoundsMaxAfter[1]), 0, 1e-5)
}

func TestMeshCenterOffset(t *testing.T) {
	b := mctrMakeTestBoxBuilt(false)
	rep, err := CenterMeshBuilt(b, MeshCenterOptions{
		Anchor: "bottom",
		Mode:   "bounds",
		Offset: [3]float64{1.5, 0.25, -2.0},
	})
	if err != nil {
		t.Fatalf("CenterMeshBuilt with offset: %v", err)
	}
	mctrAssertClose(t, "midX", 0.5*(rep.BoundsMinAfter[0]+rep.BoundsMaxAfter[0]), 1.5, 1e-5)
	mctrAssertClose(t, "minY", rep.BoundsMinAfter[1], 0.25, 1e-5)
	mctrAssertClose(t, "midZ", 0.5*(rep.BoundsMinAfter[2]+rep.BoundsMaxAfter[2]), -2.0, 1e-5)
}

func TestMeshCenterGLBDeterminismAndPreservation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outA := filepath.Join(dir, "out-a.glb")
	outB := filepath.Join(dir, "out-b.glb")

	built := mctrMakeTestBoxBuilt(false)
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := MeshCenterOptions{
		Anchor:  "bottom",
		Mode:    "bounds",
		FitSize: 1.5,
		FitAxis: "max",
		Offset:  [3]float64{0.1, 0, -0.2},
	}
	repA, err := CenterMeshGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("CenterMeshGLB A: %v", err)
	}
	repB, err := CenterMeshGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("CenterMeshGLB B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("CenterMeshGLB output is not byte-deterministic")
	}
	if repA.ScaleApplied != repB.ScaleApplied || repA.Translation != repB.Translation || repA.SizeAfter != repB.SizeAfter {
		t.Fatalf("reports differ: A=%+v B=%+v", repA, repB)
	}
}

func TestMeshCenterInvalidOptions(t *testing.T) {
	if _, err := CenterMeshBuilt(nil, DefaultMeshCenterOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	invalid := []MeshCenterOptions{
		{Anchor: "side"},
		{Mode: "median"},
		{FitSize: -1.0},
		{FitSize: math.NaN()},
		{FitSize: math.Inf(1)},
		{FitAxis: "w"},
		{Offset: [3]float64{math.NaN(), 0, 0}},
		{Offset: [3]float64{0, math.Inf(-1), 0}},
	}
	for _, opts := range invalid {
		b := mctrMakeTestBoxBuilt(false)
		if _, err := CenterMeshBuilt(b, opts); err == nil {
			t.Fatalf("expected error for invalid opts %+v", opts)
		}
	}

	// Zero-extent axis fit must fail cleanly.
	flat := mctrMakeTestBoxBuilt(false)
	for i := range flat.Drawables[0].Parts[0].Mesh.Positions {
		flat.Drawables[0].Parts[0].Mesh.Positions[i].Z = 3.0
	}
	if _, err := CenterMeshBuilt(flat, MeshCenterOptions{FitSize: 1.0, FitAxis: "z"}); err == nil {
		t.Fatal("expected error when fitting zero-extent z axis")
	}

	if _, err := CenterMeshGLB("", "/tmp/out.glb", DefaultMeshCenterOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := CenterMeshGLB("/tmp/in.glb", "", DefaultMeshCenterOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
