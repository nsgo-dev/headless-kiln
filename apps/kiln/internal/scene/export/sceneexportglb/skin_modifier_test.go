package sceneexportglb

import (
	"bytes"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetannery"
)

func TestSkinModifierBranchingTreeWatertightAndRigged(t *testing.T) {
	const yml = `
name: tree
resolution: 32
smooth: 2
color: "#6b4f3a"
rig: true
nodes:
  - {id: root, pos: [0, 0, 0], radius: 0.18}
  - {id: trunk, pos: [0, 1.0, 0], radius: 0.12}
  - {id: branch_l, pos: [-0.6, 1.7, 0.1], radius: 0.05}
  - {id: branch_r, pos: [0.5, 1.8, -0.1], radius: 0.04}
edges:
  - [root, trunk]
  - [trunk, branch_l]
  - [trunk, branch_r]
`
	spec, err := scenelod.ParseSkinMeshSpec([]byte(yml))
	if err != nil {
		t.Fatalf("ParseSkinMeshSpec: %v", err)
	}
	sc, stats, err := scenetannery.BuildSkinMesh(spec)
	if err != nil {
		t.Fatalf("BuildSkinMesh: %v", err)
	}
	if !stats.Watertight {
		t.Fatalf("expected watertight mesh, got Watertight=false")
	}
	if stats.Vertices < 100 || stats.Triangles < 100 {
		t.Fatalf("expected substantial mesh, got %d verts, %d tris", stats.Vertices, stats.Triangles)
	}
	if !stats.Rigged {
		t.Fatalf("expected Rigged=true")
	}
	if stats.Root != "root" {
		t.Fatalf("expected root='root', got %q", stats.Root)
	}
	if stats.Joints != 4 || len(stats.Bones) != 4 {
		t.Fatalf("expected 4 joints, got %d (%d bones)", stats.Joints, len(stats.Bones))
	}

	// Verify BFS parent hierarchy: root (parent "") -> trunk (parent "root") -> branch_l/branch_r (parent "trunk").
	wantParent := map[string]string{
		"root":     "",
		"trunk":    "root",
		"branch_l": "trunk",
		"branch_r": "trunk",
	}
	for _, b := range stats.Bones {
		if wp, ok := wantParent[b.Name]; !ok || b.Parent != wp {
			t.Errorf("bone %q: parent=%q, want %q", b.Name, b.Parent, wp)
		}
		if b.InfluencedVertices == 0 {
			t.Errorf("bone %q has 0 influenced vertices", b.Name)
		}
	}

	// Verify skin passes kiln's own skin diagnostics with zero errors.
	ds := scenesubway.SkinCheckDiagnostics(sc)
	if diag.HasErrors(ds) {
		t.Fatalf("SkinCheckDiagnostics reported errors: %+v", ds)
	}

	// Verify GLB export succeeds with skin intact.
	glb, report, err := ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if len(glb) == 0 || report.Meshes != 1 {
		t.Fatalf("unexpected GLB export: bytes=%d meshes=%d", len(glb), report.Meshes)
	}
}

func TestSkinModifierEllipticalSmoothAndSubdivide(t *testing.T) {
	const yml = `
resolution: 24
smooth: 2
subdivide: 1
nodes:
  - {id: base, pos: [0, 0, 0], radius: [0.30, 0.12]}
  - {id: tip, pos: [0, 1.0, 0], radius: [0.16, 0.08]}
edges:
  - [base, tip]
`
	spec, err := scenelod.ParseSkinMeshSpec([]byte(yml))
	if err != nil {
		t.Fatalf("ParseSkinMeshSpec: %v", err)
	}
	sc, stats, err := scenetannery.BuildSkinMesh(spec)
	if err != nil {
		t.Fatalf("BuildSkinMesh: %v", err)
	}
	if !stats.Watertight {
		t.Fatalf("expected watertight subdivided elliptical mesh")
	}

	// Elliptical [0.30, 0.12] along vertical Y edge maps rx to X and ry to Z.
	spanX := stats.Bounds.Max[0] - stats.Bounds.Min[0]
	spanZ := stats.Bounds.Max[2] - stats.Bounds.Min[2]
	if spanX <= spanZ*1.5 {
		t.Fatalf("expected elliptical X span (%.3f) significantly larger than Z span (%.3f)", spanX, spanZ)
	}

	// Subdivide=1 should quadruple triangle count compared to Subdivide=0.
	specNoSub := spec
	specNoSub.Subdivide = 0
	_, statsNoSub, err := scenetannery.BuildSkinMesh(specNoSub)
	if err != nil {
		t.Fatalf("BuildSkinMesh (no subdivide): %v", err)
	}
	if stats.Triangles != statsNoSub.Triangles*4 {
		t.Fatalf("subdivide=1 triangles=%d, want 4x %d (%d)", stats.Triangles, statsNoSub.Triangles, statsNoSub.Triangles*4)
	}

	if _, _, err := ExportGLB(sc.Built, nil); err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
}

func TestSkinModifierDeterminism(t *testing.T) {
	spec := scenelod.SkinMeshSpec{
		Name:       "coral",
		Resolution: 24,
		Smooth:     1,
		Rig:        true,
		Nodes: []scenelod.SkinNode{
			{ID: "root", Pos: [3]float64{0, 0, 0}, Radius: scenelod.NewSkinRadius(0.15)},
			{ID: "mid", Pos: [3]float64{0, 0.6, 0}, Radius: scenelod.NewSkinRadius(0.10)},
			{ID: "left", Pos: [3]float64{-0.4, 1.1, 0.1}, Radius: scenelod.NewSkinRadius(0.06)},
			{ID: "right", Pos: [3]float64{0.4, 1.0, -0.1}, Radius: scenelod.NewSkinRadius(0.06)},
		},
		Edges: [][2]string{
			{"root", "mid"},
			{"mid", "left"},
			{"mid", "right"},
		},
	}

	sc1, stats1, err := scenetannery.BuildSkinMesh(spec)
	if err != nil {
		t.Fatalf("BuildSkinMesh #1: %v", err)
	}
	sc2, stats2, err := scenetannery.BuildSkinMesh(spec)
	if err != nil {
		t.Fatalf("BuildSkinMesh #2: %v", err)
	}
	if stats1.Vertices != stats2.Vertices || stats1.Triangles != stats2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", stats1, stats2)
	}
	glb1, _, err := ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB #1: %v", err)
	}
	glb2, _, err := ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB #2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(glb1), len(glb2))
	}
}
