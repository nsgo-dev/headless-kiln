package authormeshchair

import (
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func buildTestBoxBuilt(minP, maxP [3]float32, flipNormals bool) *scenemodel.Built {
	x0, y0, z0 := minP[0], minP[1], minP[2]
	x1, y1, z1 := maxP[0], maxP[1], maxP[2]

	type face struct {
		verts [4]math3d.Vec3
		norm  math3d.Vec3
	}
	faces := []face{
		// +X
		{
			verts: [4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}},
			norm:  math3d.Vec3{X: 1, Y: 0, Z: 0},
		},
		// -X
		{
			verts: [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}},
			norm:  math3d.Vec3{X: -1, Y: 0, Z: 0},
		},
		// +Y
		{
			verts: [4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}},
			norm:  math3d.Vec3{X: 0, Y: 1, Z: 0},
		},
		// -Y
		{
			verts: [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}},
			norm:  math3d.Vec3{X: 0, Y: -1, Z: 0},
		},
		// +Z
		{
			verts: [4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}},
			norm:  math3d.Vec3{X: 0, Y: 0, Z: 1},
		},
		// -Z
		{
			verts: [4]math3d.Vec3{{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0}},
			norm:  math3d.Vec3{X: 0, Y: 0, Z: -1},
		},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	indices := make([]uint32, 0, 36)
	for _, f := range faces {
		base := uint32(len(positions))
		n := f.norm
		if flipNormals {
			n = math3d.Vec3{X: -n.X, Y: -n.Y, Z: -n.Z}
		}
		for _, v := range f.verts {
			positions = append(positions, v)
			normals = append(normals, n)
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	node := scene3d.NewNode("box")
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Node: node,
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							Indices:   indices,
						},
					},
				},
			},
		},
	}
}

func buildTestSphereBuilt(radius float64, rings, sectors int) *scenemodel.Built {
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var indices []uint32

	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)
		for s := 0; s <= sectors; s++ {
			theta := 2 * math.Pi * float64(s) / float64(sectors)
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)
			positions = append(positions, math3d.Vec3{
				X: float32(radius * nx),
				Y: float32(radius * ny),
				Z: float32(radius * nz),
			})
			normals = append(normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
		}
	}

	stride := sectors + 1
	for r := 0; r < rings; r++ {
		for s := 0; s < sectors; s++ {
			i0 := uint32(r*stride + s)
			i1 := uint32((r+1)*stride + s)
			i2 := uint32((r+1)*stride + s + 1)
			i3 := uint32(r*stride + s + 1)
			indices = append(indices, i0, i1, i2, i0, i2, i3)
		}
	}

	node := scene3d.NewNode("sphere")
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Node: node,
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							Indices:   indices,
						},
					},
				},
			},
		},
	}
}

func TestCompareMeshesIdentical(t *testing.T) {
	ref := buildTestBoxBuilt([3]float32{-0.5, -0.5, -0.5}, [3]float32{0.5, 0.5, 0.5}, false)
	cand := buildTestBoxBuilt([3]float32{-0.5, -0.5, -0.5}, [3]float32{0.5, 0.5, 0.5}, false)

	rep, err := CompareMeshes(ref, cand, MeshDiffOptions{Samples: 1024, BakeHeatmap: true})
	if err != nil {
		t.Fatalf("CompareMeshes identical: %v", err)
	}
	if rep.HausdorffMax != 0 || rep.RMSError != 0 || rep.MeanError != 0 || rep.P95Error != 0 || rep.P99Error != 0 {
		t.Fatalf("expected zero surface error on identical mesh, got %+v", rep)
	}
	if rep.MeanNormalDeg != 0 || rep.MaxNormalDeg != 0 || rep.P95NormalDeg != 0 {
		t.Fatalf("expected zero normal deviation on identical mesh, got mean=%v p95=%v max=%v",
			rep.MeanNormalDeg, rep.P95NormalDeg, rep.MaxNormalDeg)
	}
	if rep.TriangleDelta != 0 || rep.TriangleRatio != 1.0 || rep.VertexDelta != 0 {
		t.Fatalf("unexpected topology delta: %+v", rep)
	}
	if math.Abs(rep.SurfaceAreaDeltaPct) > 1e-9 || math.Abs(rep.BoundsDiagonalDrift) > 1e-9 || math.Abs(rep.BoundsCenterDrift) > 1e-9 {
		t.Fatalf("unexpected area/bounds drift: %+v", rep)
	}
	if !rep.Passed {
		t.Fatalf("expected Passed=true on identical mesh")
	}

	// Heatmap on identical mesh should be pure blue (0, 0, 1, 1) on every vertex.
	vc := cand.Drawables[0].Parts[0].VertexColors
	if len(vc) != 24 {
		t.Fatalf("expected 24 vertex colors, got %d", len(vc))
	}
	for i, c := range vc {
		if c.X != 0 || c.Y != 0 || c.Z != 1 || c.W != 1 {
			t.Fatalf("vertex %d color = %+v, want pure blue (0,0,1,1)", i, c)
		}
	}
}

