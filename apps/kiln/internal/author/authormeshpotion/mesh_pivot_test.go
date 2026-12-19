package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mpvtTestBoxMesh(minP, maxP math3d.Vec3) render3d.Mesh {
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}}},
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
	_ = m.GenerateTangents()
	return m
}

func mpvtTestBuiltBox(minP, maxP math3d.Vec3, withSkin, withLOD bool) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	root.AddChild(node)

	mesh := mpvtTestBoxMesh(minP, maxP)
	n := len(mesh.Positions)
	vcols := make([]math3d.Vec4, n)
	for i := range n {
		vcols[i] = math3d.Vec4{X: 0.25, Y: 0.5, Z: 0.75, W: 1}
	}
	mesh.LinearColors = append([]math3d.Vec4(nil), vcols...)

	var skin *scenemodel.PartSkin
	if withSkin {
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			joints[i] = [4]uint16{0, 1, 0, 0}
			weights[i] = math3d.Vec4{X: 0.7, Y: 0.3, Z: 0, W: 0}
		}
		skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
	}

	var lods []scenemodel.PartLOD
	if withLOD {
		lods = []scenemodel.PartLOD{{Mesh: mpvtTestBoxMesh(minP, maxP)}}
	}

	d := &scenemodel.Drawable{
		Node:   node,
		Object: "prop",
		Parts: []scenemodel.Part{
			{
				Mesh:         mesh,
				VertexColors: vcols,
				LODs:         lods,
				MeshID:       0,
				MaterialID:   0,
				Material: scenemodel.Material{
					Name:      "wood",
					BaseColor: math3d.Vec4{X: 0.6, Y: 0.4, Z: 0.2, W: 1},
					Metallic:  0.1,
					Roughness: 0.7,
				},
				Skin: skin,
			},
		},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
}

func mpvtAssertVec3Near(t *testing.T, label string, got, want [3]float64, tol float64) {
	t.Helper()
	for i := range 3 {
		if math.Abs(got[i]-want[i]) > tol {
			t.Fatalf("%s[%d] = %.6f, want %.6f (got=%v want=%v)", label, i, got[i], want[i], got, want)
		}
	}
}

func TestMeshPivotParseAndPresets(t *testing.T) {
	presets := MeshPivotPresets()
	if len(presets) != 8 {
		t.Fatalf("MeshPivotPresets() len = %d, want 8", len(presets))
	}
	for _, p := range presets {
		got, err := ParseMeshPivotPreset("  " + string(p) + " ")
		if err != nil || got != p {
			t.Fatalf("ParseMeshPivotPreset(%q) = (%q, %v), want (%q, nil)", p, got, err, p)
		}
	}
	if got, err := ParseMeshPivotPreset("BOTTOM-CENTER"); err != nil || got != MeshPivotBottomCenter {
		t.Fatalf("ParseMeshPivotPreset uppercase failed: (%q, %v)", got, err)
	}
	if _, err := ParseMeshPivotPreset(""); err == nil {
		t.Fatalf("expected error for empty preset")
	}
	if _, err := ParseMeshPivotPreset("unknown"); err == nil {
		t.Fatalf("expected error for unknown preset")
	}
}

