package authormorph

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

func minsTestBoxMesh(half float32) render3d.Mesh {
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

func minsTestBoxBuilt(half float32) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	root.AddChild(node)
	m := minsTestBoxMesh(half)
	d := &scenemodel.Drawable{
		Node:   node,
		Object: "box",
		Parts: []scenemodel.Part{
			{
				Mesh:       m,
				MeshID:     0,
				MaterialID: 0,
				Material: scenemodel.Material{
					Name:      "hull_metal",
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.75, Z: 0.8, W: 1},
					Metallic:  0.8,
					Roughness: 0.3,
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

func TestMeshInsetBoxCountsAndOpenInner(t *testing.T) {
	// 12-triangle box with OpenInner=false -> 12 * 7 = 84 triangles.
	bClosed := minsTestBoxBuilt(0.5)
	repClosed, err := InsetBuilt(bClosed, InsetOptions{
		Thickness: 0.25,
		Depth:     0.0,
		OpenInner: false,
	})
	if err != nil {
		t.Fatalf("InsetBuilt closed: %v", err)
	}
	if repClosed.TrianglesBefore != 12 {
		t.Fatalf("TrianglesBefore = %d, want 12", repClosed.TrianglesBefore)
	}
	if repClosed.TrianglesAfter != 84 {
		t.Fatalf("TrianglesAfter = %d, want 84", repClosed.TrianglesAfter)
	}
	if got := len(bClosed.Drawables[0].Parts[0].Mesh.Indices) / 3; got != 84 {
		t.Fatalf("mesh index triangles = %d, want 84", got)
	}

	// Verify all vertex normals are unit length.
	for i, n := range bClosed.Drawables[0].Parts[0].Mesh.Normals {
		l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal[%d] not unit length: %v (len=%v)", i, n, l)
		}
	}

	// 12-triangle box with OpenInner=true -> 12 * 6 = 72 triangles.
	bOpen := minsTestBoxBuilt(0.5)
	repOpen, err := InsetBuilt(bOpen, InsetOptions{
		Thickness: 0.25,
		Depth:     0.0,
		OpenInner: true,
	})
	if err != nil {
		t.Fatalf("InsetBuilt open: %v", err)
	}
	if repOpen.TrianglesBefore != 12 {
		t.Fatalf("TrianglesBefore = %d, want 12", repOpen.TrianglesBefore)
	}
	if repOpen.TrianglesAfter != 72 {
		t.Fatalf("TrianglesAfter = %d, want 72", repOpen.TrianglesAfter)
	}
	if !repOpen.OpenInner {
		t.Fatalf("expected OpenInner=true in report")
	}
}

func TestMeshInsetPositiveAndNegativeDepth(t *testing.T) {
	// Positive depth = +0.1 expands a [-0.5, 0.5]^3 box to [-0.6, 0.6]^3 on all 6 sides.
	bPos := minsTestBoxBuilt(0.5)
	repPos, err := InsetBuilt(bPos, InsetOptions{
		Thickness: 0.2,
		Depth:     0.1,
	})
	if err != nil {
		t.Fatalf("InsetBuilt positive depth: %v", err)
	}
	for axis := range 3 {
		if math.Abs(repPos.BoundsMin[axis]-(-0.6)) > 1e-5 {
			t.Fatalf("positive depth BoundsMin[%d] = %.6f, want -0.6", axis, repPos.BoundsMin[axis])
		}
		if math.Abs(repPos.BoundsMax[axis]-0.6) > 1e-5 {
			t.Fatalf("positive depth BoundsMax[%d] = %.6f, want 0.6", axis, repPos.BoundsMax[axis])
		}
	}

	// Negative depth = -0.05 keeps outer bounds at [-0.5, 0.5]^3 while recessing inner vertices to ±0.45.
	bNeg := minsTestBoxBuilt(0.5)
	repNeg, err := InsetBuilt(bNeg, InsetOptions{
		Thickness: 0.2,
		Depth:     -0.05,
	})
	if err != nil {
		t.Fatalf("InsetBuilt negative depth: %v", err)
	}
	for axis := range 3 {
		if math.Abs(repNeg.BoundsMin[axis]-(-0.5)) > 1e-5 {
			t.Fatalf("negative depth BoundsMin[%d] = %.6f, want -0.5", axis, repNeg.BoundsMin[axis])
		}
		if math.Abs(repNeg.BoundsMax[axis]-0.5) > 1e-5 {
			t.Fatalf("negative depth BoundsMax[%d] = %.6f, want 0.5", axis, repNeg.BoundsMax[axis])
		}
	}
	foundRecessed := false
	for _, p := range bNeg.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.Z)-0.45) < 1e-4 && math.Abs(float64(p.X)) < 0.45 && math.Abs(float64(p.Y)) < 0.45 {
			foundRecessed = true
			break
		}
	}
	if !foundRecessed {
		t.Fatalf("expected recessed inner panel vertices at z=0.45")
	}
}

