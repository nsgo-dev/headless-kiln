package authormeshrocket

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

func mrprMakeDirtyCubeBuilt() *scenemodel.Built {
	// 8 cube vertices + 1 near-coincident duplicate of v4 + 1 collinear helper vertex (becomes unused after degen removal) + 3 orphan vertices.
	pos := []math3d.Vec3{
		{X: -1, Y: -1, Z: -1},       // 0
		{X: 1, Y: -1, Z: -1},        // 1
		{X: 1, Y: 1, Z: -1},         // 2
		{X: -1, Y: 1, Z: -1},        // 3
		{X: -1, Y: -1, Z: 1},        // 4
		{X: 1, Y: -1, Z: 1},         // 5
		{X: 1, Y: 1, Z: 1},          // 6
		{X: -1, Y: 1, Z: 1},         // 7
		{X: -1, Y: -1, Z: 1 + 1e-6}, // 8: duplicate of 4 within 1e-5
		{X: 0, Y: -1, Z: -1},        // 9: midpoint of 0 and 1 (used only by collinear degenerate tri)
		{X: 10, Y: 0, Z: 0},         // 10: orphan 1
		{X: 12, Y: 0, Z: 0},         // 11: orphan 2
		{X: 14, Y: 0, Z: 0},         // 12: orphan 3
	}
	// Inverted (CW) cube faces (12 tris) + 2 degenerate tris + 1 duplicate tri = 15 tris.
	idx := []uint32{
		8, 6, 5, 4, 7, 6, // +Z (inverted, uses duplicate vertex 8)
		1, 3, 0, 1, 2, 3, // -Z (inverted)
		5, 2, 1, 5, 6, 2, // +X (inverted)
		0, 7, 4, 0, 3, 7, // -X (inverted)
		7, 2, 6, 7, 3, 2, // +Y (inverted)
		0, 5, 1, 0, 4, 5, // -Y (inverted)
		0, 0, 1, // degenerate 1: repeated vertex index
		0, 9, 1, // degenerate 2: collinear zero-area triangle
		4, 7, 6, // duplicate triangle
	}

	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i := range pos {
		// Outward-ish unit normals except vertices 0 (zero) and 1 (NaN).
		p := pos[i]
		l := float32(math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)))
		if l > 0 {
			nrm[i] = math3d.Vec3{X: p.X / l, Y: p.Y / l, Z: p.Z / l}
		} else {
			nrm[i] = math3d.Vec3{Y: 1}
		}
		uvs[i] = math3d.Vec2{X: 0.5, Y: 0.5}
	}
	nrm[0] = math3d.Vec3{X: 0, Y: 0, Z: 0}
	nrm[1] = math3d.Vec3{X: float32(math.NaN()), Y: 0, Z: 0}

	root := scene3d.NewNode("root")
	n := scene3d.NewNode("dirty_cube")
	n.SetParent(root, false)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dirty_cube": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "dirty_cube",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "mat", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}},
				Mesh:       render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx},
			}},
		}},
	}
}

func mrprSignedVolume(m *render3d.Mesh) float64 {
	var vol6 float64
	for t := 0; t < len(m.Indices)/3; t++ {
		p0 := m.Positions[m.Indices[3*t]]
		p1 := m.Positions[m.Indices[3*t+1]]
		p2 := m.Positions[m.Indices[3*t+2]]
		ax, ay, az := float64(p0.X), float64(p0.Y), float64(p0.Z)
		bx, by, bz := float64(p1.X), float64(p1.Y), float64(p1.Z)
		cx, cy, cz := float64(p2.X), float64(p2.Y), float64(p2.Z)
		vol6 += ax*(by*cz-bz*cy) + ay*(bz*cx-bx*cz) + az*(bx*cy-by*cx)
	}
	return vol6 / 6.0
}