func TestMeshPivotAllPresets(t *testing.T) {
	// Box spanning X:[2, 4], Y:[1, 5], Z:[-3, -1].
	// Center is (3, 3, -2).
	minP := math3d.Vec3{X: 2, Y: 1, Z: -3}
	maxP := math3d.Vec3{X: 4, Y: 5, Z: -1}

	cases := []struct {
		name      string
		opts      MeshPivotOptions
		wantPivot [3]float64
		wantDelta [3]float64
		wantMin   [3]float64
		wantMax   [3]float64
	}{
		{
			name:      "bottom-center",
			opts:      MeshPivotOptions{Preset: MeshPivotBottomCenter},
			wantPivot: [3]float64{3, 1, -2},
			wantDelta: [3]float64{-3, -1, 2},
			wantMin:   [3]float64{-1, 0, -1},
			wantMax:   [3]float64{1, 4, 1},
		},
		{
			name:      "center",
			opts:      MeshPivotOptions{Preset: MeshPivotCenter},
			wantPivot: [3]float64{3, 3, -2},
			wantDelta: [3]float64{-3, -3, 2},
			wantMin:   [3]float64{-1, -2, -1},
			wantMax:   [3]float64{1, 2, 1},
		},
		{
			name:      "top-center",
			opts:      MeshPivotOptions{Preset: MeshPivotTopCenter},
			wantPivot: [3]float64{3, 5, -2},
			wantDelta: [3]float64{-3, -5, 2},
			wantMin:   [3]float64{-1, -4, -1},
			wantMax:   [3]float64{1, 0, 1},
		},
		{
			name:      "min-corner",
			opts:      MeshPivotOptions{Preset: MeshPivotMinCorner},
			wantPivot: [3]float64{2, 1, -3},
			wantDelta: [3]float64{-2, -1, 3},
			wantMin:   [3]float64{0, 0, 0},
			wantMax:   [3]float64{2, 4, 2},
		},
		{
			name:      "max-corner",
			opts:      MeshPivotOptions{Preset: MeshPivotMaxCorner},
			wantPivot: [3]float64{4, 5, -1},
			wantDelta: [3]float64{-4, -5, 1},
			wantMin:   [3]float64{-2, -4, -2},
			wantMax:   [3]float64{0, 0, 0},
		},
		{
			name:      "front-bottom",
			opts:      MeshPivotOptions{Preset: MeshPivotFrontBottom},
			wantPivot: [3]float64{3, 1, -1},
			wantDelta: [3]float64{-3, -1, 1},
			wantMin:   [3]float64{-1, 0, -2},
			wantMax:   [3]float64{1, 4, 0},
		},
		{
			name:      "back-bottom",
			opts:      MeshPivotOptions{Preset: MeshPivotBackBottom},
			wantPivot: [3]float64{3, 1, -3},
			wantDelta: [3]float64{-3, -1, 3},
			wantMin:   [3]float64{-1, 0, 0},
			wantMax:   [3]float64{1, 4, 2},
		},
		{
			name:      "custom",
			opts:      MeshPivotOptions{Preset: MeshPivotCustom, X: 2.5, Y: 2.0, Z: -2.5},
			wantPivot: [3]float64{2.5, 2.0, -2.5},
			wantDelta: [3]float64{-2.5, -2.0, 2.5},
			wantMin:   [3]float64{-0.5, -1.0, -0.5},
			wantMax:   [3]float64{1.5, 3.0, 1.5},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			built := mpvtTestBuiltBox(minP, maxP, false, false)
			rep, err := AlignMeshPivotBuilt(built, tc.opts)
			if err != nil {
				t.Fatalf("AlignMeshPivotBuilt(%s): %v", tc.name, err)
			}
			if rep.Vertices != 24 || rep.Primitives != 1 || rep.Preset != tc.opts.Preset {
				t.Fatalf("unexpected metadata: %+v", rep)
			}
			mpvtAssertVec3Near(t, "MinBefore", rep.MinBefore, [3]float64{2, 1, -3}, 1e-5)
			mpvtAssertVec3Near(t, "MaxBefore", rep.MaxBefore, [3]float64{4, 5, -1}, 1e-5)
			mpvtAssertVec3Near(t, "Pivot", rep.Pivot, tc.wantPivot, 1e-5)
			mpvtAssertVec3Near(t, "Delta", rep.Delta, tc.wantDelta, 1e-5)
			mpvtAssertVec3Near(t, "MinAfter", rep.MinAfter, tc.wantMin, 1e-5)
			mpvtAssertVec3Near(t, "MaxAfter", rep.MaxAfter, tc.wantMax, 1e-5)
		})
	}
}

