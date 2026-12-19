package authormeshdecimate

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mlckWriteTestGLB(t *testing.T, path string, mesh render3d.Mesh, extraMat bool) {
	t.Helper()
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("obj")
	root.AddChild(node)

	parts := []scenemodel.Part{
		{
			Mesh:       mesh,
			MeshID:     0,
			MaterialID: 0,
			Material: scenemodel.Material{
				Name:      "mat0",
				BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
				Roughness: 0.5,
			},
		},
	}
	matCount := 1
	if extraMat {
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0.1, Y: 0, Z: 0}, {X: 0, Y: 0.1, Z: 0}},
				Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
				Indices:   []uint32{0, 1, 2},
			},
			MeshID:     1,
			MaterialID: 1,
			Material: scenemodel.Material{
				Name:      "mat1",
				BaseColor: math3d.Vec4{X: 0.2, Y: 0.5, Z: 0.8, W: 1},
				Roughness: 0.4,
			},
		})
		matCount = 2
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"obj": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "obj",
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: matCount,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func mlckTranslateMesh(m render3d.Mesh, dx, dy, dz float32) render3d.Mesh {
	out := m
	out.Positions = make([]math3d.Vec3, len(m.Positions))
	for i, p := range m.Positions {
		out.Positions[i] = math3d.Vec3{X: p.X + dx, Y: p.Y + dy, Z: p.Z + dz}
	}
	return out
}

func TestMeshLODCheckValidChain(t *testing.T) {
	dir := t.TempDir()
	lod0 := filepath.Join(dir, "lod0.glb")
	lod1 := filepath.Join(dir, "lod1.glb")
	lod2 := filepath.Join(dir, "lod2.glb")

	mlckWriteTestGLB(t, lod0, mlodMakeSubdividedSphere(3), false) // 1280 tris
	mlckWriteTestGLB(t, lod1, mlodMakeSubdividedSphere(2), false) // 320 tris
	mlckWriteTestGLB(t, lod2, mlodMakeSubdividedSphere(1), false) // 80 tris

	opts := DefaultMeshLODCheckOptions()
	opts.MaxErrorPct = 5.0
	opts.MaxBoundsDrift = 0.05
	opts.RequireSameMaterials = true

	rep, err := CheckMeshLODs([]string{lod0, lod1, lod2}, opts)
	if err != nil {
		t.Fatalf("CheckMeshLODs failed: %v", err)
	}
	if !rep.Pass {
		t.Fatalf("expected Pass=true, got violations: %v", rep.Violations)
	}
	if rep.LevelCount != 3 || len(rep.Levels) != 3 {
		t.Fatalf("expected 3 levels, got %d / %d", rep.LevelCount, len(rep.Levels))
	}
	if rep.LOD0Diagonal <= 0 {
		t.Fatalf("expected positive LOD0Diagonal, got %v", rep.LOD0Diagonal)
	}

	if rep.Levels[0].Triangles != 1280 || rep.Levels[1].Triangles != 320 || rep.Levels[2].Triangles != 80 {
		t.Fatalf("unexpected triangle counts: %d, %d, %d",
			rep.Levels[0].Triangles, rep.Levels[1].Triangles, rep.Levels[2].Triangles)
	}
	if math.Abs(rep.Levels[1].TriangleRatio-0.25) > 1e-6 {
		t.Fatalf("LOD1 TriangleRatio = %v, want 0.25", rep.Levels[1].TriangleRatio)
	}
	if math.Abs(rep.Levels[1].StepReductionPct-75.0) > 1e-6 {
		t.Fatalf("LOD1 StepReductionPct = %v, want 75.0", rep.Levels[1].StepReductionPct)
	}
	if math.Abs(rep.Levels[2].StepReductionPct-75.0) > 1e-6 {
		t.Fatalf("LOD2 StepReductionPct = %v, want 75.0", rep.Levels[2].StepReductionPct)
	}
	if rep.Levels[1].MaxErrorPct <= 0 || rep.Levels[1].MaxErrorPct >= 5.0 {
		t.Fatalf("unexpected LOD1 MaxErrorPct = %v", rep.Levels[1].MaxErrorPct)
	}
	if rep.Levels[2].MaxErrorPct < rep.Levels[1].MaxErrorPct {
		t.Fatalf("expected coarser LOD2 error (%v) >= LOD1 error (%v)",
			rep.Levels[2].MaxErrorPct, rep.Levels[1].MaxErrorPct)
	}
	if rep.Levels[1].BoundsDrift > 0.05 {
		t.Fatalf("unexpected LOD1 BoundsDrift = %v", rep.Levels[1].BoundsDrift)
	}
}

