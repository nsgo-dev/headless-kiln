package authormeshweld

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

func mwldmMakeBuiltScene(m render3d.Mesh, skin *scenemodel.PartSkin) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	root.AddChild(node)
	part := scenemodel.Part{
		Mesh:       m,
		MeshID:     0,
		MaterialID: 0,
		Material: scenemodel.Material{
			Name:      "weld_mat",
			BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.4, W: 1},
			Roughness: 0.4,
		},
		Skin: skin,
	}
	if len(m.LinearColors) == len(m.Positions) {
		part.VertexColors = m.LinearColors
	}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "mesh",
				Parts:  []scenemodel.Part{part},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

// mwldmMakeUnindexedCube builds a 36-vertex, 12-triangle unindexed unit cube [-0.5, 0.5]^3
// with flat face normals and per-face UVs (6 faces * 2 triangles * 3 vertices).
func mwldmMakeUnindexedCube() render3d.Mesh {
	type faceSpec struct {
		verts [4]math3d.Vec3
		norm  math3d.Vec3
		uvOff float32
	}
	faces := []faceSpec{
		// +Z front
		{
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: 0.5},
			},
			norm:  math3d.Vec3{Z: 1},
			uvOff: 0.0,
		},
		// -Z back
		{
			verts: [4]math3d.Vec3{
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
			},
			norm:  math3d.Vec3{Z: -1},
			uvOff: 0.2,
		},
		// +X right
		{
			verts: [4]math3d.Vec3{
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
			},
			norm:  math3d.Vec3{X: 1},
			uvOff: 0.4,
		},
		// -X left
		{
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: -0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
			},
			norm:  math3d.Vec3{X: -1},
			uvOff: 0.6,
		},
		// +Y top
		{
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: 0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
			},
			norm:  math3d.Vec3{Y: 1},
			uvOff: 0.8,
		},
		// -Y bottom
		{
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: -0.5, Y: -0.5, Z: 0.5},
			},
			norm:  math3d.Vec3{Y: -1},
			uvOff: 1.0,
		},
	}

	uvQuad := [4]math3d.Vec2{
		{X: 0, Y: 0},
		{X: 0.15, Y: 0},
		{X: 0.15, Y: 0.15},
		{X: 0, Y: 0.15},
	}

	m := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, 36),
		Normals:   make([]math3d.Vec3, 0, 36),
		UVs:       make([]math3d.Vec2, 0, 36),
	}
	triOrder := [6]int{0, 1, 2, 0, 2, 3}
	for _, f := range faces {
		for _, k := range triOrder {
			m.Positions = append(m.Positions, f.verts[k])
			m.Normals = append(m.Normals, f.norm)
			m.UVs = append(m.UVs, math3d.Vec2{X: uvQuad[k].X + f.uvOff, Y: uvQuad[k].Y})
		}
	}
	return m
}

func TestMeshWeldUnindexedCube(t *testing.T) {
	built := mwldmMakeBuiltScene(mwldmMakeUnindexedCube(), nil)
	opts := DefaultMeshWeldOptions()
	opts.RespectUVs = false
	opts.RespectNormals = false

	rep, err := MeshWeldBuilt(built, opts)
	if err != nil {
		t.Fatalf("MeshWeldBuilt: %v", err)
	}
	if rep.PrimitivesProcessed != 1 {
		t.Fatalf("PrimitivesProcessed = %d, want 1", rep.PrimitivesProcessed)
	}
	if rep.VerticesBefore != 36 || rep.VerticesAfter != 8 || rep.VerticesMerged != 28 {
		t.Fatalf("vertices before=%d after=%d merged=%d, want 36->8 (28 merged)",
			rep.VerticesBefore, rep.VerticesAfter, rep.VerticesMerged)
	}
	if rep.TrianglesBefore != 12 || rep.TrianglesAfter != 12 || rep.DegeneratesDropped != 0 {
		t.Fatalf("triangles before=%d after=%d dropped=%d, want 12->12 (0 dropped)",
			rep.TrianglesBefore, rep.TrianglesAfter, rep.DegeneratesDropped)
	}

	part := built.Drawables[0].Parts[0]
	if len(part.Mesh.Positions) != 8 || len(part.Mesh.Indices) != 36 {
		t.Fatalf("mesh buffers: pos=%d idx=%d, want 8 and 36", len(part.Mesh.Positions), len(part.Mesh.Indices))
	}
	for _, idx := range part.Mesh.Indices {
		if idx >= 8 {
			t.Fatalf("out-of-range index %d", idx)
		}
	}
	b := built.Drawables[0].Node.LocalBounds
	if math.Abs(float64(b.Min.X)+0.5) > 1e-5 || math.Abs(float64(b.Max.Z)-0.5) > 1e-5 {
		t.Fatalf("unexpected LocalBounds: %+v", b)
	}
}

