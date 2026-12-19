package authormeshuvcopy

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

func trssTestBoxMesh(half float32) render3d.Mesh {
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
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func trssTestBoxBuilt(half float32) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	root.AddChild(node)
	d := &scenemodel.Drawable{
		Node:   node,
		Object: "box",
		Parts: []scenemodel.Part{
			{
				Mesh:       trssTestBoxMesh(half),
				MeshID:     0,
				MaterialID: 0,
				Material: scenemodel.Material{
					Name:      "cube_mat",
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.75, W: 1},
					Metallic:  0.2,
					Roughness: 0.6,
				},
			},
		},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
}

func trssAssertMeshNormalsAndWinding(t *testing.T, m *render3d.Mesh) {
	t.Helper()
	if len(m.Positions) == 0 || len(m.Indices) == 0 {
		t.Fatalf("expected non-empty mesh, got %d verts, %d indices", len(m.Positions), len(m.Indices))
	}
	if len(m.Normals) != len(m.Positions) {
		t.Fatalf("normals len %d != positions len %d", len(m.Normals), len(m.Positions))
	}
	if len(m.UVs) != len(m.Positions) {
		t.Fatalf("uvs len %d != positions len %d", len(m.UVs), len(m.Positions))
	}
	if len(m.Tangents) != len(m.Positions) {
		t.Fatalf("tangents len %d != positions len %d", len(m.Tangents), len(m.Positions))
	}
	for i, n := range m.Normals {
		l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal[%d] not unit length: %v (len=%v)", i, n, l)
		}
	}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		p0 := trssVec3To64(m.Positions[i0])
		p1 := trssVec3To64(m.Positions[i1])
		p2 := trssVec3To64(m.Positions[i2])
		fn, area := trssTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			t.Fatalf("triangle %d has zero area", i/3)
		}
		for _, idx := range [3]uint32{i0, i1, i2} {
			vn := trssVec3To64(m.Normals[idx])
			dot := fn[0]*vn[0] + fn[1]*vn[1] + fn[2]*vn[2]
			if dot <= 0 {
				t.Fatalf("triangle %d winding disagrees with vertex normal %d: dot=%v fn=%v vn=%v", i/3, idx, dot, fn, vn)
			}
		}
	}
}

func TestTrussCubeFeatureAngle(t *testing.T) {
	// FeatureAngleDeg=0 keeps all 18 unique edges (12 box edges + 6 face diagonals).
	bAll := trssTestBoxBuilt(0.5)
	optsAll := DefaultTrussOptions()
	optsAll.FeatureAngleDeg = 0
	repAll, err := BuildTrussBuilt(bAll, optsAll)
	if err != nil {
		t.Fatalf("BuildTrussBuilt all edges: %v", err)
	}
	if repAll.TrianglesBefore != 12 {
		t.Fatalf("TrianglesBefore = %d, want 12", repAll.TrianglesBefore)
	}
	if repAll.UniqueEdges != 18 || repAll.KeptEdges != 18 || repAll.SkippedFlatEdges != 0 {
		t.Fatalf("all edges = (unique %d, kept %d, skipped %d), want (18, 18, 0)",
			repAll.UniqueEdges, repAll.KeptEdges, repAll.SkippedFlatEdges)
	}
	if repAll.JointNodes != 8 {
		t.Fatalf("JointNodes = %d, want 8", repAll.JointNodes)
	}
	trssAssertMeshNormalsAndWinding(t, &bAll.Drawables[0].Parts[0].Mesh)

	// FeatureAngleDeg=15 keeps exact 12 box edges and skips 6 flat face diagonals.
	bClean := trssTestBoxBuilt(0.5)
	optsClean := DefaultTrussOptions()
	optsClean.FeatureAngleDeg = 15
	repClean, err := BuildTrussBuilt(bClean, optsClean)
	if err != nil {
		t.Fatalf("BuildTrussBuilt feature-angle 15: %v", err)
	}
	if repClean.UniqueEdges != 18 || repClean.KeptEdges != 12 || repClean.SkippedFlatEdges != 6 {
		t.Fatalf("feature-angle 15 = (unique %d, kept %d, skipped %d), want (18, 12, 6)",
			repClean.UniqueEdges, repClean.KeptEdges, repClean.SkippedFlatEdges)
	}
	if repClean.JointNodes != 8 {
		t.Fatalf("JointNodes = %d, want 8", repClean.JointNodes)
	}
	if repClean.TrianglesAfter >= repAll.TrianglesAfter {
		t.Fatalf("expected fewer triangles with feature-angle 15 (%d) than 0 (%d)",
			repClean.TrianglesAfter, repAll.TrianglesAfter)
	}
	trssAssertMeshNormalsAndWinding(t, &bClean.Drawables[0].Parts[0].Mesh)
}

