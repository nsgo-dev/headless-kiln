package authormeshcolorbake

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

func out3TestCubeMesh(half float32) render3d.Mesh {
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
	_ = m.GenerateTangents()
	return m
}

func out3TestCubeBuilt(half float32, withSkin bool) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)

	mesh := out3TestCubeMesh(half)
	n := len(mesh.Positions)
	vcols := make([]math3d.Vec4, n)
	for i := range n {
		vcols[i] = math3d.Vec4{X: 0.9, Y: 0.4, Z: 0.2, W: 1}
	}
	mesh.LinearColors = append([]math3d.Vec4(nil), vcols...)

	var skin *scenemodel.PartSkin
	if withSkin {
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			joints[i] = [4]uint16{0, 1, 0, 0}
			weights[i] = math3d.Vec4{X: 0.75, Y: 0.25, Z: 0, W: 0}
		}
		skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
	}

	d := &scenemodel.Drawable{
		Node:   node,
		Object: "cube",
		Parts: []scenemodel.Part{
			{
				Mesh:         mesh,
				VertexColors: vcols,
				MeshID:       0,
				MaterialID:   0,
				Material: scenemodel.Material{
					Name:      "hero_mat",
					BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.3, W: 1},
					Metallic:  0.1,
					Roughness: 0.5,
				},
				Skin: skin,
			},
		},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
}

func out3SignedVolume(m *render3d.Mesh) float64 {
	vol := 0.0
	tc := out3TriCount(m)
	for t := range tc {
		i0, i1, i2 := out3TriIndices(m, t)
		a := out3Vec3To64(m.Positions[i0])
		b := out3Vec3To64(m.Positions[i1])
		c := out3Vec3To64(m.Positions[i2])
		// det(a, b, c) / 6
		cx := b[1]*c[2] - b[2]*c[1]
		cy := b[2]*c[0] - b[0]*c[2]
		cz := b[0]*c[1] - b[1]*c[0]
		vol += (a[0]*cx + a[1]*cy + a[2]*cz) / 6.0
	}
	return vol
}

func TestOutline3DCubeCombined(t *testing.T) {
	b := out3TestCubeBuilt(0.5, true)
	opts := DefaultOutline3DOptions()
	opts.Thickness = 0.03
	opts.Color = "#111114"
	opts.ShellOnly = false

	rep, err := GenerateOutline3DBuilt(b, opts)
	if err != nil {
		t.Fatalf("GenerateOutline3DBuilt: %v", err)
	}
	if rep.OriginalTriangles != 12 || rep.OutlineTriangles != 12 || rep.TotalTriangles != 24 {
		t.Fatalf("triangles = (orig %d, outline %d, total %d), want (12, 12, 24)",
			rep.OriginalTriangles, rep.OutlineTriangles, rep.TotalTriangles)
	}

	parts := b.Drawables[0].Parts
	if len(parts) != 2 {
		t.Fatalf("parts = %d, want 2", len(parts))
	}
	orig := parts[0]
	shell := parts[1]

	if orig.Material.Name != "hero_mat" {
		t.Fatalf("original material name = %q, want hero_mat", orig.Material.Name)
	}
	if shell.Material.Name != "outline_hull" {
		t.Fatalf("outline material name = %q, want outline_hull", shell.Material.Name)
	}
	if shell.Material.Roughness != 1.0 || shell.Material.Metallic != 0.0 || shell.Material.DoubleSided {
		t.Fatalf("unexpected outline material properties: roughness=%v metallic=%v doubleSided=%v",
			shell.Material.Roughness, shell.Material.Metallic, shell.Material.DoubleSided)
	}
	if !shell.Material.Unlit {
		t.Fatalf("expected outline material Unlit=true")
	}

	// Verify attributes and skinning weights are preserved on both original and shell parts.
	if len(shell.Mesh.UVs) != len(orig.Mesh.UVs) || len(shell.Mesh.Tangents) != len(orig.Mesh.Tangents) {
		t.Fatalf("UVs/Tangents count mismatch between original and shell")
	}
	if len(shell.VertexColors) != len(orig.VertexColors) || len(shell.Mesh.LinearColors) != len(orig.Mesh.LinearColors) {
		t.Fatalf("VertexColors count mismatch between original and shell")
	}
	if shell.Skin == nil || len(shell.Skin.Joints) != len(orig.Skin.Joints) || len(shell.Skin.Weights) != len(orig.Skin.Weights) {
		t.Fatalf("skinning weights not preserved on outline shell")
	}
	for i := range orig.Skin.Joints {
		if shell.Skin.Joints[i] != orig.Skin.Joints[i] || shell.Skin.Weights[i] != orig.Skin.Weights[i] {
			t.Fatalf("skin mismatch at vertex %d", i)
		}
	}

	// Original volume should remain +1.0; outline shell should have strictly negative volume (inverted winding).
	origVol := out3SignedVolume(&orig.Mesh)
	shellVol := out3SignedVolume(&shell.Mesh)
	if math.Abs(origVol-1.0) > 1e-4 {
		t.Fatalf("original signed volume = %v, want 1.0", origVol)
	}
	if shellVol >= -1.0 {
		t.Fatalf("expected shell signed volume < -1.0 (inverted & inflated), got %v", shellVol)
	}

	// Verify bounds expanded uniformly on all 6 faces by thickness / sqrt(3).
	wantExpand := opts.Thickness / math.Sqrt(3.0)
	for axis := range 3 {
		if math.Abs(rep.BoundsBefore[0][axis]-(-0.5)) > 1e-5 || math.Abs(rep.BoundsBefore[1][axis]-0.5) > 1e-5 {
			t.Fatalf("BoundsBefore[%d] = [%v, %v], want [-0.5, 0.5]", axis, rep.BoundsBefore[0][axis], rep.BoundsBefore[1][axis])
		}
		wantMin := -0.5 - wantExpand
		wantMax := 0.5 + wantExpand
		if math.Abs(rep.BoundsAfter[0][axis]-wantMin) > 1e-5 || math.Abs(rep.BoundsAfter[1][axis]-wantMax) > 1e-5 {
			t.Fatalf("BoundsAfter[%d] = [%v, %v], want [%v, %v]", axis, rep.BoundsAfter[0][axis], rep.BoundsAfter[1][axis], wantMin, wantMax)
		}
	}
}