func TestMeshLODCheckNonMonotonic(t *testing.T) {
	dir := t.TempDir()
	lod0 := filepath.Join(dir, "lod0.glb")
	lod1 := filepath.Join(dir, "lod1.glb")

	mlckWriteTestGLB(t, lod0, mlodMakeSubdividedSphere(1), false) // 80 tris
	mlckWriteTestGLB(t, lod1, mlodMakeSubdividedSphere(2), false) // 320 tris (more than LOD0!)

	rep, err := CheckMeshLODs([]string{lod0, lod1}, DefaultMeshLODCheckOptions())
	if err != nil {
		t.Fatalf("CheckMeshLODs returned error: %v", err)
	}
	if rep.Pass {
		t.Fatalf("expected Pass=false for non-monotonic chain")
	}
	if len(rep.Violations) != 1 || !strings.Contains(rep.Violations[0], "monotonically") {
		t.Fatalf("expected monotonic violation, got: %v", rep.Violations)
	}
}

func TestMeshLODCheckDisplacedLOD(t *testing.T) {
	dir := t.TempDir()
	lod0 := filepath.Join(dir, "lod0.glb")
	lod1 := filepath.Join(dir, "lod1.glb")

	mlckWriteTestGLB(t, lod0, mlodMakeSubdividedSphere(2), false)
	mlckWriteTestGLB(t, lod1, mlckTranslateMesh(mlodMakeSubdividedSphere(1), 2.0, 0, 0), false)

	opts := DefaultMeshLODCheckOptions()
	opts.MaxErrorPct = 5.0
	opts.MaxBoundsDrift = 0.1

	rep, err := CheckMeshLODs([]string{lod0, lod1}, opts)
	if err != nil {
		t.Fatalf("CheckMeshLODs returned error: %v", err)
	}
	if rep.Pass {
		t.Fatalf("expected Pass=false for displaced LOD1")
	}
	if rep.Levels[1].MaxErrorPct <= 5.0 {
		t.Fatalf("expected high MaxErrorPct for 2m shift, got %v", rep.Levels[1].MaxErrorPct)
	}
	if rep.Levels[1].BoundsDrift <= 0.1 {
		t.Fatalf("expected high BoundsDrift for 2m shift, got %v", rep.Levels[1].BoundsDrift)
	}

	joined := strings.Join(rep.Violations, "\n")
	if !strings.Contains(joined, "max-error-pct") {
		t.Fatalf("expected max-error-pct violation, got: %v", rep.Violations)
	}
	if !strings.Contains(joined, "max-bounds-drift") {
		t.Fatalf("expected max-bounds-drift violation, got: %v", rep.Violations)
	}
}

