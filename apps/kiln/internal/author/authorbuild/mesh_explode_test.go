package authorbuild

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

func mexpTestBoxMesh(center math3d.Vec3, half float32) render3d.Mesh {
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: half}, {X: half, Y: -half, Z: half}, {X: half, Y: half, Z: half}, {X: -half, Y: half, Z: half}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: -half}, {X: -half, Y: half, Z: -half}, {X: half, Y: half, Z: -half}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: half, Y: -half, Z: half}, {X: half, Y: -half, Z: -half}, {X: half, Y: half, Z: -half}, {X: half, Y: half, Z: half}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: half}, {X: -half, Y: half, Z: half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -half, Y: half, Z: half}, {X: half, Y: half, Z: half}, {X: half, Y: half, Z: -half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: half, Y: -half, Z: -half}, {X: half, Y: -half, Z: half}, {X: -half, Y: -half, Z: half}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			p := f.p[i]
			m.Positions = append(m.Positions, math3d.Vec3{
				X: p.X + center.X,
				Y: p.Y + center.Y,
				Z: p.Z + center.Z,
			})
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	_ = m.GenerateTangents()
	return m
}

func mexpAppendMesh(dst *render3d.Mesh, src render3d.Mesh) {
	base := uint32(len(dst.Positions))
	dst.Positions = append(dst.Positions, src.Positions...)
	dst.Normals = append(dst.Normals, src.Normals...)
	dst.UVs = append(dst.UVs, src.UVs...)
	dst.Tangents = append(dst.Tangents, src.Tangents...)
	for _, idx := range src.Indices {
		dst.Indices = append(dst.Indices, base+idx)
	}
}

func mexpTestTwoIslandBuilt(withSkin bool) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("assembly")
	root.AddChild(node)

	combined := render3d.Mesh{}
	mexpAppendMesh(&combined, mexpTestBoxMesh(math3d.Vec3{X: -2, Y: 0, Z: 0}, 0.5))
	mexpAppendMesh(&combined, mexpTestBoxMesh(math3d.Vec3{X: 2, Y: 0, Z: 0}, 0.5))

	n := len(combined.Positions)
	vcols := make([]math3d.Vec4, n)
	for i := range n {
		vcols[i] = math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.9, W: 1}
	}
	combined.LinearColors = append([]math3d.Vec4(nil), vcols...)

	var skin *scenemodel.PartSkin
	if withSkin {
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			joints[i] = [4]uint16{0, 1, 0, 0}
			weights[i] = math3d.Vec4{X: 0.8, Y: 0.2, Z: 0, W: 0}
		}
		skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
	}

	d := &scenemodel.Drawable{
		Node:   node,
		Object: "assembly",
		Parts: []scenemodel.Part{
			{
				Mesh:         combined,
				VertexColors: vcols,
				MeshID:       0,
				MaterialID:   0,
				Material: scenemodel.Material{
					Name:      "steel",
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.75, W: 1},
					Metallic:  0.8,
					Roughness: 0.3,
				},
				Skin: skin,
			},
		},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"assembly": node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
}