func TestMeshPivotCenterCentroidAndOffset(t *testing.T) {
	// Build a single triangle mesh with 3 vertices at X=0 and 1 extra triangle with 3 vertices at X=0,
	// plus 1 vertex at X=10 -> bounding box center X=5, vertex centroid X = 10/6 = 1.666667.
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("asym")
	root.AddChild(node)
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 0, Y: 2, Z: 0},
			{X: 0, Y: 0, Z: 2},
			{X: 0, Y: 1, Z: 1},
			{X: 0, Y: 2, Z: 2},
			{X: 10, Y: 0, Z: 0},
		},
		Indices: []uint32{0, 1, 2, 3, 4, 5},
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"asym": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "asym",
				Parts:  []scenemodel.Part{{Mesh: mesh}},
			},
		},
		Meshes: 1,
	}

	rep, err := AlignMeshPivotBuilt(built, MeshPivotOptions{
		Preset:   MeshPivotCenter,
		Centroid: true,
		OffsetX:  0.5,
		OffsetY:  -0.25,
		OffsetZ:  1.0,
	})
	if err != nil {
		t.Fatalf("AlignMeshPivotBuilt centroid: %v", err)
	}
	wantPivot := [3]float64{10.0 / 6.0, 5.0 / 6.0, 5.0 / 6.0}
	wantDelta := [3]float64{-wantPivot[0] + 0.5, -wantPivot[1] - 0.25, -wantPivot[2] + 1.0}
	mpvtAssertVec3Near(t, "Pivot", rep.Pivot, wantPivot, 1e-5)
	mpvtAssertVec3Near(t, "Delta", rep.Delta, wantDelta, 1e-5)
	mpvtAssertVec3Near(t, "MinAfter", rep.MinAfter, [3]float64{wantDelta[0], wantDelta[1], wantDelta[2]}, 1e-5)
	mpvtAssertVec3Near(t, "MaxAfter", rep.MaxAfter, [3]float64{10 + wantDelta[0], 2 + wantDelta[1], 2 + wantDelta[2]}, 1e-5)
}

func TestMeshPivotPreservesAttributesAndSkinning(t *testing.T) {
	built := mpvtTestBuiltBox(math3d.Vec3{X: 1, Y: 2, Z: 3}, math3d.Vec3{X: 3, Y: 6, Z: 5}, true, true)
	part := &built.Drawables[0].Parts[0]

	origNormals := append([]math3d.Vec3(nil), part.Mesh.Normals...)
	origUVs := append([]math3d.Vec2(nil), part.Mesh.UVs...)
	origTangents := append([]math3d.Vec4(nil), part.Mesh.Tangents...)
	origColors := append([]math3d.Vec4(nil), part.VertexColors...)
	origIndices := append([]uint32(nil), part.Mesh.Indices...)
	origJoints := append([][4]uint16(nil), part.Skin.Joints...)
	origWeights := append([]math3d.Vec4(nil), part.Skin.Weights...)
	origMat := part.Material

	rep, err := AlignMeshPivotBuilt(built, DefaultMeshPivotOptions())
	if err != nil {
		t.Fatalf("AlignMeshPivotBuilt: %v", err)
	}
	mpvtAssertVec3Near(t, "MinAfter", rep.MinAfter, [3]float64{-1, 0, -1}, 1e-5)
	mpvtAssertVec3Near(t, "MaxAfter", rep.MaxAfter, [3]float64{1, 4, 1}, 1e-5)

	// Verify LOD positions were shifted identically to the primary mesh.
	for i := range part.Mesh.Positions {
		if part.Mesh.Positions[i] != part.LODs[0].Mesh.Positions[i] {
			t.Fatalf("LOD position %d mismatch: got %v want %v", i, part.LODs[0].Mesh.Positions[i], part.Mesh.Positions[i])
		}
	}

	// Verify all non-position attributes and skinning remain untouched.
	for i := range origNormals {
		if part.Mesh.Normals[i] != origNormals[i] {
			t.Fatalf("normal %d changed", i)
		}
		if part.Mesh.UVs[i] != origUVs[i] {
			t.Fatalf("uv %d changed", i)
		}
		if part.Mesh.Tangents[i] != origTangents[i] {
			t.Fatalf("tangent %d changed", i)
		}
		if part.VertexColors[i] != origColors[i] {
			t.Fatalf("vertex color %d changed", i)
		}
		if part.Skin.Joints[i] != origJoints[i] || part.Skin.Weights[i] != origWeights[i] {
			t.Fatalf("skin %d changed", i)
		}
	}
	for i := range origIndices {
		if part.Mesh.Indices[i] != origIndices[i] {
			t.Fatalf("index %d changed", i)
		}
	}
	if part.Material != origMat {
		t.Fatalf("material changed: got %+v want %+v", part.Material, origMat)
	}
}