func TestOutline3DCubeShellOnlyAndZeroCracks(t *testing.T) {
	b := out3TestCubeBuilt(0.5, false)
	origPositions := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)
	origNormals := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Normals...)

	opts := DefaultOutline3DOptions()
	opts.Thickness = 0.04
	opts.ShellOnly = true

	rep, err := GenerateOutline3DBuilt(b, opts)
	if err != nil {
		t.Fatalf("GenerateOutline3DBuilt shell-only: %v", err)
	}
	if rep.OriginalTriangles != 12 || rep.OutlineTriangles != 12 || rep.TotalTriangles != 12 {
		t.Fatalf("shell-only triangles = (orig %d, outline %d, total %d), want (12, 12, 12)",
			rep.OriginalTriangles, rep.OutlineTriangles, rep.TotalTriangles)
	}
	if len(b.Drawables[0].Parts) != 1 {
		t.Fatalf("shell-only parts = %d, want 1", len(b.Drawables[0].Parts))
	}

	shell := b.Drawables[0].Parts[0].Mesh
	vol := out3SignedVolume(&shell)
	if vol >= -1.0 {
		t.Fatalf("expected strictly negative signed volume < -1.0 for inverted shell, got %v", vol)
	}

	// Verify negated normals on the outline primitive.
	for i, n := range shell.Normals {
		on := origNormals[i]
		if math.Abs(float64(n.X+on.X)) > 1e-5 || math.Abs(float64(n.Y+on.Y)) > 1e-5 || math.Abs(float64(n.Z+on.Z)) > 1e-5 {
			t.Fatalf("shell normal[%d] = %v, want negated %v", i, n, on)
		}
	}

	// Verify coincident box corners stay sealed (zero cracks!):
	// every group of vertices that shared an original corner must share the exact same displaced corner position.
	expectedDelta := opts.Thickness / math.Sqrt(3.0)
	cornerGroups := make(map[[3]int][]math3d.Vec3)
	for i, op := range origPositions {
		key := [3]int{
			int(math.Round(float64(op.X) * 2)),
			int(math.Round(float64(op.Y) * 2)),
			int(math.Round(float64(op.Z) * 2)),
		}
		cornerGroups[key] = append(cornerGroups[key], shell.Positions[i])
	}
	if len(cornerGroups) != 8 {
		t.Fatalf("expected 8 cube corners, got %d", len(cornerGroups))
	}
	for key, pts := range cornerGroups {
		if len(pts) != 3 {
			t.Fatalf("corner %v has %d vertices, want 3", key, len(pts))
		}
		ref := pts[0]
		wantX := float64(key[0]) * (0.5 + expectedDelta)
		wantY := float64(key[1]) * (0.5 + expectedDelta)
		wantZ := float64(key[2]) * (0.5 + expectedDelta)
		for j, p := range pts {
			if math.Abs(float64(p.X)-wantX) > 1e-5 || math.Abs(float64(p.Y)-wantY) > 1e-5 || math.Abs(float64(p.Z)-wantZ) > 1e-5 {
				t.Fatalf("corner %v vert %d = %v, want (%v,%v,%v)", key, j, p, wantX, wantY, wantZ)
			}
			if math.Abs(float64(p.X-ref.X)) > 1e-6 || math.Abs(float64(p.Y-ref.Y)) > 1e-6 || math.Abs(float64(p.Z-ref.Z)) > 1e-6 {
				t.Fatalf("corner %v split crack detected: %v vs %v", key, p, ref)
			}
		}
	}
}