func TestExplodeParseAxisAndBy(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want ExplodeAxis
	}{
		{"radial", ExplodeAxisRadial},
		{"  X ", ExplodeAxisX},
		{"y", ExplodeAxisY},
		{"Z", ExplodeAxisZ},
	} {
		got, err := ParseExplodeAxis(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("ParseExplodeAxis(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParseExplodeAxis("diagonal"); err == nil {
		t.Fatalf("expected error for invalid axis")
	}

	for _, tc := range []struct {
		in   string
		want ExplodeBy
	}{
		{"islands", ExplodeByIslands},
		{" PRIMITIVES ", ExplodeByPrimitives},
	} {
		got, err := ParseExplodeBy(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("ParseExplodeBy(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParseExplodeBy("faces"); err == nil {
		t.Fatalf("expected error for invalid by mode")
	}
}

func TestExplodeRadialIslandsPreservesAttributes(t *testing.T) {
	b := mexpTestTwoIslandBuilt(true)
	orig := &b.Drawables[0].Parts[0]
	origNormals := append([]math3d.Vec3(nil), orig.Mesh.Normals...)
	origUVs := append([]math3d.Vec2(nil), orig.Mesh.UVs...)
	origTangents := append([]math3d.Vec4(nil), orig.Mesh.Tangents...)
	origIndices := append([]uint32(nil), orig.Mesh.Indices...)
	origVCols := append([]math3d.Vec4(nil), orig.VertexColors...)
	origJoints := append([][4]uint16(nil), orig.Skin.Joints...)
	origWeights := append([]math3d.Vec4(nil), orig.Skin.Weights...)

	opts := DefaultExplodeOptions()
	opts.Factor = 0.5
	rep, err := ExplodeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("ExplodeMeshBuilt: %v", err)
	}
	if rep.PartCount != 2 {
		t.Fatalf("PartCount = %d, want 2", rep.PartCount)
	}
	if rep.TotalVertices != 48 || rep.TotalTriangles != 24 {
		t.Fatalf("totals = (%d verts, %d tris), want (48, 24)", rep.TotalVertices, rep.TotalTriangles)
	}
	// Global bounds before: X in [-2.5, 2.5], Y in [-0.5, 0.5], Z in [-0.5, 0.5], C = (0,0,0).
	// Each part centroid is at (-2,0,0) and (+2,0,0); dist = 2.0 > 0.25*diag (~1.30).
	// Displacement = 0.5 * 2.0 = 1.0 along -X and +X.
	if math.Abs(rep.Parts[0].Displacement[0]-(-1.0)) > 1e-5 || math.Abs(rep.Parts[1].Displacement[0]-1.0) > 1e-5 {
		t.Fatalf("unexpected displacements: %+v %+v", rep.Parts[0].Displacement, rep.Parts[1].Displacement)
	}
	if math.Abs(rep.MaxDisplacement-1.0) > 1e-5 {
		t.Fatalf("MaxDisplacement = %v, want 1.0", rep.MaxDisplacement)
	}
	if math.Abs(rep.BoundsBefore[0][0]-(-2.5)) > 1e-5 || math.Abs(rep.BoundsBefore[1][0]-2.5) > 1e-5 {
		t.Fatalf("BoundsBefore X = [%v, %v], want [-2.5, 2.5]", rep.BoundsBefore[0][0], rep.BoundsBefore[1][0])
	}
	if math.Abs(rep.BoundsAfter[0][0]-(-3.5)) > 1e-5 || math.Abs(rep.BoundsAfter[1][0]-3.5) > 1e-5 {
		t.Fatalf("BoundsAfter X = [%v, %v], want [-3.5, 3.5]", rep.BoundsAfter[0][0], rep.BoundsAfter[1][0])
	}

	// Verify all attributes, materials, skinning, and triangle winding are preserved unchanged.
	part := &b.Drawables[0].Parts[0]
	if part.Material.Name != "steel" {
		t.Fatalf("material name changed to %q", part.Material.Name)
	}
	for i := range origNormals {
		if part.Mesh.Normals[i] != origNormals[i] ||
			part.Mesh.UVs[i] != origUVs[i] ||
			part.Mesh.Tangents[i] != origTangents[i] ||
			part.VertexColors[i] != origVCols[i] ||
			part.Skin.Joints[i] != origJoints[i] ||
			part.Skin.Weights[i] != origWeights[i] {
			t.Fatalf("attribute mismatch at vertex %d", i)
		}
	}
	for i := range origIndices {
		if part.Mesh.Indices[i] != origIndices[i] {
			t.Fatalf("index mismatch at %d", i)
		}
	}
}

func TestExplodeConcentricFibonacciFallbackAndUniform(t *testing.T) {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("concentric")
	root.AddChild(node)

	inner := mexpTestBoxMesh(math3d.Vec3{}, 0.25)
	outer := mexpTestBoxMesh(math3d.Vec3{}, 0.5)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"concentric": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "concentric",
				Parts: []scenemodel.Part{
					{Mesh: inner, MeshID: 0, MaterialID: 0, Material: scenemodel.Material{Name: "core"}},
					{Mesh: outer, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "shell"}},
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}

	opts := DefaultExplodeOptions()
	opts.Factor = 1.0
	opts.Uniform = true
	rep, err := ExplodeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("ExplodeMeshBuilt: %v", err)
	}
	if rep.PartCount != 2 {
		t.Fatalf("PartCount = %d, want 2", rep.PartCount)
	}
	wantMag := opts.Factor * rep.GlobalDiagonal * 0.5
	for i, p := range rep.Parts {
		if math.Abs(p.Distance-wantMag) > 1e-5 {
			t.Fatalf("part %d distance = %v, want %v", i, p.Distance, wantMag)
		}
	}
	// Verify Fibonacci fallback produced two distinct directions.
	d0, d1 := rep.Parts[0].Displacement, rep.Parts[1].Displacement
	if mexpDistSq3(d0, d1) < 1e-3 {
		t.Fatalf("expected distinct fallback displacements, got %v and %v", d0, d1)
	}
}