func TestMeshPivotMultiPrimitiveAndNodeTransform(t *testing.T) {
	root := scene3d.NewNode("root")
	n1 := scene3d.NewNode("part1")
	n1.SetPosition(math3d.Vec3{X: 10, Y: 0, Z: 0})
	n2 := scene3d.NewNode("part2")
	n2.SetPosition(math3d.Vec3{X: 14, Y: 2, Z: 0})
	root.AddChild(n1)
	root.AddChild(n2)

	// World bounds: n1 spans X:[9,11] Y:[0,2] Z:[-1,1]; n2 spans X:[13,15] Y:[2,4] Z:[-1,1].
	// Global world bounds: X:[9,15] Y:[0,4] Z:[-1,1], bottom-center = (12, 0, 0).
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"part1": n1, "part2": n2},
		Drawables: []*scenemodel.Drawable{
			{Node: n1, Object: "part1", Parts: []scenemodel.Part{{Mesh: mpvtTestBoxMesh(math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 2, Z: 1})}}},
			{Node: n2, Object: "part2", Parts: []scenemodel.Part{{Mesh: mpvtTestBoxMesh(math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 2, Z: 1})}}},
		},
		Meshes: 2,
	}

	rep, err := AlignMeshPivotBuilt(built, MeshPivotOptions{Preset: MeshPivotBottomCenter})
	if err != nil {
		t.Fatalf("AlignMeshPivotBuilt: %v", err)
	}
	if rep.Primitives != 2 || rep.Vertices != 48 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	mpvtAssertVec3Near(t, "MinBefore", rep.MinBefore, [3]float64{9, 0, -1}, 1e-5)
	mpvtAssertVec3Near(t, "MaxBefore", rep.MaxBefore, [3]float64{15, 4, 1}, 1e-5)
	mpvtAssertVec3Near(t, "Delta", rep.Delta, [3]float64{-12, 0, 0}, 1e-5)
	mpvtAssertVec3Near(t, "MinAfter", rep.MinAfter, [3]float64{-3, 0, -1}, 1e-5)
	mpvtAssertVec3Near(t, "MaxAfter", rep.MaxAfter, [3]float64{3, 4, 1}, 1e-5)
}

func TestMeshPivotGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outA := filepath.Join(dir, "out-a.glb")
	outB := filepath.Join(dir, "out-b.glb")

	built := mpvtTestBuiltBox(math3d.Vec3{X: 2, Y: 1, Z: -3}, math3d.Vec3{X: 4, Y: 5, Z: -1}, false, false)
	raw, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, raw, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := MeshPivotOptions{Preset: MeshPivotBottomCenter}
	repA, err := AlignMeshPivotGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("AlignMeshPivotGLB A: %v", err)
	}
	repB, err := AlignMeshPivotGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("AlignMeshPivotGLB B: %v", err)
	}
	if repA.Output != outA || repB.Output != outB {
		t.Fatalf("unexpected outputs: %q / %q", repA.Output, repB.Output)
	}
	mpvtAssertVec3Near(t, "MinAfter", repA.MinAfter, [3]float64{-1, 0, -1}, 1e-5)
	mpvtAssertVec3Near(t, "MaxAfter", repA.MaxAfter, [3]float64{1, 4, 1}, 1e-5)

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("AlignMeshPivotGLB output is not deterministic")
	}
	if _, err := gltf.Load(bytesA, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}

func TestMeshPivotValidationErrors(t *testing.T) {
	if _, err := AlignMeshPivotBuilt(nil, DefaultMeshPivotOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	built := mpvtTestBuiltBox(math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1}, false, false)
	if _, err := AlignMeshPivotBuilt(built, MeshPivotOptions{Preset: "bogus"}); err == nil {
		t.Fatalf("expected error for invalid preset")
	}
	if _, err := AlignMeshPivotBuilt(built, MeshPivotOptions{Preset: MeshPivotCustom, X: math.NaN()}); err == nil {
		t.Fatalf("expected error for NaN custom X")
	}
	if _, err := AlignMeshPivotBuilt(built, MeshPivotOptions{OffsetY: math.Inf(1)}); err == nil {
		t.Fatalf("expected error for Inf offset Y")
	}
	if _, err := AlignMeshPivotGLB("", "out.glb", DefaultMeshPivotOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := AlignMeshPivotGLB("in.glb", "", DefaultMeshPivotOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