func TestTrussNodesToggle(t *testing.T) {
	bNoNodes := trssTestBoxBuilt(0.5)
	optsNoNodes := DefaultTrussOptions()
	optsNoNodes.FeatureAngleDeg = 15
	optsNoNodes.Nodes = false
	repNoNodes, err := BuildTrussBuilt(bNoNodes, optsNoNodes)
	if err != nil {
		t.Fatalf("BuildTrussBuilt nodes=false: %v", err)
	}
	if repNoNodes.JointNodes != 0 {
		t.Fatalf("JointNodes = %d, want 0", repNoNodes.JointNodes)
	}
	// 12 edges * (2*6 side tris + 2*6 cap tris) = 12 * 24 = 288 triangles.
	if repNoNodes.TrianglesAfter != 288 {
		t.Fatalf("nodes=false TrianglesAfter = %d, want 288", repNoNodes.TrianglesAfter)
	}
	trssAssertMeshNormalsAndWinding(t, &bNoNodes.Drawables[0].Parts[0].Mesh)

	bWithNodes := trssTestBoxBuilt(0.5)
	optsWithNodes := DefaultTrussOptions()
	optsWithNodes.FeatureAngleDeg = 15
	optsWithNodes.Nodes = true
	optsWithNodes.NodeScale = 1.5
	repWithNodes, err := BuildTrussBuilt(bWithNodes, optsWithNodes)
	if err != nil {
		t.Fatalf("BuildTrussBuilt nodes=true: %v", err)
	}
	if repWithNodes.JointNodes != 8 {
		t.Fatalf("JointNodes = %d, want 8", repWithNodes.JointNodes)
	}
	// Joint nodes extend bounds to 0.5 + Radius*NodeScale = 0.5 + 0.025*1.5 = 0.5375.
	wantExtent := 0.5 + 0.025*1.5
	if math.Abs(repWithNodes.BoundsMax[1]-wantExtent) > 1e-3 {
		t.Fatalf("BoundsMax[1] = %v, want ~%v", repWithNodes.BoundsMax[1], wantExtent)
	}
	trssAssertMeshNormalsAndWinding(t, &bWithNodes.Drawables[0].Parts[0].Mesh)
}

func TestTrussKeepOriginal(t *testing.T) {
	bOnly := trssTestBoxBuilt(0.5)
	opts := DefaultTrussOptions()
	opts.FeatureAngleDeg = 15
	opts.KeepOriginal = false
	repOnly, err := BuildTrussBuilt(bOnly, opts)
	if err != nil {
		t.Fatalf("BuildTrussBuilt keep-original=false: %v", err)
	}

	bKeep := trssTestBoxBuilt(0.5)
	opts.KeepOriginal = true
	repKeep, err := BuildTrussBuilt(bKeep, opts)
	if err != nil {
		t.Fatalf("BuildTrussBuilt keep-original=true: %v", err)
	}
	if len(bKeep.Drawables[0].Parts) != 2 {
		t.Fatalf("parts = %d, want 2 (original + truss)", len(bKeep.Drawables[0].Parts))
	}
	if repKeep.TrianglesAfter != repOnly.TrianglesAfter+12 {
		t.Fatalf("KeepOriginal TrianglesAfter = %d, want %d (truss %d + original 12)",
			repKeep.TrianglesAfter, repOnly.TrianglesAfter+12, repOnly.TrianglesAfter)
	}
}