func TestExplodeAxisSignedAndTieBreak(t *testing.T) {
	// Two boxes stacked along Y at (0,-1,0) and (0,+1,0):
	// Along Y -> signed projection; along X -> centered tie-break (+/-).
	makeStacked := func() *scenemodel.Built {
		root := scene3d.NewNode("root")
		node := scene3d.NewNode("stack")
		root.AddChild(node)
		combined := render3d.Mesh{}
		mexpAppendMesh(&combined, mexpTestBoxMesh(math3d.Vec3{Y: -1}, 0.25))
		mexpAppendMesh(&combined, mexpTestBoxMesh(math3d.Vec3{Y: 1}, 0.25))
		return &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{"stack": node},
			Drawables: []*scenemodel.Drawable{
				{Node: node, Object: "stack", Parts: []scenemodel.Part{{Mesh: combined}}},
			},
		}
	}

	// Axis Y: signed projection scaled by factor 0.5 -> -0.5 and +0.5 on Y only.
	bY := makeStacked()
	optsY := DefaultExplodeOptions()
	optsY.Axis = ExplodeAxisY
	optsY.Factor = 0.5
	repY, err := ExplodeMeshBuilt(bY, optsY)
	if err != nil {
		t.Fatalf("axis y: %v", err)
	}
	if math.Abs(repY.Parts[0].Displacement[1]-(-0.5)) > 1e-5 || math.Abs(repY.Parts[1].Displacement[1]-0.5) > 1e-5 {
		t.Fatalf("axis Y displacements = %v, %v", repY.Parts[0].Displacement, repY.Parts[1].Displacement)
	}
	if repY.Parts[0].Displacement[0] != 0 || repY.Parts[0].Displacement[2] != 0 {
		t.Fatalf("axis Y leaked into X/Z: %v", repY.Parts[0].Displacement)
	}

	// Axis X: both centered at X=0 -> alternating tie-break (+ and - on X).
	bX := makeStacked()
	optsX := DefaultExplodeOptions()
	optsX.Axis = ExplodeAxisX
	optsX.Factor = 0.5
	repX, err := ExplodeMeshBuilt(bX, optsX)
	if err != nil {
		t.Fatalf("axis x: %v", err)
	}
	if repX.Parts[0].Displacement[0] <= 0 || repX.Parts[1].Displacement[0] >= 0 {
		t.Fatalf("expected alternating X tie-break (+,-), got %v and %v", repX.Parts[0].Displacement, repX.Parts[1].Displacement)
	}
	if math.Abs(repX.Parts[0].Displacement[0]+repX.Parts[1].Displacement[0]) > 1e-6 {
		t.Fatalf("expected symmetric X tie-break, got %v and %v", repX.Parts[0].Displacement, repX.Parts[1].Displacement)
	}
}