func TestMeshInsetAttributesAndMaterialFilter(t *testing.T) {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("multi")
	root.AddChild(node)
	m0 := minsTestBoxMesh(0.5)
	m1 := minsTestBoxMesh(0.5)
	n1 := len(m1.Positions)
	vcols := make([]math3d.Vec4, n1)
	joints := make([][4]uint16, n1)
	weights := make([]math3d.Vec4, n1)
	for i := range n1 {
		vcols[i] = math3d.Vec4{X: float32(i%4) / 3.0, Y: 0.5, Z: 1.0, W: 1.0}
		joints[i] = [4]uint16{uint16(i % 2), uint16((i + 1) % 2), 0, 0}
		weights[i] = math3d.Vec4{X: 0.75, Y: 0.25, Z: 0, W: 0}
	}
	m1.LinearColors = append([]math3d.Vec4(nil), vcols...)

	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"multi": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "multi",
				Parts: []scenemodel.Part{
					{
						Mesh:       m0,
						MeshID:     0,
						MaterialID: 0,
						Material:   scenemodel.Material{Name: "untouched"},
					},
					{
						Mesh:         m1,
						VertexColors: vcols,
						MeshID:       1,
						MaterialID:   1,
						Material:     scenemodel.Material{Name: "paneled", Metallic: 0.9, Roughness: 0.2},
						Skin:         &scenemodel.PartSkin{Joints: joints, Weights: weights},
					},
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}

	rep, err := InsetBuilt(b, InsetOptions{
		Thickness:        0.3,
		Depth:            0.05,
		MaterialIndex:    1,
		MaterialIndexSet: true,
	})
	if err != nil {
		t.Fatalf("InsetBuilt filtered: %v", err)
	}
	// Part 0 stays 12 tris, Part 1 becomes 12 * 7 = 84 tris -> total 96.
	if rep.TrianglesBefore != 24 || rep.TrianglesAfter != 96 {
		t.Fatalf("TrianglesBefore=%d TrianglesAfter=%d, want 24 -> 96", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	p0 := b.Drawables[0].Parts[0]
	p1 := b.Drawables[0].Parts[1]
	if len(p0.Mesh.Indices)/3 != 12 {
		t.Fatalf("part 0 should be unchanged (12 tris), got %d", len(p0.Mesh.Indices)/3)
	}
	if len(p1.Mesh.Indices)/3 != 84 {
		t.Fatalf("part 1 should be 84 tris, got %d", len(p1.Mesh.Indices)/3)
	}
	if p1.Material.Name != "paneled" || p1.Material.Metallic != 0.9 {
		t.Fatalf("material not preserved: %+v", p1.Material)
	}
	if len(p1.Mesh.UVs) != len(p1.Mesh.Positions) {
		t.Fatalf("UV count mismatch: %d vs %d", len(p1.Mesh.UVs), len(p1.Mesh.Positions))
	}
	if len(p1.VertexColors) != len(p1.Mesh.Positions) || len(p1.Mesh.LinearColors) != len(p1.Mesh.Positions) {
		t.Fatalf("vertex colors count mismatch: vcol=%d lin=%d pos=%d", len(p1.VertexColors), len(p1.Mesh.LinearColors), len(p1.Mesh.Positions))
	}
	if p1.Skin == nil || len(p1.Skin.Joints) != len(p1.Mesh.Positions) || len(p1.Skin.Weights) != len(p1.Mesh.Positions) {
		t.Fatalf("skin count mismatch")
	}
	for i, w := range p1.Skin.Weights {
		sum := float64(w.X) + float64(w.Y) + float64(w.Z) + float64(w.W)
		if math.Abs(sum-1.0) > 1e-4 {
			t.Fatalf("skin weight[%d] sum = %.6f, want 1.0", i, sum)
		}
	}
}

func TestMeshInsetGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	out1 := filepath.Join(dir, "inset1.glb")
	out2 := filepath.Join(dir, "inset2.glb")

	glbIn, _, err := sceneexportglb.ExportGLB(minsTestBoxBuilt(0.5), nil)
	if err != nil {
		t.Fatalf("ExportGLB fixture: %v", err)
	}
	if err := os.WriteFile(inPath, glbIn, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	opts := InsetOptions{
		Thickness:    0.2,
		ThicknessSet: true,
		Depth:        0.08,
		OpenInner:    false,
	}
	rep1, err := InsetGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("InsetGLB run 1: %v", err)
	}
	// The .glb names the six quads of the box, and each becomes a smaller one and four around it.
	if rep1.TrianglesBefore != 12 || rep1.TrianglesAfter != 6*5*2 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.Input != inPath || rep1.Output != out1 {
		t.Fatalf("unexpected paths in report: %+v", rep1)
	}

	rep2, err := InsetGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("InsetGLB run 2: %v", err)
	}
	if rep2.TrianglesAfter != rep1.TrianglesAfter || rep2.VerticesAfter != rep1.VerticesAfter {
		t.Fatalf("report mismatch between deterministic runs: %+v vs %+v", rep1, rep2)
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
		t.Fatalf("InsetGLB output is not byte-deterministic")
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("expected non-empty mesh primitives after round-trip")
	}
	if len(doc.Materials) == 0 {
		t.Fatalf("expected preserved material after round-trip")
	}
}

