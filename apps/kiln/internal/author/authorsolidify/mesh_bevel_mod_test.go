package authorsolidify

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

func mbvlModMakeUnitCubeBuilt() *scenemodel.Built {
	// 6 faces * 4 vertices = 24 vertices (split per face with face normals and UVs), 12 triangles.
	type faceDef struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceDef{
		// +Z front
		{
			n: math3d.Vec3{Z: 1},
			p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}},
		},
		// -Z back
		{
			n: math3d.Vec3{Z: -1},
			p: [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}},
		},
		// +X right
		{
			n: math3d.Vec3{X: 1},
			p: [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}},
		},
		// -X left
		{
			n: math3d.Vec3{X: -1},
			p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}},
		},
		// +Y top
		{
			n: math3d.Vec3{Y: 1},
			p: [4]math3d.Vec3{{X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}},
		},
		// -Y bottom
		{
			n: math3d.Vec3{Y: -1},
			p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}},
		},
	}

	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for _, f := range faces {
		base := uint32(len(positions))
		for i := 0; i < 4; i++ {
			positions = append(positions, f.p[i])
			normals = append(normals, f.n)
			uvs = append(uvs, uvQuad[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("crate")
	root.AddChild(node)

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crate": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "crate",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "steel",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.72, Z: 0.75, W: 1},
							Metallic:  0.8,
							Roughness: 0.25,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

// mbvlModCountBoundaryEdges welds positions at 1e-4 precision and returns the
// number of open or mismatched directed half-edges (0 == watertight manifold).
func mbvlModCountBoundaryEdges(m render3d.Mesh) (openEdges int, signedVol float64) {
	type pKey struct {
		X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
	}
	q := func(v math3d.Vec3) pKey {
		return pKey{
			X: int64(math.Round(float64(v.X) * 1e4)),
			Y: int64(math.Round(float64(v.Y) * 1e4)),
			Z: int64(math.Round(float64(v.Z) * 1e4)),
		}
	}
	vToS := make([]int, len(m.Positions))
	kMap := make(map[pKey]int, len(m.Positions))
	nextID := 0
	for i, p := range m.Positions {
		k := q(p)
		id, ok := kMap[k]
		if !ok {
			id = nextID
			kMap[k] = id
			nextID++
		}
		vToS[i] = id
	}

	type dirEdge struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	counts := make(map[dirEdge]int)

	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i+2]
		// Signed tetrahedron volume contribution.
		cx := float64(p1.Y)*float64(p2.Z) - float64(p1.Z)*float64(p2.Y)
		cy := float64(p1.Z)*float64(p2.X) - float64(p1.X)*float64(p2.Z)
		cz := float64(p1.X)*float64(p2.Y) - float64(p1.Y)*float64(p2.X)
		signedVol += (float64(p0.X)*cx + float64(p0.Y)*cy + float64(p0.Z)*cz) / 6.0

		s0, s1, s2 := vToS[i0], vToS[i1], vToS[i2]
		counts[dirEdge{s0, s1}]++
		counts[dirEdge{s1, s2}]++
		counts[dirEdge{s2, s0}]++
	}

	for e, c := range counts {
		rev := counts[dirEdge{e.B, e.A}]
		if c != 1 || rev != 1 {
			openEdges++
		}
	}
	return openEdges, signedVol
}

func TestMeshBevelUnitCube(t *testing.T) {
	built := mbvlModMakeUnitCubeBuilt()
	opts := MeshBevelOptions{
		Width:         0.1,
		AngleDeg:      30.0,
		ClampOverlap:  true,
		SmoothNormals: false,
	}

	rep, err := BevelMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("BevelMeshBuilt failed: %v", err)
	}
	if rep.PrimitivesProcessed != 1 {
		t.Fatalf("PrimitivesProcessed = %d, want 1", rep.PrimitivesProcessed)
	}
	if rep.CreaseEdgesBeveled != 12 {
		t.Fatalf("CreaseEdgesBeveled = %d, want 12", rep.CreaseEdgesBeveled)
	}
	if rep.CornersFilled != 8 {
		t.Fatalf("CornersFilled = %d, want 8", rep.CornersFilled)
	}
	if rep.TrianglesBefore != 12 || rep.TrianglesAfter != 44 {
		t.Fatalf("Triangles = %d->%d, want 12->44", rep.TrianglesBefore, rep.TrianglesAfter)
	}

	// Bounds must stay within the unit cube [0, 1]^3.
	for axis := 0; axis < 3; axis++ {
		if math.Abs(rep.BoundsMin[axis]) > 1e-5 || math.Abs(rep.BoundsMax[axis]-1.0) > 1e-5 {
			t.Fatalf("axis %d bounds = [%v, %v], want [0, 1]", axis, rep.BoundsMin[axis], rep.BoundsMax[axis])
		}
	}

	mesh := built.Drawables[0].Parts[0].Mesh
	if len(mesh.UVs) != len(mesh.Positions) {
		t.Fatalf("UV count %d != position count %d", len(mesh.UVs), len(mesh.Positions))
	}
	openEdges, vol := mbvlModCountBoundaryEdges(mesh)
	if openEdges != 0 {
		t.Fatalf("expected watertight beveled cube (0 open edges), got %d", openEdges)
	}
	if vol <= 0.85 || vol >= 1.0 {
		t.Fatalf("expected beveled unit cube volume in (0.85, 1.0), got %v", vol)
	}
}

func TestMeshBevelHighAngleThresholdUnchanged(t *testing.T) {
	built := mbvlModMakeUnitCubeBuilt()
	opts := MeshBevelOptions{
		Width:         0.1,
		AngleDeg:      120.0,
		ClampOverlap:  true,
		SmoothNormals: false,
	}

	rep, err := BevelMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("BevelMeshBuilt failed: %v", err)
	}
	if rep.CreaseEdgesBeveled != 0 || rep.CornersFilled != 0 {
		t.Fatalf("expected 0 beveled edges and 0 corners at angle=120, got edges=%d corners=%d",
			rep.CreaseEdgesBeveled, rep.CornersFilled)
	}
	if rep.TrianglesBefore != 12 || rep.TrianglesAfter != 12 {
		t.Fatalf("expected unchanged triangle count 12->12, got %d->%d",
			rep.TrianglesBefore, rep.TrianglesAfter)
	}
}

