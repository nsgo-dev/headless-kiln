package scene

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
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
	spec, err := ParseSkinMeshSpec([]byte(yml))
	if err != nil {
		t.Fatalf("ParseSkinMeshSpec: %v", err)
	}
	sc, stats, err := BuildSkinMesh(spec)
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
	ds := SkinCheckDiagnostics(sc)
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
	spec, err := ParseSkinMeshSpec([]byte(yml))
	if err != nil {
		t.Fatalf("ParseSkinMeshSpec: %v", err)
	}
	sc, stats, err := BuildSkinMesh(spec)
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
	_, statsNoSub, err := BuildSkinMesh(specNoSub)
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
	spec := SkinMeshSpec{
		Name:       "coral",
		Resolution: 24,
		Smooth:     1,
		Rig:        true,
		Nodes: []SkinNode{
			{ID: "root", Pos: [3]float64{0, 0, 0}, Radius: NewSkinRadius(0.15)},
			{ID: "mid", Pos: [3]float64{0, 0.6, 0}, Radius: NewSkinRadius(0.10)},
			{ID: "left", Pos: [3]float64{-0.4, 1.1, 0.1}, Radius: NewSkinRadius(0.06)},
			{ID: "right", Pos: [3]float64{0.4, 1.0, -0.1}, Radius: NewSkinRadius(0.06)},
		},
		Edges: [][2]string{
			{"root", "mid"},
			{"mid", "left"},
			{"mid", "right"},
		},
	}

	sc1, stats1, err := BuildSkinMesh(spec)
	if err != nil {
		t.Fatalf("BuildSkinMesh #1: %v", err)
	}
	sc2, stats2, err := BuildSkinMesh(spec)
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

func TestSkinModifierInlineEdgesFlag(t *testing.T) {
	nodes, edges, err := ParseSkinEdgesFlag("0,0,0:0.18 -> 0,1,0:0.12; 0,1,0 -> -0.5,1.6,0:0.06,0.04 | 0,1,0 -- 0.5,1.6,0", 0.05)
	if err != nil {
		t.Fatalf("ParseSkinEdgesFlag: %v", err)
	}
	if len(nodes) != 4 {
		t.Fatalf("expected 4 welded nodes, got %d: %+v", len(nodes), nodes)
	}
	if len(edges) != 3 {
		t.Fatalf("expected 3 edges, got %d", len(edges))
	}
	// Shared junction (0,1,0) should keep radius 0.12.
	if math.Abs(nodes[1].Radius.Rx-0.12) > 1e-9 {
		t.Fatalf("expected junction radius 0.12, got %+v", nodes[1].Radius)
	}
	// Elliptical endpoint (-0.5,1.6,0) should have Rx=0.06, Ry=0.04.
	if math.Abs(nodes[2].Radius.Rx-0.06) > 1e-9 || math.Abs(nodes[2].Radius.Ry-0.04) > 1e-9 {
		t.Fatalf("expected elliptical radius [0.06, 0.04], got %+v", nodes[2].Radius)
	}
	// Default radius fallback on (0.5,1.6,0) should be 0.05.
	if math.Abs(nodes[3].Radius.Rx-0.05) > 1e-9 {
		t.Fatalf("expected default radius 0.05, got %+v", nodes[3].Radius)
	}
}

func TestSkinModifierValidationErrors(t *testing.T) {
	if _, err := ParseSkinMeshSpec([]byte("unknownKey: 123\n")); err == nil {
		t.Errorf("expected error for unknown YAML key")
	}

	cases := []struct {
		name string
		spec SkinMeshSpec
	}{
		{
			name: "no nodes",
			spec: SkinMeshSpec{},
		},
		{
			name: "unknown edge node",
			spec: SkinMeshSpec{
				Nodes: []SkinNode{{ID: "a", Pos: [3]float64{0, 0, 0}, Radius: NewSkinRadius(0.1)}},
				Edges: [][2]string{{"a", "missing"}},
			},
		},
		{
			name: "self loop",
			spec: SkinMeshSpec{
				Nodes: []SkinNode{{ID: "a", Pos: [3]float64{0, 0, 0}, Radius: NewSkinRadius(0.1)}},
				Edges: [][2]string{{"a", "a"}},
			},
		},
		{
			name: "negative radius",
			spec: SkinMeshSpec{
				Nodes: []SkinNode{{ID: "a", Pos: [3]float64{0, 0, 0}, Radius: NewSkinRadius(-0.1)}},
			},
		},
		{
			name: "low resolution",
			spec: SkinMeshSpec{
				Resolution: 4,
				Nodes:      []SkinNode{{ID: "a", Pos: [3]float64{0, 0, 0}, Radius: NewSkinRadius(0.1)}},
			},
		},
		{
			name: "unknown root",
			spec: SkinMeshSpec{
				Rig:   true,
				Root:  "nope",
				Nodes: []SkinNode{{ID: "a", Pos: [3]float64{0, 0, 0}, Radius: NewSkinRadius(0.1)}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildSkinMesh(tc.spec); err == nil {
				t.Errorf("expected error for %s", tc.name)
			}
		})
	}
}