func TestMeshWeldRespectUVs(t *testing.T) {
	// Two quads side-by-side sharing edge x=1:
	// Quad A (tris 0,1) has UVs in [0, 0.5]; internal diagonal vertices share identical UVs.
	// Quad B (tris 2,3) has UVs shifted across a UV seam (u in [0.8, 1.0]) so the shared spatial
	// edge at x=1 has distinct UVs (0.5 vs 0.8) and must remain split when RespectUVs=true.
	makeMesh := func() render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0},
				{X: 0, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0},
				{X: 1, Y: 0, Z: 0}, {X: 2, Y: 0, Z: 0}, {X: 2, Y: 1, Z: 0},
				{X: 1, Y: 0, Z: 0}, {X: 2, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0},
			},
			Normals: []math3d.Vec3{
				{Z: 1}, {Z: 1}, {Z: 1},
				{Z: 1}, {Z: 1}, {Z: 1},
				{Z: 1}, {Z: 1}, {Z: 1},
				{Z: 1}, {Z: 1}, {Z: 1},
			},
			UVs: []math3d.Vec2{
				{X: 0.0, Y: 0}, {X: 0.5, Y: 0}, {X: 0.5, Y: 1},
				{X: 0.0, Y: 0}, {X: 0.5, Y: 1}, {X: 0.0, Y: 1},
				{X: 0.8, Y: 0}, {X: 1.0, Y: 0}, {X: 1.0, Y: 1},
				{X: 0.8, Y: 0}, {X: 1.0, Y: 1}, {X: 0.8, Y: 1},
			},
		}
	}

	builtUV := mwldmMakeBuiltScene(makeMesh(), nil)
	optsUV := DefaultMeshWeldOptions()
	optsUV.RespectUVs = true
	optsUV.RespectNormals = false
	repUV, err := MeshWeldBuilt(builtUV, optsUV)
	if err != nil {
		t.Fatalf("MeshWeldBuilt(RespectUVs=true): %v", err)
	}
	if repUV.VerticesBefore != 12 || repUV.VerticesAfter != 8 || repUV.VerticesMerged != 4 {
		t.Fatalf("RespectUVs=true: got %d->%d (merged=%d), want 12->8 (merged=4)",
			repUV.VerticesBefore, repUV.VerticesAfter, repUV.VerticesMerged)
	}

	builtNoUV := mwldmMakeBuiltScene(makeMesh(), nil)
	optsNoUV := optsUV
	optsNoUV.RespectUVs = false
	repNoUV, err := MeshWeldBuilt(builtNoUV, optsNoUV)
	if err != nil {
		t.Fatalf("MeshWeldBuilt(RespectUVs=false): %v", err)
	}
	if repNoUV.VerticesAfter != 6 || repNoUV.VerticesMerged != 6 {
		t.Fatalf("RespectUVs=false: got %d->%d (merged=%d), want 12->6 (merged=6)",
			repNoUV.VerticesBefore, repNoUV.VerticesAfter, repNoUV.VerticesMerged)
	}
}