func TestOutline3DGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	out1 := filepath.Join(dir, "outline1.glb")
	out2 := filepath.Join(dir, "outline2.glb")

	glbIn, _, err := sceneexportglb.ExportGLB(out3TestCubeBuilt(0.5, false), nil)
	if err != nil {
		t.Fatalf("export input cube: %v", err)
	}
	if err := os.WriteFile(inPath, glbIn, 0o644); err != nil {
		t.Fatalf("write input cube: %v", err)
	}

	opts := DefaultOutline3DOptions()
	opts.Thickness = 0.02
	opts.Color = "#1a1a22"

	rep1, err := GenerateOutline3DGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("GenerateOutline3DGLB run 1: %v", err)
	}
	rep2, err := GenerateOutline3DGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("GenerateOutline3DGLB run 2: %v", err)
	}

	if rep1.OriginalTriangles != 12 || rep1.OutlineTriangles != 12 || rep1.TotalTriangles != 24 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.TotalTriangles != rep2.TotalTriangles {
		t.Fatalf("triangle mismatch across runs: %d vs %d", rep1.TotalTriangles, rep2.TotalTriangles)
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
		t.Fatalf("GenerateOutline3DGLB output is not byte-deterministic (%d vs %d bytes)", len(bytes1), len(bytes2))
	}

	doc, err := gltf.Load(bytes1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("expected meshes in round-tripped GLB")
	}
	foundOutlineMat := false
	for _, mat := range doc.Materials {
		if mat.Name == "outline_hull" {
			foundOutlineMat = true
			if mat.DoubleSided {
				t.Fatalf("round-tripped outline_hull material should have DoubleSided=false")
			}
		}
	}
	if !foundOutlineMat {
		t.Fatalf("round-tripped GLB missing outline_hull material")
	}
}

func TestOutline3DValidationErrors(t *testing.T) {
	b := out3TestCubeBuilt(0.5, false)
	if _, err := GenerateOutline3DBuilt(nil, DefaultOutline3DOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	cases := []struct {
		name string
		opts Outline3DOptions
	}{
		{"negative thickness", Outline3DOptions{Thickness: -0.01}},
		{"nan thickness", Outline3DOptions{Thickness: math.NaN()}},
		{"inf thickness", Outline3DOptions{Thickness: math.Inf(1)}},
		{"negative weld tol", Outline3DOptions{Thickness: 0.015, WeldTol: -1e-5}},
		{"invalid color", Outline3DOptions{Thickness: 0.015, Color: "not-hex"}},
		{"short color", Outline3DOptions{Thickness: 0.015, Color: "#123"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := GenerateOutline3DBuilt(b, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := GenerateOutline3DGLB("", "out.glb", DefaultOutline3DOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := GenerateOutline3DGLB("in.glb", "", DefaultOutline3DOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