func TestMeshRepairDirtyCube(t *testing.T) {
	b := mrprMakeDirtyCubeBuilt()
	rep, err := RepairMeshBuilt(b, DefaultMeshRepairOptions())
	if err != nil {
		t.Fatalf("RepairMeshBuilt: %v", err)
	}

	if rep.InputVertices != 13 || rep.OutputVertices != 8 {
		t.Fatalf("vertices = %d -> %d, want 13 -> 8", rep.InputVertices, rep.OutputVertices)
	}
	if rep.InputTriangles != 15 || rep.OutputTriangles != 12 {
		t.Fatalf("triangles = %d -> %d, want 15 -> 12", rep.InputTriangles, rep.OutputTriangles)
	}
	if rep.WeldedVertices != 1 {
		t.Fatalf("WeldedVertices = %d, want 1", rep.WeldedVertices)
	}
	if rep.RemovedDegenerateTris != 2 {
		t.Fatalf("RemovedDegenerateTris = %d, want 2", rep.RemovedDegenerateTris)
	}
	if rep.RemovedDuplicateTris != 1 {
		t.Fatalf("RemovedDuplicateTris = %d, want 1", rep.RemovedDuplicateTris)
	}
	if rep.RemovedUnusedVerts < 3 {
		t.Fatalf("RemovedUnusedVerts = %d, want >= 3", rep.RemovedUnusedVerts)
	}
	if rep.FixedNormals < 2 {
		t.Fatalf("FixedNormals = %d, want >= 2 (zero + NaN)", rep.FixedNormals)
	}
	if rep.FlippedComponents != 1 {
		t.Fatalf("FlippedComponents = %d, want 1", rep.FlippedComponents)
	}

	m := &b.Drawables[0].Parts[0].Mesh
	if vol := mrprSignedVolume(m); math.Abs(vol-8.0) > 1e-3 {
		t.Fatalf("signed volume = %v, want +8.0", vol)
	}
	if len(m.Normals) != len(m.Positions) {
		t.Fatalf("normals count = %d, want %d", len(m.Normals), len(m.Positions))
	}
	for i, n := range m.Normals {
		if !mrprIsFiniteVec3(n) {
			t.Fatalf("normal[%d] is not finite: %+v", i, n)
		}
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal[%d] length = %v, want 1.0", i, l)
		}
	}
}

func TestMeshRepairPreserveUVSeams(t *testing.T) {
	makeSeamQuad := func() *scenemodel.Built {
		// Two triangles sharing an edge where the shared vertices have identical positions
		// but distinct UV coordinates (UV island seam).
		pos := []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: 0}, // coincident with 0, different UV
			{X: 1, Y: 1, Z: 0}, // coincident with 2, different UV
			{X: 0, Y: 1, Z: 0},
		}
		uvs := []math3d.Vec2{
			{X: 0.0, Y: 0.0},
			{X: 0.5, Y: 0.0},
			{X: 0.5, Y: 0.5},
			{X: 0.5, Y: 0.5}, // seam UV != (0, 0)
			{X: 1.0, Y: 1.0}, // seam UV != (0.5, 0.5)
			{X: 0.5, Y: 1.0},
		}
		nrm := make([]math3d.Vec3, len(pos))
		for i := range nrm {
			nrm[i] = math3d.Vec3{Z: 1}
		}
		idx := []uint32{0, 1, 2, 3, 4, 5}
		root := scene3d.NewNode("root")
		n := scene3d.NewNode("seam_quad")
		n.SetParent(root, false)
		return &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{"seam_quad": n},
			Drawables: []*scenemodel.Drawable{{
				Node:   n,
				Object: "seam_quad",
				Parts: []scenemodel.Part{{
					MeshID:     1,
					MaterialID: 1,
					Mesh:       render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx},
				}},
			}},
		}
	}

	// PreserveUVSeams = true must keep all 6 vertices intact.
	bPreserve := makeSeamQuad()
	opts := DefaultMeshRepairOptions()
	opts.PreserveUVSeams = true
	rep, err := RepairMeshBuilt(bPreserve, opts)
	if err != nil {
		t.Fatalf("RepairMeshBuilt(preserve): %v", err)
	}
	if rep.WeldedVertices != 0 || rep.OutputVertices != 6 {
		t.Fatalf("PreserveUVSeams=true: welded=%d outVerts=%d, want 0 and 6", rep.WeldedVertices, rep.OutputVertices)
	}

	// PreserveUVSeams = false welds the 2 coincident seam vertices.
	bMerge := makeSeamQuad()
	opts.PreserveUVSeams = false
	rep2, err := RepairMeshBuilt(bMerge, opts)
	if err != nil {
		t.Fatalf("RepairMeshBuilt(merge): %v", err)
	}
	if rep2.WeldedVertices != 2 || rep2.OutputVertices != 4 {
		t.Fatalf("PreserveUVSeams=false: welded=%d outVerts=%d, want 2 and 4", rep2.WeldedVertices, rep2.OutputVertices)
	}
}