func TestMeshWeldRespectNormals(t *testing.T) {
	built := mwldmMakeBuiltScene(mwldmMakeUnindexedCube(), nil)
	opts := DefaultMeshWeldOptions()
	opts.RespectUVs = false
	opts.RespectNormals = true
	opts.NormalAngleDeg = 30.0

	rep, err := MeshWeldBuilt(built, opts)
	if err != nil {
		t.Fatalf("MeshWeldBuilt(RespectNormals=true): %v", err)
	}
	if rep.VerticesBefore != 36 || rep.VerticesAfter != 24 || rep.VerticesMerged != 12 {
		t.Fatalf("RespectNormals=true (30 deg): got %d->%d (merged=%d), want 36->24 (merged=12)",
			rep.VerticesBefore, rep.VerticesAfter, rep.VerticesMerged)
	}
	if rep.TrianglesAfter != 12 || rep.DegeneratesDropped != 0 {
		t.Fatalf("unexpected triangles: after=%d dropped=%d", rep.TrianglesAfter, rep.DegeneratesDropped)
	}

	builtWide := mwldmMakeBuiltScene(mwldmMakeUnindexedCube(), nil)
	optsWide := opts
	optsWide.NormalAngleDeg = 95.0
	repWide, err := MeshWeldBuilt(builtWide, optsWide)
	if err != nil {
		t.Fatalf("MeshWeldBuilt(95 deg): %v", err)
	}
	if repWide.VerticesAfter != 8 {
		t.Fatalf("RespectNormals=true (95 deg): got %d vertices, want 8", repWide.VerticesAfter)
	}
}

func TestMeshWeldDropDegeneratesAndRecomputeNormals(t *testing.T) {
	makeSliverMesh := func() render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0},
				{X: 1, Y: 0, Z: 0},
				{X: 0, Y: 1, Z: 0},
				{X: 1, Y: 0, Z: 0},
				{X: 1.004, Y: 0, Z: 0},
				{X: 1, Y: 1, Z: 0},
			},
			Normals: []math3d.Vec3{
				{Z: 1}, {Z: 1}, {Z: 1},
				{Z: 1}, {Z: 1}, {Z: 1},
			},
			Indices: []uint32{0, 1, 2, 3, 4, 5},
		}
	}

	built := mwldmMakeBuiltScene(makeSliverMesh(), nil)
	opts := DefaultMeshWeldOptions()
	opts.Distance = 0.01
	opts.RespectUVs = false
	opts.DropDegenerates = true
	opts.RecomputeNormals = true

	rep, err := MeshWeldBuilt(built, opts)
	if err != nil {
		t.Fatalf("MeshWeldBuilt: %v", err)
	}
	if rep.TrianglesBefore != 2 || rep.TrianglesAfter != 1 || rep.DegeneratesDropped != 1 {
		t.Fatalf("sliver drop: before=%d after=%d dropped=%d, want 2->1 (1 dropped)",
			rep.TrianglesBefore, rep.TrianglesAfter, rep.DegeneratesDropped)
	}
	if rep.VerticesAfter != 3 {
		t.Fatalf("VerticesAfter = %d, want 3 after orphan compaction", rep.VerticesAfter)
	}
	for i, n := range built.Drawables[0].Parts[0].Mesh.Normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal[%d] not unit length: %v (len=%v)", i, n, l)
		}
	}

	builtKeep := mwldmMakeBuiltScene(makeSliverMesh(), nil)
	optsKeep := opts
	optsKeep.DropDegenerates = false
	repKeep, err := MeshWeldBuilt(builtKeep, optsKeep)
	if err != nil {
		t.Fatalf("MeshWeldBuilt(DropDegenerates=false): %v", err)
	}
	if repKeep.TrianglesAfter != 2 || repKeep.DegeneratesDropped != 0 {
		t.Fatalf("DropDegenerates=false: after=%d dropped=%d, want 2 and 0",
			repKeep.TrianglesAfter, repKeep.DegeneratesDropped)
	}
}

func TestMeshWeldDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube_unindexed.glb")
	outA := filepath.Join(dir, "welded_a.glb")
	outB := filepath.Join(dir, "welded_b.glb")

	cube := mwldmMakeUnindexedCube()
	cube.Tangents = make([]math3d.Vec4, len(cube.Positions))
	cube.LinearColors = make([]math3d.Vec4, len(cube.Positions))
	for i := range cube.Positions {
		cube.Tangents[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}
		cube.LinearColors[i] = math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
	}

	built := mwldmMakeBuiltScene(cube, nil)
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB input: %v", err)
	}
	if err := os.WriteFile(inPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshWeldOptions()
	opts.RespectUVs = false
	opts.RespectNormals = false

	repA, err := MeshWeldGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("MeshWeldGLB A: %v", err)
	}
	repB, err := MeshWeldGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("MeshWeldGLB B: %v", err)
	}
	if repA.VerticesBefore != 36 || repA.VerticesAfter != 8 || repA.VerticesMerged != 28 {
		t.Fatalf("unexpected GLB weld report: %+v", repA)
	}
	if repA.VerticesAfter != repB.VerticesAfter || repA.TrianglesAfter != repB.TrianglesAfter {
		t.Fatalf("reports diverged: A=%+v B=%+v", repA, repB)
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
		t.Fatalf("MeshWeldGLB output is not byte-for-byte deterministic")
	}

	gdoc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected output meshes: %d", len(gdoc.Meshes))
	}
	prim := gdoc.Meshes[0].Primitives[0]
	if len(prim.Positions) != 8 || len(prim.Indices) != 36 {
		t.Fatalf("reloaded GLB primitive: pos=%d idx=%d, want 8 and 36", len(prim.Positions), len(prim.Indices))
	}
	if len(gdoc.Materials) != 1 || gdoc.Materials[0].Name != "weld_mat" {
		t.Fatalf("material not preserved: %+v", gdoc.Materials)
	}
}

func TestMeshWeldInvalidOptions(t *testing.T) {
	built := mwldmMakeBuiltScene(mwldmMakeUnindexedCube(), nil)
	valid := DefaultMeshWeldOptions()

	if _, err := MeshWeldBuilt(nil, valid); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	badOpts := []MeshWeldOptions{
		{Distance: 0, UVThreshold: 1e-4, NormalAngleDeg: 30},
		{Distance: -0.01, UVThreshold: 1e-4, NormalAngleDeg: 30},
		{Distance: math.NaN(), UVThreshold: 1e-4, NormalAngleDeg: 30},
		{Distance: math.Inf(1), UVThreshold: 1e-4, NormalAngleDeg: 30},
		{Distance: 0.001, UVThreshold: -1e-4, NormalAngleDeg: 30},
		{Distance: 0.001, UVThreshold: math.NaN(), NormalAngleDeg: 30},
		{Distance: 0.001, UVThreshold: 1e-4, NormalAngleDeg: -1},
		{Distance: 0.001, UVThreshold: 1e-4, NormalAngleDeg: 181},
		{Distance: 0.001, UVThreshold: 1e-4, NormalAngleDeg: math.NaN()},
	}
	for i, opts := range badOpts {
		if _, err := MeshWeldBuilt(built, opts); err == nil {
			t.Fatalf("case %d (%+v): expected validation error", i, opts)
		}
	}

	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")
	if _, err := MeshWeldGLB("", out, valid); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := MeshWeldGLB(filepath.Join(dir, "missing.glb"), "", valid); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := MeshWeldGLB(filepath.Join(dir, "missing.glb"), out, valid); err == nil {
		t.Fatalf("expected error for missing input file")
	}
}
