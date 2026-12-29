package authorglb

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func muvcTestBuiltFromMesh(m render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("quad")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quad": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "quad",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func muvcTestUnitQuad() render3d.Mesh {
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
			{X: 0, Y: 1},
			{X: 1, Y: 1},
			{X: 1, Y: 0},
			{X: 0, Y: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func muvcAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %.6f, want %.6f (tol %.6f)", label, got, want, tol)
	}
}

func TestMeshUVCheckCleanQuad(t *testing.T) {
	built := muvcTestBuiltFromMesh(muvcTestUnitQuad())
	opts := DefaultMeshUVCheckOptions()
	opts.RequireUnitBox = true
	opts.NoOverlaps = true
	opts.NoFlipped = true
	opts.NoDegenerate = true
	opts.MinCoverage = 0.9

	rep, err := CheckMeshUVBuilt(built, opts)
	if err != nil {
		t.Fatalf("CheckMeshUVBuilt: %v", err)
	}
	if !rep.HasUVs {
		t.Fatal("HasUVs = false, want true")
	}
	if rep.Vertices != 4 || rep.Triangles != 2 {
		t.Fatalf("verts=%d tris=%d, want 4, 2", rep.Vertices, rep.Triangles)
	}
	if rep.OutOfUnitBoxVerts != 0 {
		t.Errorf("OutOfUnitBoxVerts = %d, want 0", rep.OutOfUnitBoxVerts)
	}
	if rep.FlippedTriangles != 0 {
		t.Errorf("FlippedTriangles = %d, want 0", rep.FlippedTriangles)
	}
	if rep.DegenerateUVTris != 0 {
		t.Errorf("DegenerateUVTris = %d, want 0", rep.DegenerateUVTris)
	}
	if rep.OverlappingPairs != 0 {
		t.Errorf("OverlappingPairs = %d, want 0", rep.OverlappingPairs)
	}
	muvcAssertNear(t, "TotalUVArea", rep.TotalUVArea, 1.0, 1e-6)
	muvcAssertNear(t, "Coverage", rep.Coverage, 1.0, 1e-6)
	muvcAssertNear(t, "TexelDensityMin", rep.TexelDensityMin, 1024.0, 1e-3)
	muvcAssertNear(t, "TexelDensityMax", rep.TexelDensityMax, 1024.0, 1e-3)
	muvcAssertNear(t, "TexelDensityAvg", rep.TexelDensityAvg, 1024.0, 1e-3)
	muvcAssertNear(t, "TexelDensityRatio", rep.TexelDensityRatio, 1.0, 1e-6)
	if !rep.Pass || len(rep.Violations) != 0 {
		t.Fatalf("Pass=%v Violations=%v, want pass", rep.Pass, rep.Violations)
	}
}

func TestMeshUVCheckOverlappingTriangles(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1},
			{Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.1, Y: 0.1}, {X: 0.8, Y: 0.1}, {X: 0.1, Y: 0.8},
			{X: 0.2, Y: 0.2}, {X: 0.9, Y: 0.2}, {X: 0.2, Y: 0.9},
		},
		Indices: []uint32{0, 1, 2, 3, 4, 5},
	}
	built := muvcTestBuiltFromMesh(m)

	opts := DefaultMeshUVCheckOptions()
	opts.NoOverlaps = true
	rep, err := CheckMeshUVBuilt(built, opts)
	if err != nil {
		t.Fatalf("CheckMeshUVBuilt: %v", err)
	}
	if rep.OverlappingPairs < 1 {
		t.Fatalf("OverlappingPairs = %d, want >= 1", rep.OverlappingPairs)
	}
	if rep.Pass {
		t.Fatal("Pass = true, want false when NoOverlaps is enabled")
	}
	if len(rep.Violations) != 1 {
		t.Fatalf("Violations = %v, want 1 violation", rep.Violations)
	}
}

func TestMeshUVCheckFlippedTriangle(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		// V rises with the face although it points down in the image, so the texture stands on its head and reads mirrored.
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2},
	}
	built := muvcTestBuiltFromMesh(m)

	opts := DefaultMeshUVCheckOptions()
	opts.NoFlipped = true
	rep, err := CheckMeshUVBuilt(built, opts)
	if err != nil {
		t.Fatalf("CheckMeshUVBuilt: %v", err)
	}
	if rep.FlippedTriangles != 1 {
		t.Fatalf("FlippedTriangles = %d, want 1", rep.FlippedTriangles)
	}
	if rep.Pass {
		t.Fatal("Pass = true, want false when NoFlipped is enabled")
	}
}

