package scenespline

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeTestBoxScene builds a subdivided box spanning [minX,maxX] x [minY,maxY] x [minZ,maxZ]
// with outward flat normals, UVs, and valid indices for curve deform testing.
func makeTestBoxScene(minX, maxX, minY, maxY, minZ, maxZ float64, segZ int) *sceneclothedit1.Scene {
	if segZ < 1 {
		segZ = 1
	}
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	addQuad := func(p0, p1, p2, p3 [3]float64, n [3]float64, u0, u1, v0, v1 float64) {
		base := uint32(len(positions))
		pts := [4][3]float64{p0, p1, p2, p3}
		qs := [4][2]float64{{u0, v0}, {u1, v0}, {u1, v1}, {u0, v1}}
		n32 := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		for i := range 4 {
			positions = append(positions, math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(pts[i][2])})
			normals = append(normals, n32)
			uvs = append(uvs, math3d.Vec2{X: float32(qs[i][0]), Y: float32(qs[i][1])})
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	for k := range segZ {
		t0 := float64(k) / float64(segZ)
		t1 := float64(k+1) / float64(segZ)
		z0 := minZ + (maxZ-minZ)*t0
		z1 := minZ + (maxZ-minZ)*t1
		// Top (+Y)
		addQuad([3]float64{minX, maxY, z0}, [3]float64{minX, maxY, z1}, [3]float64{maxX, maxY, z1}, [3]float64{maxX, maxY, z0}, [3]float64{0, 1, 0}, 0, 1, t0, t1)
		// Bottom (-Y)
		addQuad([3]float64{minX, minY, z0}, [3]float64{maxX, minY, z0}, [3]float64{maxX, minY, z1}, [3]float64{minX, minY, z1}, [3]float64{0, -1, 0}, 0, 1, t0, t1)
		// Right (+X)
		addQuad([3]float64{maxX, minY, z0}, [3]float64{maxX, maxY, z0}, [3]float64{maxX, maxY, z1}, [3]float64{maxX, minY, z1}, [3]float64{1, 0, 0}, 0, 1, t0, t1)
		// Left (-X)
		addQuad([3]float64{minX, minY, z0}, [3]float64{minX, minY, z1}, [3]float64{minX, maxY, z1}, [3]float64{minX, maxY, z0}, [3]float64{-1, 0, 0}, 0, 1, t0, t1)
	}
	// Front (+Z) and Back (-Z) caps
	addQuad([3]float64{minX, minY, maxZ}, [3]float64{maxX, minY, maxZ}, [3]float64{maxX, maxY, maxZ}, [3]float64{minX, maxY, maxZ}, [3]float64{0, 0, 1}, 0, 1, 0, 1)
	addQuad([3]float64{minX, minY, minZ}, [3]float64{minX, maxY, minZ}, [3]float64{maxX, maxY, minZ}, [3]float64{maxX, minY, minZ}, [3]float64{0, 0, -1}, 0, 1, 0, 1)

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("box")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				Mesh:       mesh,
				MeshID:     1,
				MaterialID: 1,
				Material: scenemodel.Material{
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
					Roughness: 0.5,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{
		Path:          "box.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: "box_mat"},
	}
}

func TestCurveDeformStraightIdentity(t *testing.T) {
	// Box [x: -0.2..0.2, y: 0..0.5, z: 0..2.0] along a straight +Z curve from z=0 to z=4.
	src := makeTestBoxScene(-0.2, 0.2, 0.0, 0.5, 0.0, 2.0, 8)
	spec := scenescatter.CurveMeshSpec{
		Name:     "straight_z",
		Spline:   scenescatter.CurveSplinePolyline,
		Segments: 4,
		Points: []scenescatter.CurveControlPoint{
			{Pos: [3]float64{0, 0, 0}},
			{Pos: [3]float64{0, 0, 4}},
		},
	}

	out, stats, err := DeformMeshAlongCurve(src, spec, scenescatter.CurveDeformOptions{Axis: scenescatter.CurveDeformAxisZ})
	if err != nil {
		t.Fatalf("DeformMeshAlongCurve: %v", err)
	}
	if !stats.HasTangents {
		t.Fatalf("expected regenerated tangents")
	}
	if stats.ArrayCount != 1 || math.Abs(stats.SourceSpan-2.0) > 1e-5 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	srcMesh := src.Built.Drawables[0].Parts[0].Mesh
	dstMesh := out.Built.Drawables[0].Parts[0].Mesh
	if len(dstMesh.Positions) != len(srcMesh.Positions) {
		t.Fatalf("vertex count mismatch: got %d want %d", len(dstMesh.Positions), len(srcMesh.Positions))
	}
	for i := range srcMesh.Positions {
		sp, dp := srcMesh.Positions[i], dstMesh.Positions[i]
		if math.Abs(float64(sp.X-dp.X)) > 1e-4 || math.Abs(float64(sp.Y-dp.Y)) > 1e-4 || math.Abs(float64(sp.Z-dp.Z)) > 1e-4 {
			t.Fatalf("pos[%d] drifted on identity curve: got %v want %v", i, dp, sp)
		}
		sn, dn := srcMesh.Normals[i], dstMesh.Normals[i]
		if math.Abs(float64(sn.X-dn.X)) > 1e-3 || math.Abs(float64(sn.Y-dn.Y)) > 1e-3 || math.Abs(float64(sn.Z-dn.Z)) > 1e-3 {
			t.Fatalf("normal[%d] drifted on identity curve: got %v want %v", i, dn, sn)
		}
	}
}

func TestCurveDeformQuarterArcAndNormals(t *testing.T) {
	// Quarter circle in XZ plane of radius R=4 centered at (-4, 0, 0), starting at (0,0,0) heading +Z
	// and ending at (-4, 0, 4) heading -X.
	const R = 4.0
	const nPts = 17
	pts := make([]scenescatter.CurveControlPoint, nPts)
	for i := range nPts {
		theta := (math.Pi * 0.5) * float64(i) / float64(nPts-1)
		pts[i] = scenescatter.CurveControlPoint{
			Pos: [3]float64{
				-R + R*math.Cos(theta),
				0,
				R * math.Sin(theta),
			},
		}
	}
	spec := scenescatter.CurveMeshSpec{
		Name:     "arc",
		Spline:   scenescatter.CurveSplineCatmullRom,
		Segments: 4,
		Points:   pts,
	}

	src := makeTestBoxScene(-0.2, 0.2, 0.0, 0.4, 0.0, 1.0, 24)
	out, stats, err := DeformMeshAlongCurve(src, spec, scenescatter.CurveDeformOptions{
		Axis:         scenescatter.CurveDeformAxisZ,
		StretchToFit: true,
	})
	if err != nil {
		t.Fatalf("DeformMeshAlongCurve: %v", err)
	}
	expectedLen := 0.5 * math.Pi * R
	if math.Abs(stats.ArcLength-expectedLen) > 0.05 {
		t.Fatalf("arc length %.4f far from expected %.4f", stats.ArcLength, expectedLen)
	}

	srcMesh := src.Built.Drawables[0].Parts[0].Mesh
	dstMesh := out.Built.Drawables[0].Parts[0].Mesh
	for i := range srcMesh.Positions {
		sp := srcMesh.Positions[i]
		dp := dstMesh.Positions[i]
		// Every vertex must lie at distance R + sp.X from circle center (-R, 0, 0) in XZ plane, and keep Y == sp.Y.
		radial := math.Hypot(float64(dp.X)+R, float64(dp.Z))
		wantRadial := R + float64(sp.X)
		if math.Abs(radial-wantRadial) > 0.02 {
			t.Fatalf("vert[%d] radial distance %.4f != expected %.4f (src=%v dst=%v)", i, radial, wantRadial, sp, dp)
		}
		if math.Abs(float64(dp.Y-sp.Y)) > 1e-3 {
			t.Fatalf("vert[%d] Y drifted: got %.4f want %.4f", i, dp.Y, sp.Y)
		}
		// Top (+Y) normals must remain +Y.
		if srcMesh.Normals[i].Y > 0.9 {
			dn := dstMesh.Normals[i]
			if dn.Y < 0.99 {
				t.Fatalf("top normal[%d] tilted unexpectedly: %v", i, dn)
			}
		}
		// Outer (+X) side normals must point radially outward from (-R, 0, 0).
		if srcMesh.Normals[i].X > 0.9 {
			dn := dstMesh.Normals[i]
			radDirX := (float64(dp.X) + R) / radial
			radDirZ := float64(dp.Z) / radial
			dot := float64(dn.X)*radDirX + float64(dn.Z)*radDirZ
			if dot < 0.98 {
				t.Fatalf("outer normal[%d] not radial: dn=%v radial=(%.3f, 0, %.3f) dot=%.4f", i, dn, radDirX, radDirZ, dot)
			}
		}
	}
}

func TestCurveDeformArrayFitCurveAndGap(t *testing.T) {
	// 1m fence section along +X on a 5.2m straight curve along +X.
	src := makeTestBoxScene(0.0, 1.0, 0.0, 1.0, -0.05, 0.05, 2)
	spec := scenescatter.CurveMeshSpec{
		Name:     "fence",
		Spline:   scenescatter.CurveSplinePolyline,
		Segments: 4,
		Points: []scenescatter.CurveControlPoint{
			{Pos: [3]float64{0, 0, 0}},
			{Pos: [3]float64{5.2, 0, 0}},
		},
	}

	// Gap = 0 -> floor(5.2 / 1.0) = 5 segments.
	out, stats, err := DeformMeshAlongCurve(src, spec, scenescatter.CurveDeformOptions{
		Axis:          scenescatter.CurveDeformAxisX,
		ArrayFitCurve: true,
	})
	if err != nil {
		t.Fatalf("array-fit-curve: %v", err)
	}
	if stats.ArrayCount != 5 {
		t.Fatalf("expected 5 tiled segments, got %d", stats.ArrayCount)
	}
	srcVerts := len(src.Built.Drawables[0].Parts[0].Mesh.Positions)
	if stats.Vertices != srcVerts*5 {
		t.Fatalf("expected %d verts, got %d", srcVerts*5, stats.Vertices)
	}
	// Check total X span reaches 5.0m.
	var maxX float32 = -1e9
	for _, p := range out.Built.Drawables[0].Parts[0].Mesh.Positions {
		if p.X > maxX {
			maxX = p.X
		}
	}
	if math.Abs(float64(maxX)-5.0) > 1e-3 {
		t.Fatalf("expected array maxX=5.0, got %.4f", maxX)
	}

	// Gap = 0.25 -> floor(5.2 / 1.25) = 4 segments.
	_, statsGap, err := DeformMeshAlongCurve(src, spec, scenescatter.CurveDeformOptions{
		Axis:          scenescatter.CurveDeformAxisX,
		ArrayFitCurve: true,
		ArrayGap:      0.25,
	})
	if err != nil {
		t.Fatalf("array-fit-curve with gap: %v", err)
	}
	if statsGap.ArrayCount != 4 {
		t.Fatalf("expected 4 tiled segments with 0.25m gap, got %d", statsGap.ArrayCount)
	}
}

func TestCurveDeformRigidInstances(t *testing.T) {
	// Tight curved path: rigid instances must NOT bend (every instance keeps exact local box edge length).
	src := makeTestBoxScene(-0.1, 0.1, 0.0, 1.0, -0.25, 0.25, 1)
	spec := scenescatter.CurveMeshSpec{
		Name:     "posts",
		Spline:   scenescatter.CurveSplineCatmullRom,
		Segments: 12,
		Points: []scenescatter.CurveControlPoint{
			{Pos: [3]float64{0, 0, 0}},
			{Pos: [3]float64{2, 0, 2}},
			{Pos: [3]float64{0, 0, 4}},
		},
	}

	out, stats, err := DeformMeshAlongCurve(src, spec, scenescatter.CurveDeformOptions{
		Axis:           scenescatter.CurveDeformAxisZ,
		ArrayCount:     6,
		StretchToFit:   true,
		RigidInstances: true,
	})
	if err != nil {
		t.Fatalf("rigid instances: %v", err)
	}
	if stats.ArrayCount != 6 || !stats.RigidInstances {
		t.Fatalf("unexpected rigid stats: %+v", stats)
	}

	srcMesh := src.Built.Drawables[0].Parts[0].Mesh
	dstMesh := out.Built.Drawables[0].Parts[0].Mesh
	nV := len(srcMesh.Positions)
	// Verify every triangle's edge lengths are preserved rigidly in every instance!
	srcIdx := scenemesh.ModifierTriIndices(srcMesh)
	for k := range 6 {
		base := k * nV
		for ti := 0; ti+2 < len(srcIdx); ti += 3 {
			i0, i1 := int(srcIdx[ti]), int(srcIdx[ti+1])
			wantLen := srcMesh.Positions[i1].Sub(srcMesh.Positions[i0]).Len()
			gotLen := dstMesh.Positions[base+i1].Sub(dstMesh.Positions[base+i0]).Len()
			if math.Abs(float64(gotLen-wantLen)) > 1e-4 {
				t.Fatalf("instance %d edge length distorted: got %.5f want %.5f", k, gotLen, wantLen)
			}
		}
	}
}

func TestCurveDeformTwistTaperAndClosedLoop(t *testing.T) {
	src := makeTestBoxScene(-0.2, 0.2, -0.2, 0.2, 0.0, 1.0, 12)
	taper := 0.5
	spec := scenescatter.CurveMeshSpec{
		Name:     "taper_twist",
		Spline:   scenescatter.CurveSplinePolyline,
		Segments: 8,
		Taper:    &taper,
		TwistDeg: 90,
		Points: []scenescatter.CurveControlPoint{
			{Pos: [3]float64{0, 0, 0}},
			{Pos: [3]float64{0, 0, 2}},
		},
	}

	out, _, err := DeformMeshAlongCurve(src, spec, scenescatter.CurveDeformOptions{
		Axis:         scenescatter.CurveDeformAxisZ,
		StretchToFit: true,
	})
	if err != nil {
		t.Fatalf("twist+taper deform: %v", err)
	}

	// At z=2.0 (end of curve), cross-section should be tapered to 0.5x (half-width 0.1) and twisted 90 deg.
	var endMaxR float64
	for _, p := range out.Built.Drawables[0].Parts[0].Mesh.Positions {
		if p.Z > 1.99 {
			r := math.Hypot(float64(p.X), float64(p.Y))
			if r > endMaxR {
				endMaxR = r
			}
		}
	}
	wantEndR := math.Hypot(0.1, 0.1) // 0.5 * hypot(0.2, 0.2)
	if math.Abs(endMaxR-wantEndR) > 1e-3 {
		t.Fatalf("expected tapered end radius %.4f, got %.4f", wantEndR, endMaxR)
	}

	// Closed loop wrapping test + determinism check.
	loopSpec := scenescatter.CurveMeshSpec{
		Name:     "loop",
		Spline:   scenescatter.CurveSplineCatmullRom,
		Closed:   true,
		Segments: 10,
		Points: []scenescatter.CurveControlPoint{
			{Pos: [3]float64{2, 0, 0}},
			{Pos: [3]float64{0, 0, 2}},
			{Pos: [3]float64{-2, 0, 0}},
			{Pos: [3]float64{0, 0, -2}},
		},
	}
	outA, statsA, err := DeformMeshAlongCurve(src, loopSpec, scenescatter.CurveDeformOptions{
		Axis:          scenescatter.CurveDeformAxisZ,
		ArrayFitCurve: true,
		StretchToFit:  true,
	})
	if err != nil {
		t.Fatalf("closed loop deform A: %v", err)
	}
	outB, statsB, err := DeformMeshAlongCurve(src, loopSpec, scenescatter.CurveDeformOptions{
		Axis:          scenescatter.CurveDeformAxisZ,
		ArrayFitCurve: true,
		StretchToFit:  true,
	})
	if err != nil {
		t.Fatalf("closed loop deform B: %v", err)
	}
	if statsA != statsB || !statsA.Closed || statsA.ArrayCount < 10 {
		t.Fatalf("unexpected closed loop stats: A=%+v B=%+v", statsA, statsB)
	}
	posA := outA.Built.Drawables[0].Parts[0].Mesh.Positions
	posB := outB.Built.Drawables[0].Parts[0].Mesh.Positions
	for i := range posA {
		if posA[i] != posB[i] {
			t.Fatalf("non-deterministic vertex %d: %v vs %v", i, posA[i], posB[i])
		}
	}
}