func TestMeshLODCheckIdenticalMeshes(t *testing.T) {
	dir := t.TempDir()
	lod0 := filepath.Join(dir, "lod0.glb")
	lod1 := filepath.Join(dir, "lod1.glb")

	sphere := mlodMakeSubdividedSphere(2)
	mlckWriteTestGLB(t, lod0, sphere, false)
	mlckWriteTestGLB(t, lod1, sphere, false)

	opts := DefaultMeshLODCheckOptions()
	opts.RequireMonotonic = false

	rep, err := CheckMeshLODs([]string{lod0, lod1}, opts)
	if err != nil {
		t.Fatalf("CheckMeshLODs returned error: %v", err)
	}
	if !rep.Pass {
		t.Fatalf("expected Pass=true, got violations: %v", rep.Violations)
	}
	if rep.Levels[1].MaxErrorPct >= 1e-4 {
		t.Fatalf("expected MaxErrorPct < 1e-4 for identical meshes, got %v", rep.Levels[1].MaxErrorPct)
	}
	if rep.Levels[1].RMSErrorPct >= 1e-4 {
		t.Fatalf("expected RMSErrorPct < 1e-4 for identical meshes, got %v", rep.Levels[1].RMSErrorPct)
	}
	if rep.Levels[1].BoundsDrift != 0 {
		t.Fatalf("expected BoundsDrift == 0 for identical meshes, got %v", rep.Levels[1].BoundsDrift)
	}
}

func TestMeshLODCheckMaterialMismatch(t *testing.T) {
	dir := t.TempDir()
	lod0 := filepath.Join(dir, "lod0.glb")
	lod1 := filepath.Join(dir, "lod1.glb")

	mlckWriteTestGLB(t, lod0, mlodMakeSubdividedSphere(2), false)
	mlckWriteTestGLB(t, lod1, mlodMakeSubdividedSphere(1), true)

	opts := DefaultMeshLODCheckOptions()
	opts.RequireSameMaterials = true

	rep, err := CheckMeshLODs([]string{lod0, lod1}, opts)
	if err != nil {
		t.Fatalf("CheckMeshLODs returned error: %v", err)
	}
	if rep.Pass {
		t.Fatalf("expected Pass=false for material mismatch")
	}
	if len(rep.Violations) != 1 || !strings.Contains(rep.Violations[0], "material count") {
		t.Fatalf("expected material count violation, got: %v", rep.Violations)
	}
}

func TestMeshLODCheckDeterminismAndErrors(t *testing.T) {
	dir := t.TempDir()
	lod0 := filepath.Join(dir, "lod0.glb")
	lod1 := filepath.Join(dir, "lod1.glb")

	mlckWriteTestGLB(t, lod0, mlodMakeSubdividedSphere(2), false)
	mlckWriteTestGLB(t, lod1, mlodMakeSubdividedSphere(1), false)

	opts := DefaultMeshLODCheckOptions()
	r1, err := CheckMeshLODs([]string{lod0, lod1}, opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	r2, err := CheckMeshLODs([]string{lod0, lod1}, opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	b1, _ := json.Marshal(r1)
	b2, _ := json.Marshal(r2)
	if string(b1) != string(b2) {
		t.Fatalf("non-deterministic output:\n%s\nvs\n%s", b1, b2)
	}

	// Error cases.
	if _, err := CheckMeshLODs([]string{lod0}, opts); err == nil {
		t.Fatalf("expected error for < 2 input files")
	}
	badSamples := opts
	badSamples.Samples = 8
	if _, err := CheckMeshLODs([]string{lod0, lod1}, badSamples); err == nil {
		t.Fatalf("expected error for samples < 16")
	}
	badSamples.Samples = 9000
	if _, err := CheckMeshLODs([]string{lod0, lod1}, badSamples); err == nil {
		t.Fatalf("expected error for samples > 8192")
	}
	badErr := opts
	badErr.MaxErrorPct = -1
	if _, err := CheckMeshLODs([]string{lod0, lod1}, badErr); err == nil {
		t.Fatalf("expected error for negative MaxErrorPct")
	}
	badDrift := opts
	badDrift.MaxBoundsDrift = -0.1
	if _, err := CheckMeshLODs([]string{lod0, lod1}, badDrift); err == nil {
		t.Fatalf("expected error for negative MaxBoundsDrift")
	}
}