func TestExplodeByPrimitivesVsIslands(t *testing.T) {
	// Two touching boxes sharing a face at X=0 in two separate primitives:
	// -by islands welds them into 1 island (0 displacement);
	// -by primitives separates them into 2 parts.
	makeTouching := func() *scenemodel.Built {
		root := scene3d.NewNode("root")
		node := scene3d.NewNode("touching")
		root.AddChild(node)
		left := mexpTestBoxMesh(math3d.Vec3{X: -0.5}, 0.5)
		right := mexpTestBoxMesh(math3d.Vec3{X: 0.5}, 0.5)
		return &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{"touching": node},
			Drawables: []*scenemodel.Drawable{
				{
					Node:   node,
					Object: "touching",
					Parts: []scenemodel.Part{
						{Mesh: left, MeshID: 0, MaterialID: 0, Material: scenemodel.Material{Name: "left_mat"}},
						{Mesh: right, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "right_mat"}},
					},
				},
			},
			Meshes:    2,
			Materials: 2,
		}
	}

	bIslands := makeTouching()
	optsI := DefaultExplodeOptions()
	optsI.By = ExplodeByIslands
	repI, err := ExplodeMeshBuilt(bIslands, optsI)
	if err != nil {
		t.Fatalf("islands: %v", err)
	}
	if repI.PartCount != 1 || repI.MaxDisplacement != 0 {
		t.Fatalf("touching primitives under -by islands: parts=%d maxDisp=%v, want 1 and 0", repI.PartCount, repI.MaxDisplacement)
	}

	bPrims := makeTouching()
	optsP := DefaultExplodeOptions()
	optsP.By = ExplodeByPrimitives
	repP, err := ExplodeMeshBuilt(bPrims, optsP)
	if err != nil {
		t.Fatalf("primitives: %v", err)
	}
	if repP.PartCount != 2 || repP.MaxDisplacement <= 0 {
		t.Fatalf("touching primitives under -by primitives: parts=%d maxDisp=%v, want 2 and >0", repP.PartCount, repP.MaxDisplacement)
	}
	if repP.Parts[0].Name != "left_mat" || repP.Parts[1].Name != "right_mat" {
		t.Fatalf("primitive names = (%q, %q), want (left_mat, right_mat)", repP.Parts[0].Name, repP.Parts[1].Name)
	}
}

func TestExplodeGLBDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	glb, _, err := sceneexportglb.ExportGLB(mexpTestTwoIslandBuilt(false), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultExplodeOptions()
	rep1, err := ExplodeMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("ExplodeMeshGLB 1: %v", err)
	}
	rep2, err := ExplodeMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("ExplodeMeshGLB 2: %v", err)
	}
	if rep1.PartCount != 2 || rep2.PartCount != 2 {
		t.Fatalf("unexpected part counts: %d, %d", rep1.PartCount, rep2.PartCount)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("ExplodeMeshGLB output is not deterministic")
	}
	if _, err := gltf.Load(b1, nil); err != nil {
		t.Fatalf("gltf.Load failed on exploded GLB: %v", err)
	}
}

func TestExplodeErrors(t *testing.T) {
	if _, err := ExplodeMeshBuilt(nil, DefaultExplodeOptions()); err == nil {
		t.Fatalf("expected error for nil scene")
	}
	b := mexpTestTwoIslandBuilt(false)
	badOpts := []ExplodeOptions{
		{Factor: -0.1, Axis: ExplodeAxisRadial, By: ExplodeByIslands, WeldTol: 1e-5},
		{Factor: 0.5, Axis: "invalid", By: ExplodeByIslands, WeldTol: 1e-5},
		{Factor: 0.5, Axis: ExplodeAxisRadial, By: "invalid", WeldTol: 1e-5},
		{Factor: 0.5, Axis: ExplodeAxisRadial, By: ExplodeByIslands, WeldTol: -1e-5},
	}
	for _, o := range badOpts {
		if _, err := ExplodeMeshBuilt(b, o); err == nil {
			t.Fatalf("expected error for invalid options %+v", o)
		}
	}
}