func TestMeshBevelClampOverlapHugeWidth(t *testing.T) {
	built := mbvlModMakeUnitCubeBuilt()
	opts := MeshBevelOptions{
		Width:         5.0, // far larger than the 1.0 m cube edges
		AngleDeg:      30.0,
		ClampOverlap:  true,
		SmoothNormals: true,
	}

	rep, err := BevelMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("BevelMeshBuilt failed: %v", err)
	}
	if rep.CreaseEdgesBeveled != 12 || rep.CornersFilled != 8 || rep.TrianglesAfter != 44 {
		t.Fatalf("unexpected report with huge width: %+v", rep)
	}

	// Bounds must remain inside [0, 1]^3 with no inverted/exploded vertices.
	for axis := 0; axis < 3; axis++ {
		if rep.BoundsMin[axis] < -1e-5 || rep.BoundsMax[axis] > 1.0+1e-5 {
			t.Fatalf("axis %d bounds escaped unit cube: [%v, %v]", axis, rep.BoundsMin[axis], rep.BoundsMax[axis])
		}
	}

	mesh := built.Drawables[0].Parts[0].Mesh
	openEdges, vol := mbvlModCountBoundaryEdges(mesh)
	if openEdges != 0 {
		t.Fatalf("expected watertight mesh after clamped huge width, got %d open edges", openEdges)
	}
	if vol <= 0.05 || vol >= 1.0 {
		t.Fatalf("expected positive non-inverted volume in (0.05, 1.0), got %v", vol)
	}
}

func TestMeshBevelDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outA := filepath.Join(dir, "cube-bevel-a.glb")
	outB := filepath.Join(dir, "cube-bevel-b.glb")

	built := mbvlModMakeUnitCubeBuilt()
	glbIn, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB input failed: %v", err)
	}
	if err := os.WriteFile(inPath, glbIn, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := MeshBevelOptions{
		Width:         0.08,
		AngleDeg:      30.0,
		ClampOverlap:  true,
		SmoothNormals: false,
	}

	repA, err := BevelMeshGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("BevelMeshGLB A failed: %v", err)
	}
	repB, err := BevelMeshGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("BevelMeshGLB B failed: %v", err)
	}

	if repA.CreaseEdgesBeveled != 12 || repA.CornersFilled != 8 || repA.TrianglesAfter != 44 {
		t.Fatalf("unexpected report A: %+v", repA)
	}
	if repA.CreaseEdgesBeveled != repB.CreaseEdgesBeveled ||
		repA.CornersFilled != repB.CornersFilled ||
		repA.TrianglesAfter != repB.TrianglesAfter ||
		repA.BoundsMin != repB.BoundsMin ||
		repA.BoundsMax != repB.BoundsMax {
		t.Fatalf("non-deterministic reports: A=%+v B=%+v", repA, repB)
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
		t.Fatalf("BevelMeshGLB output is not byte-identical across runs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Verify GLB loads cleanly and preserves material.
	doc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(doc.Materials) == 0 || doc.Materials[0].Name != "steel" {
		t.Fatalf("expected preserved material 'steel', got %+v", doc.Materials)
	}
}

func TestMeshBevelInvalidOptions(t *testing.T) {
	built := mbvlModMakeUnitCubeBuilt()

	if _, err := BevelMeshBuilt(nil, DefaultMeshBevelOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	badOpts := []MeshBevelOptions{
		{Width: 0, AngleDeg: 30},
		{Width: -0.05, AngleDeg: 30},
		{Width: math.NaN(), AngleDeg: 30},
		{Width: math.Inf(1), AngleDeg: 30},
		{Width: 0.05, AngleDeg: -1},
		{Width: 0.05, AngleDeg: 181},
		{Width: 0.05, AngleDeg: math.NaN()},
		{Width: 0.05, AngleDeg: math.Inf(1)},
	}
	for _, opts := range badOpts {
		if _, err := BevelMeshBuilt(built, opts); err == nil {
			t.Fatalf("expected error for invalid options %+v", opts)
		}
	}

	if _, err := BevelMeshGLB("", "out.glb", DefaultMeshBevelOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := BevelMeshGLB("in.glb", "", DefaultMeshBevelOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
	if _, err := BevelMeshGLB(filepath.Join(t.TempDir(), "missing.glb"), filepath.Join(t.TempDir(), "out.glb"), DefaultMeshBevelOptions()); err == nil {
		t.Fatal("expected error for missing input file")
	}
}