func TestTrussSides(t *testing.T) {
	b4 := trssTestBoxBuilt(0.5)
	opts4 := DefaultTrussOptions()
	opts4.FeatureAngleDeg = 15
	opts4.Sides = 4
	opts4.Nodes = false
	rep4, err := BuildTrussBuilt(b4, opts4)
	if err != nil {
		t.Fatalf("BuildTrussBuilt sides=4: %v", err)
	}
	// 12 edges * (2*4 side tris + 2*4 cap tris) = 192.
	if rep4.TrianglesAfter != 192 {
		t.Fatalf("sides=4 TrianglesAfter = %d, want 192", rep4.TrianglesAfter)
	}
	trssAssertMeshNormalsAndWinding(t, &b4.Drawables[0].Parts[0].Mesh)

	b8 := trssTestBoxBuilt(0.5)
	opts8 := DefaultTrussOptions()
	opts8.FeatureAngleDeg = 15
	opts8.Sides = 8
	opts8.Nodes = false
	rep8, err := BuildTrussBuilt(b8, opts8)
	if err != nil {
		t.Fatalf("BuildTrussBuilt sides=8: %v", err)
	}
	// 12 edges * (2*8 side tris + 2*8 cap tris) = 384.
	if rep8.TrianglesAfter != 384 {
		t.Fatalf("sides=8 TrianglesAfter = %d, want 384", rep8.TrianglesAfter)
	}
	trssAssertMeshNormalsAndWinding(t, &b8.Drawables[0].Parts[0].Mesh)
}

func TestTrussGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	out1 := filepath.Join(dir, "truss1.glb")
	out2 := filepath.Join(dir, "truss2.glb")

	glbIn, _, err := sceneexportglb.ExportGLB(trssTestBoxBuilt(0.5), nil)
	if err != nil {
		t.Fatalf("export input cube: %v", err)
	}
	if err := os.WriteFile(inPath, glbIn, 0o644); err != nil {
		t.Fatalf("write input cube: %v", err)
	}

	opts := DefaultTrussOptions()
	opts.FeatureAngleDeg = 15
	opts.Sides = 6
	opts.Nodes = true
	opts.KeepOriginal = true

	rep1, err := BuildTrussGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("BuildTrussGLB run 1: %v", err)
	}
	rep2, err := BuildTrussGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("BuildTrussGLB run 2: %v", err)
	}

	if rep1.KeptEdges != 12 || rep1.SkippedFlatEdges != 6 || rep1.JointNodes != 8 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.TrianglesAfter != rep2.TrianglesAfter {
		t.Fatalf("triangle mismatch across runs: %d vs %d", rep1.TrianglesAfter, rep2.TrianglesAfter)
	}

	bytes1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	bytes2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(bytes1, bytes2) {
		t.Fatalf("BuildTrussGLB output is not byte-deterministic (%d vs %d bytes)", len(bytes1), len(bytes2))
	}

	// Verify valid glTF/GLB round-trip via gltf.Load.
	doc, err := gltf.Load(bytes1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("expected meshes in round-tripped GLB")
	}
}

func TestTrussValidationErrors(t *testing.T) {
	b := trssTestBoxBuilt(0.5)
	cases := []struct {
		name string
		opts TrussOptions
	}{
		{"negative radius", TrussOptions{Radius: -0.01, Sides: 6, NodeScale: 1.25}},
		{"sides too small", TrussOptions{Radius: 0.02, Sides: 2, NodeScale: 1.25}},
		{"sides too large", TrussOptions{Radius: 0.02, Sides: 13, NodeScale: 1.25}},
		{"negative feature angle", TrussOptions{Radius: 0.02, Sides: 6, FeatureAngleDeg: -1, NodeScale: 1.25}},
		{"feature angle > 180", TrussOptions{Radius: 0.02, Sides: 6, FeatureAngleDeg: 181, NodeScale: 1.25}},
		{"node scale too small", TrussOptions{Radius: 0.02, Sides: 6, NodeScale: 0.2}},
		{"node scale too large", TrussOptions{Radius: 0.02, Sides: 6, NodeScale: 3.5}},
		{"invalid color", TrussOptions{Radius: 0.02, Sides: 6, NodeScale: 1.25, Color: "not-a-hex"}},
		{"metallic > 1", TrussOptions{Radius: 0.02, Sides: 6, NodeScale: 1.25, Metallic: 1.5}},
		{"roughness < 0", TrussOptions{Radius: 0.02, Sides: 6, NodeScale: 1.25, Roughness: -0.1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := BuildTrussBuilt(b, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