// TestMeshUVCheckRoundedSliver has a triangle so thin that rounding its corners to float32 turned it round, as kiln boolean leaves along a cut: it has no direction to read in, while one a thousand times as wide has.
func TestMeshUVCheckRoundedSliver(t *testing.T) {
	for width, flipped := range map[float32]int{6e-8: 0, 6e-5: 1} {
		m := render3d.Mesh{
			Positions: []math3d.Vec3{{X: 0.31126490}, {X: 0.31126490 + width, Z: width}, {X: 0.32568401, Z: 0.08}},
			Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}},
			UVs:       []math3d.Vec2{{X: 0.31126490, Y: 0.1}, {X: 0.31126490 + width, Y: 0.1}, {X: 0.32568401, Y: 0.18}},
			Indices:   []uint32{0, 1, 2},
		}
		rep, err := CheckMeshUVBuilt(muvcTestBuiltFromMesh(m), DefaultMeshUVCheckOptions())
		if err != nil {
			t.Fatal(err)
		}
		if rep.FlippedTriangles != flipped || rep.DegenerateUVTris != 1-flipped {
			t.Errorf("a triangle %g wide: %d mirrored and %d without UV area, want %d and %d", width, rep.FlippedTriangles, rep.DegenerateUVTris, flipped, 1-flipped)
		}
	}
}

// TestMeshUVCheckMirroringNode checks a node that mirrors its mesh, which turns round what reads mirrored.
func TestMeshUVCheckMirroringNode(t *testing.T) {
	built := muvcTestBuiltFromMesh(muvcTestUnitQuad())
	built.Drawables[0].Node.SetScale(math3d.Vec3{X: -1, Y: 1, Z: 1})
	rep, err := CheckMeshUVBuilt(built, DefaultMeshUVCheckOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.FlippedTriangles != 2 {
		t.Errorf("FlippedTriangles = %d, want 2", rep.FlippedTriangles)
	}
	built.Drawables[0].Skin = &scenemodel.Skin{}
	if rep, err = CheckMeshUVBuilt(built, DefaultMeshUVCheckOptions()); err != nil {
		t.Fatal(err)
	}
	if rep.FlippedTriangles != 0 {
		t.Errorf("a skinned mesh under a mirroring node has FlippedTriangles = %d, want 0", rep.FlippedTriangles)
	}
}

func TestMeshUVCheckOutOfUnitBox(t *testing.T) {
	m := muvcTestUnitQuad()
	m.UVs[1] = math3d.Vec2{X: 1.5, Y: 0.5}
	built := muvcTestBuiltFromMesh(m)

	opts := DefaultMeshUVCheckOptions()
	opts.RequireUnitBox = true
	rep, err := CheckMeshUVBuilt(built, opts)
	if err != nil {
		t.Fatalf("CheckMeshUVBuilt: %v", err)
	}
	if rep.OutOfUnitBoxVerts < 1 {
		t.Fatalf("OutOfUnitBoxVerts = %d, want >= 1", rep.OutOfUnitBoxVerts)
	}
	if rep.Pass {
		t.Fatal("Pass = true, want false when RequireUnitBox is enabled")
	}
}

func TestMeshUVCheckDegenerateTriangle(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		// Collinear UVs -> zero 2D UV area.
		UVs: []math3d.Vec2{
			{X: 0.1, Y: 0.2},
			{X: 0.5, Y: 0.2},
			{X: 0.9, Y: 0.2},
		},
		Indices: []uint32{0, 1, 2},
	}
	built := muvcTestBuiltFromMesh(m)

	opts := DefaultMeshUVCheckOptions()
	opts.NoDegenerate = true
	rep, err := CheckMeshUVBuilt(built, opts)
	if err != nil {
		t.Fatalf("CheckMeshUVBuilt: %v", err)
	}
	if rep.DegenerateUVTris != 1 {
		t.Fatalf("DegenerateUVTris = %d, want 1", rep.DegenerateUVTris)
	}
	if rep.Pass {
		t.Fatal("Pass = true, want false when NoDegenerate is enabled")
	}
}

