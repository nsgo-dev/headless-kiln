package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mtanModTestBuilt(parts []scenemodel.Part) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "mesh",
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: 1,
	}
}

func mtanModTestQuad(mirrored bool) render3d.Mesh {
	u0, u1 := float32(0), float32(1)
	if mirrored {
		u0, u1 = 1, 0
	}
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: u0, Y: 1},
			{X: u1, Y: 1},
			{X: u1, Y: 0},
			{X: u0, Y: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func mtanModTestUnitCube() render3d.Mesh {
	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []face{
		{n: math3d.Vec3{Z: 1}, p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}}},
		{n: math3d.Vec3{Z: -1}, p: [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}}},
		{n: math3d.Vec3{X: 1}, p: [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}}},
		{n: math3d.Vec3{X: -1}, p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}}},
		{n: math3d.Vec3{Y: 1}, p: [4]math3d.Vec3{{X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}}},
		{n: math3d.Vec3{Y: -1}, p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}},
	}
	uvsQuad := [4]math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0}} // glTF layout: V runs down the image, against +Y
	var pos, norm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32
	for _, f := range faces {
		base := uint32(len(pos))
		for i := range 4 {
			pos = append(pos, f.p[i])
			norm = append(norm, f.n)
			uvs = append(uvs, uvsQuad[i])
		}
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{
		Positions: pos,
		Normals:   norm,
		UVs:       uvs,
		Indices:   idx,
	}
}

func mtanModAssertValidTangents(t *testing.T, m *render3d.Mesh) {
	t.Helper()
	if len(m.Tangents) != len(m.Positions) {
		t.Fatalf("expected %d tangents, got %d", len(m.Positions), len(m.Tangents))
	}
	for i, tg := range m.Tangents {
		tx, ty, tz, tw := float64(tg.X), float64(tg.Y), float64(tg.Z), float64(tg.W)
		if math.IsNaN(tx) || math.IsNaN(ty) || math.IsNaN(tz) || math.IsNaN(tw) {
			t.Fatalf("tangent[%d] has NaN: %+v", i, tg)
		}
		length := math.Sqrt(tx*tx + ty*ty + tz*tz)
		if math.Abs(length-1.0) > 1e-4 {
			t.Fatalf("tangent[%d] not unit length: len=%v (%+v)", i, length, tg)
		}
		if tw != 1.0 && tw != -1.0 {
			t.Fatalf("tangent[%d] handedness w must be -1 or +1, got %v", i, tw)
		}
		if len(m.Normals) == len(m.Positions) {
			n := m.Normals[i]
			dot := math.Abs(float64(n.X)*tx + float64(n.Y)*ty + float64(n.Z)*tz)
			if dot > 1e-5 {
				t.Fatalf("tangent[%d] not orthogonal to normal: |dot|=%v", i, dot)
			}
		}
	}
}

func TestMeshTangentCubeAndQuad(t *testing.T) {
	built := mtanModTestBuilt([]scenemodel.Part{{Mesh: mtanModTestUnitCube()}})
	rep, err := ComputeMeshTangentBuilt(built, DefaultMeshTangentOptions())
	if err != nil {
		t.Fatalf("ComputeMeshTangentBuilt: %v", err)
	}
	if rep.Submeshes != 1 || rep.Vertices != 24 || rep.Triangles != 12 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.RightHandedCount != 24 || rep.LeftHandedCount != 0 || rep.DegenerateUVCount != 0 {
		t.Fatalf("unexpected handedness/degenerate stats: %+v", rep)
	}
	if rep.AvgOrthogonalityError >= 1e-5 {
		t.Fatalf("expected AvgOrthogonalityError < 1e-5, got %v", rep.AvgOrthogonalityError)
	}
	mtanModAssertValidTangents(t, &built.Drawables[0].Parts[0].Mesh)
}