func TestMeshInsetErrors(t *testing.T) {
	b := minsTestBoxBuilt(0.5)
	badOpts := []InsetOptions{
		{Thickness: 0.0, ThicknessSet: true},
		{Thickness: 0.01, ThicknessSet: true},
		{Thickness: 0.96, ThicknessSet: true},
		{Thickness: -0.2, ThicknessSet: true},
		{Thickness: math.NaN(), ThicknessSet: true},
		{Thickness: math.Inf(1), ThicknessSet: true},
		{Thickness: 0.2, Depth: math.NaN()},
		{Thickness: 0.2, Depth: math.Inf(-1)},
		{Thickness: 0.2, MaterialIndex: -2, MaterialIndexSet: true},
	}
	for i, opts := range badOpts {
		if _, err := InsetBuilt(b, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}
	if _, err := InsetBuilt(nil, DefaultInsetOptions()); err == nil {
		t.Fatalf("expected error for nil Built")
	}
	if _, err := InsetGLB("", "out.glb", DefaultInsetOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := InsetGLB("in.glb", "", DefaultInsetOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

// TestMeshInsetDropsStaleDetailLevelMorphTargets checks that an inset, which adds vertices, drops a coarser detail level's own morph targets as it drops the part's, rather than leaving targets with one delta per vertex the level no longer has.
func TestMeshInsetDropsStaleDetailLevelMorphTargets(t *testing.T) {
	b := minsTestBoxBuilt(0.5)
	d := b.Drawables[0]
	p := &d.Parts[0]
	lift := func(m render3d.Mesh) []scenemodel.MorphTarget {
		dz := make([]math3d.Vec3, len(m.Positions))
		for i := range dz {
			dz[i] = math3d.Vec3{Z: 0.1}
		}
		return []scenemodel.MorphTarget{{Name: "lift", Positions: dz}}
	}
	for range 2 {
		p.LODs = append(p.LODs, scenemodel.PartLOD{Mesh: minsTestBoxMesh(0.5)})
	}
	if err := d.SetMorphTargets(0, lift(p.Mesh)); err != nil {
		t.Fatal(err)
	}
	if err := d.SetLODMorphTargets(0, 1, lift(p.LODs[1].Mesh)); err != nil {
		t.Fatal(err)
	}
	before := len(p.LODs[1].Mesh.Positions)
	if _, err := InsetBuilt(b, InsetOptions{Thickness: 0.25}); err != nil {
		t.Fatal(err)
	}
	if n := len(d.Parts[0].LODs[1].Mesh.Positions); n == before {
		t.Fatalf("detail level 1 kept %d vertices, the test needs an inset that adds vertices", n)
	}
	if targets := d.LODMorphTargets(0, 1); targets != nil {
		t.Fatalf("detail level 1 kept %d stale morph targets", len(targets))
	}
	if targets := d.MorphTargets(0); targets != nil {
		t.Fatalf("part kept %d stale morph targets", len(targets))
	}
}