func TestCompareMeshesTranslatedAndScaled(t *testing.T) {
	// Translated unit cube by +0.5 along X -> exact Hausdorff = 0.5.
	ref := buildTestBoxBuilt([3]float32{0, 0, 0}, [3]float32{1, 1, 1}, false)
	candTrans := buildTestBoxBuilt([3]float32{0.5, 0, 0}, [3]float32{1.5, 1, 1}, false)

	repT, err := CompareMeshes(ref, candTrans, MeshDiffOptions{Samples: 2048})
	if err != nil {
		t.Fatalf("CompareMeshes translated: %v", err)
	}
	if math.Abs(repT.HausdorffMax-0.5) > 1e-6 {
		t.Fatalf("translated HausdorffMax = %v, want 0.5", repT.HausdorffMax)
	}
	if math.Abs(repT.BoundsCenterDrift-0.5) > 1e-6 {
		t.Fatalf("translated BoundsCenterDrift = %v, want 0.5", repT.BoundsCenterDrift)
	}
	if math.Abs(repT.BoundsDiagonalDrift) > 1e-6 {
		t.Fatalf("translated BoundsDiagonalDrift = %v, want 0", repT.BoundsDiagonalDrift)
	}

	// Uniformly scaled cube [-0.5,0.5]^3 -> [-1,1]^3: corner distance is 0.5*sqrt(3).
	refUnit := buildTestBoxBuilt([3]float32{-0.5, -0.5, -0.5}, [3]float32{0.5, 0.5, 0.5}, false)
	candScaled := buildTestBoxBuilt([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}, false)

	repS, err := CompareMeshes(refUnit, candScaled, MeshDiffOptions{Samples: 2048})
	if err != nil {
		t.Fatalf("CompareMeshes scaled: %v", err)
	}
	wantCorner := 0.5 * math.Sqrt(3)
	if math.Abs(repS.HausdorffMax-wantCorner) > 1e-5 {
		t.Fatalf("scaled HausdorffMax = %v, want %v", repS.HausdorffMax, wantCorner)
	}
	if math.Abs(repS.HausdorffNormalizedPct-50.0) > 1e-3 {
		t.Fatalf("scaled HausdorffNormalizedPct = %v, want 50.0", repS.HausdorffNormalizedPct)
	}
	if math.Abs(repS.BoundsDiagonalDriftPct-100.0) > 1e-3 {
		t.Fatalf("scaled BoundsDiagonalDriftPct = %v, want 100.0", repS.BoundsDiagonalDriftPct)
	}
	if math.Abs(repS.SurfaceAreaDeltaPct-300.0) > 1e-3 {
		t.Fatalf("scaled SurfaceAreaDeltaPct = %v, want 300.0", repS.SurfaceAreaDeltaPct)
	}
}