func TestMeshTangentMirroredAndFlipHandedness(t *testing.T) {
	built := mtanModTestBuilt([]scenemodel.Part{{Mesh: mtanModTestQuad(true)}})
	rep, err := ComputeMeshTangentBuilt(built, DefaultMeshTangentOptions())
	if err != nil {
		t.Fatalf("ComputeMeshTangentBuilt mirrored: %v", err)
	}
	if rep.LeftHandedCount != 4 || rep.RightHandedCount != 0 {
		t.Fatalf("expected 4 left-handed vertices on mirrored quad, got %+v", rep)
	}
	mtanModAssertValidTangents(t, &built.Drawables[0].Parts[0].Mesh)
	for i, tg := range built.Drawables[0].Parts[0].Mesh.Tangents {
		if tg.W != -1 {
			t.Fatalf("vertex %d expected w=-1, got %v", i, tg.W)
		}
	}

	// FlipHandedness must negate every w sign.
	flipped := mtanModTestBuilt([]scenemodel.Part{{Mesh: mtanModTestQuad(true)}})
	opts := DefaultMeshTangentOptions()
	opts.FlipHandedness = true
	repFlip, err := ComputeMeshTangentBuilt(flipped, opts)
	if err != nil {
		t.Fatalf("ComputeMeshTangentBuilt flip: %v", err)
	}
	if repFlip.RightHandedCount != 4 || repFlip.LeftHandedCount != 0 {
		t.Fatalf("expected 4 right-handed vertices after flip, got %+v", repFlip)
	}
	for i, tg := range flipped.Drawables[0].Parts[0].Mesh.Tangents {
		if tg.W != 1 {
			t.Fatalf("vertex %d expected w=+1 after flip, got %v", i, tg.W)
		}
	}
}

func TestMeshTangentDegenerateUV(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		// Collapsed UVs -> det == 0.
		UVs: []math3d.Vec2{
			{X: 0.5, Y: 0.5},
			{X: 0.5, Y: 0.5},
			{X: 0.5, Y: 0.5},
		},
		Indices: []uint32{0, 1, 2},
	}
	built := mtanModTestBuilt([]scenemodel.Part{{Mesh: m}})
	rep, err := ComputeMeshTangentBuilt(built, DefaultMeshTangentOptions())
	if err != nil {
		t.Fatalf("ComputeMeshTangentBuilt degenerate: %v", err)
	}
	if rep.DegenerateUVCount != 1 {
		t.Fatalf("expected DegenerateUVCount=1, got %d", rep.DegenerateUVCount)
	}
	mtanModAssertValidTangents(t, &built.Drawables[0].Parts[0].Mesh)
}

func TestMeshTangentWeightModesAndUVChannel(t *testing.T) {
	// Two triangles sharing vertex 0 with different areas, angles, and tangent directions.
	makeMesh := func() render3d.Mesh {
		uvs := []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 0, Y: 1},
			{X: 0, Y: 10},
			{X: 10, Y: 0},
		}
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0},
				{X: 1, Y: 0, Z: 0},
				{X: 0, Y: 1, Z: 0},
				{X: 0, Y: 10, Z: 0},
				{X: -10, Y: 1, Z: 0},
			},
			Normals: []math3d.Vec3{
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
			},
			UVs:     uvs,
			UV2s:    uvs,
			Indices: []uint32{0, 1, 2, 0, 3, 4},
		}
	}

	results := make(map[string]math3d.Vec4)
	for _, mode := range []string{"angle", "area", "uniform"} {
		built := mtanModTestBuilt([]scenemodel.Part{{Mesh: makeMesh()}})
		opts := DefaultMeshTangentOptions()
		opts.WeightMode = mode
		rep, err := ComputeMeshTangentBuilt(built, opts)
		if err != nil {
			t.Fatalf("mode %s: %v", mode, err)
		}
		if rep.WeightMode != mode {
			t.Fatalf("expected WeightMode=%s, got %s", mode, rep.WeightMode)
		}
		mtanModAssertValidTangents(t, &built.Drawables[0].Parts[0].Mesh)
		results[mode] = built.Drawables[0].Parts[0].Mesh.Tangents[0]
	}

	if results["angle"] == results["area"] {
		t.Fatalf("expected angle and area weight modes to differ at shared vertex 0: %+v", results)
	}

	// UVChannel 1 (UV2s) with missing normals triggers automatic smooth normal generation.
	mUV2 := mtanModTestQuad(false)
	mUV2.UV2s = mUV2.UVs
	mUV2.UVs = nil
	mUV2.Normals = nil
	builtUV2 := mtanModTestBuilt([]scenemodel.Part{{Mesh: mUV2}})
	optsUV2 := DefaultMeshTangentOptions()
	optsUV2.UVChannel = 1
	repUV2, err := ComputeMeshTangentBuilt(builtUV2, optsUV2)
	if err != nil {
		t.Fatalf("UVChannel 1: %v", err)
	}
	if repUV2.UVChannel != 1 || repUV2.RightHandedCount != 4 {
		t.Fatalf("unexpected UVChannel 1 report: %+v", repUV2)
	}
	mtanModAssertValidTangents(t, &builtUV2.Drawables[0].Parts[0].Mesh)
}

func TestMeshTangentGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outA := filepath.Join(dir, "out_a.glb")
	outB := filepath.Join(dir, "out_b.glb")

	inBuilt := mtanModTestBuilt([]scenemodel.Part{{
		Mesh:       mtanModTestUnitCube(),
		MeshID:     0,
		MaterialID: 0,
		Material:   scenemodel.Material{Name: "pbr", Roughness: 0.5},
	}})
	inBytes, _, err := sceneexportglb.ExportGLB(inBuilt, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, inBytes, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshTangentOptions()
	repA, err := ComputeMeshTangentGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("ComputeMeshTangentGLB A: %v", err)
	}
	repB, err := ComputeMeshTangentGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("ComputeMeshTangentGLB B: %v", err)
	}
	if repA.Output != outA || repB.Output != outB || repA.Submeshes != 1 || repA.Vertices != 24 || repA.RightHandedCount != 24 {
		t.Fatalf("unexpected GLB reports: A=%+v B=%+v", repA, repB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("ComputeMeshTangentGLB is not deterministic across runs")
	}

	doc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("output glb missing primitives")
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Tangents) != 24 {
		t.Fatalf("expected 24 TANGENT entries in GLB, got %d", len(prim.Tangents))
	}
	for i, tg := range prim.Tangents {
		l := math.Sqrt(float64(tg.X*tg.X + tg.Y*tg.Y + tg.Z*tg.Z))
		if math.Abs(l-1.0) > 1e-4 || (tg.W != 1 && tg.W != -1) {
			t.Fatalf("invalid GLB TANGENT[%d]: %+v", i, tg)
		}
	}
}

func TestMeshTangentInvalidOptions(t *testing.T) {
	built := mtanModTestBuilt([]scenemodel.Part{{Mesh: mtanModTestQuad(false)}})

	if _, err := ComputeMeshTangentBuilt(nil, DefaultMeshTangentOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	badWeight := DefaultMeshTangentOptions()
	badWeight.WeightMode = "invalid"
	if _, err := ComputeMeshTangentBuilt(built, badWeight); err == nil {
		t.Fatalf("expected error for invalid weight mode")
	}

	badUV := DefaultMeshTangentOptions()
	badUV.UVChannel = 2
	if _, err := ComputeMeshTangentBuilt(built, badUV); err == nil {
		t.Fatalf("expected error for invalid UV channel")
	}

	badSplit := DefaultMeshTangentOptions()
	badSplit.SplitAngle = 200
	if _, err := ComputeMeshTangentBuilt(built, badSplit); err == nil {
		t.Fatalf("expected error for invalid split angle")
	}

	if _, err := ComputeMeshTangentGLB("", "/tmp/out.glb", DefaultMeshTangentOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := ComputeMeshTangentGLB("/tmp/in.glb", "", DefaultMeshTangentOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := ComputeMeshTangentGLB("/nonexistent/mesh.glb", filepath.Join(t.TempDir(), "out.glb"), DefaultMeshTangentOptions()); err == nil {
		t.Fatalf("expected error for missing input file")
	}
}