func TestMeshUVCheckChannel1AndMinCoverage(t *testing.T) {
	m := muvcTestUnitQuad()
	// Populate channel 1 (lightmap UV) at 0.5 x 0.5 -> area 0.25.
	m.UV2s = []math3d.Vec2{
		{X: 0, Y: 0},
		{X: 0.5, Y: 0},
		{X: 0.5, Y: 0.5},
		{X: 0, Y: 0.5},
	}
	built := muvcTestBuiltFromMesh(m)

	opts := DefaultMeshUVCheckOptions()
	opts.UVChannel = 1
	opts.MinCoverage = 0.5
	rep, err := CheckMeshUVBuilt(built, opts)
	if err != nil {
		t.Fatalf("CheckMeshUVBuilt: %v", err)
	}
	if !rep.HasUVs {
		t.Fatal("HasUVs = false on channel 1, want true")
	}
	muvcAssertNear(t, "Coverage", rep.Coverage, 0.25, 1e-6)
	muvcAssertNear(t, "TexelDensityAvg", rep.TexelDensityAvg, 512.0, 1e-3)
	if rep.Pass {
		t.Fatal("Pass = true, want false when Coverage < MinCoverage")
	}
}

func TestMeshUVCheckGLBRoundtripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "quad.glb")

	built := muvcTestBuiltFromMesh(muvcTestUnitQuad())
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(glbPath, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	opts := DefaultMeshUVCheckOptions()
	opts.RequireUnitBox = true
	opts.NoOverlaps = true
	opts.NoFlipped = true
	opts.NoDegenerate = true

	rep1, err := CheckMeshUVGLB(glbPath, opts)
	if err != nil {
		t.Fatalf("CheckMeshUVGLB 1: %v", err)
	}
	rep2, err := CheckMeshUVGLB(glbPath, opts)
	if err != nil {
		t.Fatalf("CheckMeshUVGLB 2: %v", err)
	}
	if !reflect.DeepEqual(rep1, rep2) {
		t.Fatalf("non-deterministic output:\nrep1=%+v\nrep2=%+v", rep1, rep2)
	}
	if rep1.Input != glbPath {
		t.Fatalf("Input = %q, want %q", rep1.Input, glbPath)
	}
	if !rep1.Pass {
		t.Fatalf("Pass = false, violations=%v", rep1.Violations)
	}
	muvcAssertNear(t, "TexelDensityAvg", rep1.TexelDensityAvg, 1024.0, 1e-2)

	// Verify CheckMeshUVGLB returns (report, nil) even when Pass == false.
	failOpts := DefaultMeshUVCheckOptions()
	failOpts.UVChannel = 1
	failOpts.RequireUnitBox = true
	failRep, err := CheckMeshUVGLB(glbPath, failOpts)
	if err != nil {
		t.Fatalf("CheckMeshUVGLB on failing gate returned err=%v, want nil", err)
	}
	if failRep.Pass {
		t.Fatal("failRep.Pass = true, want false for missing UV channel 1")
	}
}

func TestMeshUVCheckValidationErrors(t *testing.T) {
	if _, err := CheckMeshUVBuilt(nil, DefaultMeshUVCheckOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}
	if _, err := CheckMeshUVGLB("", DefaultMeshUVCheckOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	bad := DefaultMeshUVCheckOptions()
	bad.UVChannel = 2
	if _, err := CheckMeshUVBuilt(&scenemodel.Built{}, bad); err == nil {
		t.Fatal("expected error for uv-channel=2")
	}
	bad = DefaultMeshUVCheckOptions()
	bad.TextureSize = 8
	if _, err := CheckMeshUVBuilt(&scenemodel.Built{}, bad); err == nil {
		t.Fatal("expected error for tex-size=8")
	}
	bad = DefaultMeshUVCheckOptions()
	bad.MinCoverage = 1.5
	if _, err := CheckMeshUVBuilt(&scenemodel.Built{}, bad); err == nil {
		t.Fatal("expected error for min-coverage=1.5")
	}
	bad = DefaultMeshUVCheckOptions()
	bad.MinCoverage = math.NaN()
	if _, err := CheckMeshUVBuilt(&scenemodel.Built{}, bad); err == nil {
		t.Fatal("expected error for NaN min-coverage")
	}
}