func TestCompareMeshesDecimatedSphereAndThreshold(t *testing.T) {
	hi := buildTestSphereBuilt(1.0, 24, 32)
	lo := buildTestSphereBuilt(1.0, 6, 8)

	rep, err := CompareMeshes(hi, lo, MeshDiffOptions{
		Samples:     2048,
		MaxError:    0.01,
		BakeHeatmap: true,
	})
	if err != nil {
		t.Fatalf("CompareMeshes decimated sphere: %v", err)
	}
	if rep.HausdorffMax <= 0.01 || rep.HausdorffMax >= 0.5 {
		t.Fatalf("expected bounded non-zero HausdorffMax in (0.01, 0.5), got %v", rep.HausdorffMax)
	}
	if rep.RMSError <= 0 || rep.MeanError <= 0 || rep.P95Error < rep.MeanError || rep.P99Error < rep.P95Error {
		t.Fatalf("unexpected error ordering: mean=%v rms=%v p95=%v p99=%v max=%v",
			rep.MeanError, rep.RMSError, rep.P95Error, rep.P99Error, rep.HausdorffMax)
	}
	if rep.MeanNormalDeg <= 0 || rep.MaxNormalDeg < rep.MeanNormalDeg {
		t.Fatalf("expected non-zero normal deviation, got mean=%v max=%v", rep.MeanNormalDeg, rep.MaxNormalDeg)
	}
	if rep.TriangleDelta >= 0 || rep.TriangleRatio >= 1.0 {
		t.Fatalf("expected fewer triangles in LOD, got delta=%d ratio=%v", rep.TriangleDelta, rep.TriangleRatio)
	}
	if rep.Passed {
		t.Fatalf("expected Passed=false when HausdorffMax=%v > MaxError=0.01", rep.HausdorffMax)
	}
	if !rep.HeatmapBaked || rep.HeatmapScale != 0.01 {
		t.Fatalf("unexpected heatmap metadata: baked=%v scale=%v", rep.HeatmapBaked, rep.HeatmapScale)
	}

	// With a generous threshold, it should pass.
	repPass, err := CompareMeshes(hi, buildTestSphereBuilt(1.0, 6, 8), MeshDiffOptions{
		Samples:  1024,
		MaxError: 0.5,
	})
	if err != nil {
		t.Fatalf("CompareMeshes pass: %v", err)
	}
	if !repPass.Passed {
		t.Fatalf("expected Passed=true with MaxError=0.5, HausdorffMax=%v", repPass.HausdorffMax)
	}
}

func TestCompareMeshesFlippedNormals(t *testing.T) {
	ref := buildTestBoxBuilt([3]float32{-0.5, -0.5, -0.5}, [3]float32{0.5, 0.5, 0.5}, false)
	cand := buildTestBoxBuilt([3]float32{-0.5, -0.5, -0.5}, [3]float32{0.5, 0.5, 0.5}, true)

	rep, err := CompareMeshes(ref, cand, MeshDiffOptions{Samples: 512})
	if err != nil {
		t.Fatalf("CompareMeshes flipped normals: %v", err)
	}
	if rep.HausdorffMax != 0 {
		t.Fatalf("expected 0 surface error for flipped normals, got %v", rep.HausdorffMax)
	}
	if math.Abs(rep.MeanNormalDeg-180.0) > 1e-4 || math.Abs(rep.MaxNormalDeg-180.0) > 1e-4 {
		t.Fatalf("expected 180 deg normal deviation, got mean=%v max=%v", rep.MeanNormalDeg, rep.MaxNormalDeg)
	}
}

func TestCompareMeshesDeterminism(t *testing.T) {
	hi := buildTestSphereBuilt(1.0, 12, 16)
	lo1 := buildTestSphereBuilt(1.0, 5, 8)
	lo2 := buildTestSphereBuilt(1.0, 5, 8)

	r1, err := CompareMeshes(hi, lo1, MeshDiffOptions{Samples: 1024, BakeHeatmap: true})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := CompareMeshes(hi, lo2, MeshDiffOptions{Samples: 1024, BakeHeatmap: true})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r1, r2) {
		t.Fatalf("CompareMeshes not deterministic:\nr1=%+v\nr2=%+v", r1, r2)
	}
	if !reflect.DeepEqual(lo1.Drawables[0].Parts[0].VertexColors, lo2.Drawables[0].Parts[0].VertexColors) {
		t.Fatalf("heatmap COLOR_0 not deterministic")
	}
}

func TestCompareMeshesValidation(t *testing.T) {
	box := buildTestBoxBuilt([3]float32{0, 0, 0}, [3]float32{1, 1, 1}, false)
	if _, err := CompareMeshes(nil, box, MeshDiffOptions{}); err == nil {
		t.Error("expected error for nil ref")
	}
	if _, err := CompareMeshes(box, nil, MeshDiffOptions{}); err == nil {
		t.Error("expected error for nil cand")
	}
	if _, err := CompareMeshes(box, box, MeshDiffOptions{Samples: -1}); err == nil {
		t.Error("expected error for negative samples")
	}
	if _, err := CompareMeshes(box, box, MeshDiffOptions{MaxError: -0.1}); err == nil {
		t.Error("expected error for negative maxError")
	}
	empty := &scenemodel.Built{}
	if _, err := CompareMeshes(empty, box, MeshDiffOptions{}); err == nil {
		t.Error("expected error for empty ref mesh")
	}
}