func TestMeshRepairWeldZeroSkipsWelding(t *testing.T) {
	b := mrprMakeDirtyCubeBuilt()
	opts := DefaultMeshRepairOptions()
	opts.WeldEpsilon = 0
	rep, err := RepairMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("RepairMeshBuilt(weld=0): %v", err)
	}
	if rep.WeldedVertices != 0 {
		t.Fatalf("WeldedVertices = %d, want 0 when WeldEpsilon=0", rep.WeldedVertices)
	}
	if rep.OutputVertices != 9 {
		t.Fatalf("OutputVertices = %d, want 9 (8 cube + 1 unwelded duplicate)", rep.OutputVertices)
	}
}

func TestMeshRepairGLBDeterminismAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "dirty.glb")
	out1 := filepath.Join(dir, "repaired1.glb")
	out2 := filepath.Join(dir, "repaired2.glb")

	bIn := mrprMakeDirtyCubeBuilt()
	// scene.ExportGLB rejects non-finite floats on export; keep zero normals to verify GLB normal repair.
	bIn.Drawables[0].Parts[0].Mesh.Normals[1] = math3d.Vec3{}
	glb, _, err := sceneexportglb.ExportGLB(bIn, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input GLB: %v", err)
	}

	opts := DefaultMeshRepairOptions()
	rep1, err := RepairMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("RepairMeshGLB #1: %v", err)
	}
	rep2, err := RepairMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("RepairMeshGLB #2: %v", err)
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
		t.Fatalf("RepairMeshGLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
	if rep1.OutputVertices != 8 || rep1.OutputTriangles != 12 || rep2.OutputVertices != 8 {
		t.Fatalf("unexpected GLB repair report: rep1=%+v rep2=%+v", rep1, rep2)
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load repaired GLB: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("repaired GLB has no meshes")
	}
}

func TestMeshRepairInvalidOptions(t *testing.T) {
	if _, err := RepairMeshBuilt(nil, DefaultMeshRepairOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}
	b := mrprMakeDirtyCubeBuilt()

	cases := []struct {
		name string
		mod  func(*MeshRepairOptions)
	}{
		{"neg_weld", func(o *MeshRepairOptions) { o.WeldEpsilon = -1e-3 }},
		{"nan_weld", func(o *MeshRepairOptions) { o.WeldEpsilon = math.NaN() }},
		{"inf_weld", func(o *MeshRepairOptions) { o.WeldEpsilon = math.Inf(1) }},
		{"neg_area", func(o *MeshRepairOptions) { o.AreaEpsilon = -1 }},
		{"nan_area", func(o *MeshRepairOptions) { o.AreaEpsilon = math.NaN() }},
		{"inf_area", func(o *MeshRepairOptions) { o.AreaEpsilon = math.Inf(-1) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultMeshRepairOptions()
			tc.mod(&o)
			if _, err := RepairMeshBuilt(b, o); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := RepairMeshGLB("", "out.glb", DefaultMeshRepairOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := RepairMeshGLB("in.glb", "", DefaultMeshRepairOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
