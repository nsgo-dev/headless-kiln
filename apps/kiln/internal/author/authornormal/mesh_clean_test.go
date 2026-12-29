package authornormal

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

func mcleanTestBuilt(parts ...scenemodel.Part) *scenemodel.Built {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("mesh")
	n.SetParent(root, false)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "mesh",
			Parts:  parts,
		}},
	}
}

func mcleanTestSignedVolume(m render3d.Mesh) float64 {
	var vol6 float64
	triCount := len(m.Indices) / 3
	for t := range triCount {
		p0 := m.Positions[m.Indices[3*t]]
		p1 := m.Positions[m.Indices[3*t+1]]
		p2 := m.Positions[m.Indices[3*t+2]]
		ax, ay, az := float64(p0.X), float64(p0.Y), float64(p0.Z)
		bx, by, bz := float64(p1.X), float64(p1.Y), float64(p1.Z)
		cx, cy, cz := float64(p2.X), float64(p2.Y), float64(p2.Z)
		crx := by*cz - bz*cy
		cry := bz*cx - bx*cz
		crz := bx*cy - by*cx
		vol6 += ax*crx + ay*cry + az*crz
	}
	return vol6 / 6.0
}

func mcleanTestCube(inverted bool, hardEdges bool) render3d.Mesh {
	type faceSpec struct {
		n  math3d.Vec3
		p  [4]math3d.Vec3
		uv [4]math3d.Vec2
	}
	faces := []faceSpec{
		// +Z
		{
			n:  math3d.Vec3{Z: 1},
			p:  [4]math3d.Vec3{{X: -1, Y: -1, Z: 1}, {X: 1, Y: -1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: -1, Y: 1, Z: 1}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
		// -Z
		{
			n:  math3d.Vec3{Z: -1},
			p:  [4]math3d.Vec3{{X: 1, Y: -1, Z: -1}, {X: -1, Y: -1, Z: -1}, {X: -1, Y: 1, Z: -1}, {X: 1, Y: 1, Z: -1}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
		// +X
		{
			n:  math3d.Vec3{X: 1},
			p:  [4]math3d.Vec3{{X: 1, Y: -1, Z: 1}, {X: 1, Y: -1, Z: -1}, {X: 1, Y: 1, Z: -1}, {X: 1, Y: 1, Z: 1}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
		// -X
		{
			n:  math3d.Vec3{X: -1},
			p:  [4]math3d.Vec3{{X: -1, Y: -1, Z: -1}, {X: -1, Y: -1, Z: 1}, {X: -1, Y: 1, Z: 1}, {X: -1, Y: 1, Z: -1}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
		// +Y
		{
			n:  math3d.Vec3{Y: 1},
			p:  [4]math3d.Vec3{{X: -1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: -1}, {X: -1, Y: 1, Z: -1}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
		// -Y
		{
			n:  math3d.Vec3{Y: -1},
			p:  [4]math3d.Vec3{{X: -1, Y: -1, Z: -1}, {X: 1, Y: -1, Z: -1}, {X: 1, Y: -1, Z: 1}, {X: -1, Y: -1, Z: 1}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
	}

	if !hardEdges {
		pos := []math3d.Vec3{
			{X: -1, Y: -1, Z: -1}, // 0
			{X: 1, Y: -1, Z: -1},  // 1
			{X: 1, Y: 1, Z: -1},   // 2
			{X: -1, Y: 1, Z: -1},  // 3
			{X: -1, Y: -1, Z: 1},  // 4
			{X: 1, Y: -1, Z: 1},   // 5
			{X: 1, Y: 1, Z: 1},    // 6
			{X: -1, Y: 1, Z: 1},   // 7
		}
		idx := []uint32{
			4, 5, 6, 4, 6, 7, // +Z
			1, 0, 3, 1, 3, 2, // -Z
			5, 1, 2, 5, 2, 6, // +X
			0, 4, 7, 0, 7, 3, // -X
			7, 6, 2, 7, 2, 3, // +Y
			0, 1, 5, 0, 5, 4, // -Y
		}
		if inverted {
			for t := 0; t < len(idx)/3; t++ {
				idx[3*t+1], idx[3*t+2] = idx[3*t+2], idx[3*t+1]
			}
		}
		nrm := make([]math3d.Vec3, len(pos))
		uvs := make([]math3d.Vec2, len(pos))
		for i, p := range pos {
			n := p
			if inverted {
				n = math3d.Vec3{X: -p.X, Y: -p.Y, Z: -p.Z}
			}
			l := float32(math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z)))
			nrm[i] = math3d.Vec3{X: n.X / l, Y: n.Y / l, Z: n.Z / l}
			uvs[i] = math3d.Vec2{X: (p.X + 1) * 0.5, Y: (p.Y + 1) * 0.5}
		}
		return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
	}

	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32
	for _, f := range faces {
		base := uint32(len(pos))
		fn := f.n
		if inverted {
			fn = math3d.Vec3{X: -fn.X, Y: -fn.Y, Z: -fn.Z}
		}
		for i := range 4 {
			pos = append(pos, f.p[i])
			nrm = append(nrm, fn)
			uvs = append(uvs, f.uv[i])
		}
		if inverted {
			idx = append(idx, base, base+2, base+1, base, base+3, base+2)
		} else {
			idx = append(idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestMeshCleanWeldAndSeams(t *testing.T) {
	// Two triangles forming a quad with duplicated coincident vertices (6 verts -> 4 verts).
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 1},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 1e-6}, // within default 1e-5 of vert 2
			{X: 0, Y: 0, Z: 1},    // coincident with vert 1
			{X: 1, Y: 0, Z: 1},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1},
			{Y: 1}, {Y: 1}, {Y: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 0},
			{X: 1, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 3, 4, 5},
	}

	b := mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: m})
	rep, err := CleanBuiltMesh(b, DefaultMeshCleanOptions())
	if err != nil {
		t.Fatalf("CleanBuiltMesh: %v", err)
	}
	if rep.VerticesWelded != 2 {
		t.Fatalf("VerticesWelded = %d, want 2", rep.VerticesWelded)
	}
	if rep.VerticesBefore != 6 || rep.VerticesAfter != 4 {
		t.Fatalf("verts = %d -> %d, want 6 -> 4", rep.VerticesBefore, rep.VerticesAfter)
	}
	gotMesh := b.Drawables[0].Parts[0].Mesh
	for _, idx := range gotMesh.Indices {
		if int(idx) >= len(gotMesh.Positions) {
			t.Fatalf("invalid index %d >= %d", idx, len(gotMesh.Positions))
		}
	}

	// Hard-edge cube (24 verts): default seam-preserving weld keeps all 24 verts; IgnoreSeams welds down to 8.
	hardCube := mcleanTestCube(false, true)
	bPreserve := mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: hardCube})
	repPreserve, err := CleanBuiltMesh(bPreserve, DefaultMeshCleanOptions())
	if err != nil {
		t.Fatalf("CleanBuiltMesh hard cube preserve: %v", err)
	}
	if repPreserve.VerticesWelded != 0 || repPreserve.VerticesAfter != 24 {
		t.Fatalf("seam-preserving weld destroyed hard edges: welded=%d after=%d", repPreserve.VerticesWelded, repPreserve.VerticesAfter)
	}

	bIgnore := mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: mcleanTestCube(false, true)})
	optsIgnore := DefaultMeshCleanOptions()
	optsIgnore.IgnoreSeams = true
	repIgnore, err := CleanBuiltMesh(bIgnore, optsIgnore)
	if err != nil {
		t.Fatalf("CleanBuiltMesh hard cube ignore seams: %v", err)
	}
	if repIgnore.VerticesWelded != 16 || repIgnore.VerticesAfter != 8 {
		t.Fatalf("ignore-seams weld got welded=%d after=%d, want 16 and 8", repIgnore.VerticesWelded, repIgnore.VerticesAfter)
	}
}

func TestMeshCleanDegenerateAndDuplicateTriangles(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},   // 0
			{X: 1, Y: 0, Z: 0},   // 1
			{X: 0, Y: 1, Z: 0},   // 2
			{X: 1, Y: 1, Z: 0},   // 3
			{X: 0.5, Y: 0, Z: 0}, // 4 (collinear with 0 and 1)
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		Indices: []uint32{
			0, 1, 2, // valid tri 1
			1, 3, 2, // valid tri 2
			0, 0, 1, // repeated-index degenerate (#1)
			0, 4, 1, // zero-area collinear sliver (#2)
			2, 0, 1, // exact duplicate of (0,1,2) same winding (#1 dup)
			1, 2, 3, // exact duplicate of (1,3,2) reversed winding (#2 dup)
		},
	}

	b := mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: m})
	opts := DefaultMeshCleanOptions()
	opts.Weld = 0
	rep, err := CleanBuiltMesh(b, opts)
	if err != nil {
		t.Fatalf("CleanBuiltMesh: %v", err)
	}
	if rep.TrianglesBefore != 6 || rep.TrianglesAfter != 2 {
		t.Fatalf("triangles = %d -> %d, want 6 -> 2", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	if rep.DegenerateRemoved != 2 {
		t.Fatalf("DegenerateRemoved = %d, want 2", rep.DegenerateRemoved)
	}
	if rep.DuplicatesRemoved != 2 {
		t.Fatalf("DuplicatesRemoved = %d, want 2", rep.DuplicatesRemoved)
	}
	// Vertex 4 became unreferenced after sliver removal -> removed by RemoveLoose.
	if rep.LooseVerticesRemoved != 1 || rep.VerticesAfter != 4 {
		t.Fatalf("LooseVerticesRemoved = %d, VerticesAfter = %d, want 1 and 4", rep.LooseVerticesRemoved, rep.VerticesAfter)
	}
}

func TestMeshCleanLooseVertices(t *testing.T) {
	pos := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 0, Y: 1, Z: 0},
	}
	nrm := []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}}
	uvs := []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}}
	// Add 10 unreferenced loose vertices at distinct positions so welding does not touch them.
	for i := range 10 {
		pos = append(pos, math3d.Vec3{X: float32(10 + i*2), Y: 5, Z: 0})
		nrm = append(nrm, math3d.Vec3{Z: 1})
		uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	}

	m := render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   []uint32{0, 1, 2},
	}
	b := mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: m})
	rep, err := CleanBuiltMesh(b, DefaultMeshCleanOptions())
	if err != nil {
		t.Fatalf("CleanBuiltMesh: %v", err)
	}
	if rep.LooseVerticesRemoved != 10 {
		t.Fatalf("LooseVerticesRemoved = %d, want 10", rep.LooseVerticesRemoved)
	}
	if rep.VerticesBefore != 13 || rep.VerticesAfter != 3 {
		t.Fatalf("verts = %d -> %d, want 13 -> 3", rep.VerticesBefore, rep.VerticesAfter)
	}
}

func TestMeshCleanInsideOutShell(t *testing.T) {
	for _, hardEdges := range []bool{false, true} {
		name := "welded"
		if hardEdges {
			name = "hard_edges"
		}
		t.Run(name, func(t *testing.T) {
			invCube := mcleanTestCube(true, hardEdges)
			if vol := mcleanTestSignedVolume(invCube); vol >= 0 {
				t.Fatalf("expected negative signed volume before cleanup, got %v", vol)
			}

			b := mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: invCube})
			rep, err := CleanBuiltMesh(b, DefaultMeshCleanOptions())
			if err != nil {
				t.Fatalf("CleanBuiltMesh: %v", err)
			}
			if rep.ShellsFlipped != 1 {
				t.Fatalf("ShellsFlipped = %d, want 1", rep.ShellsFlipped)
			}
			outMesh := b.Drawables[0].Parts[0].Mesh
			if vol := mcleanTestSignedVolume(outMesh); vol <= 0 {
				t.Fatalf("expected positive signed volume after cleanup, got %v", vol)
			}
			if len(outMesh.Normals) != len(outMesh.Positions) {
				t.Fatalf("Normals len = %d, want %d", len(outMesh.Normals), len(outMesh.Positions))
			}
			if len(outMesh.Tangents) != len(outMesh.Positions) {
				t.Fatalf("Tangents len = %d, want %d", len(outMesh.Tangents), len(outMesh.Positions))
			}
			// Check normals point outward (dot(pos, normal) > 0 for centered cube).
			for i, p := range outMesh.Positions {
				n := outMesh.Normals[i]
				dot := float64(p.X)*float64(n.X) + float64(p.Y)*float64(n.Y) + float64(p.Z)*float64(n.Z)
				if dot <= 0 {
					t.Fatalf("vertex %d normal %v still points inward at pos %v", i, n, p)
				}
			}
		})
	}
}

func TestMeshCleanStripUnusedMaterialsAndDropEmpty(t *testing.T) {
	cube := mcleanTestCube(false, false)
	// Empty/all-degenerate primitive using MaterialID 2.
	degenPart := scenemodel.Part{
		MeshID:     2,
		MaterialID: 2,
		Material:   scenemodel.Material{Name: "degen_mat"},
		Mesh: render3d.Mesh{
			Positions: []math3d.Vec3{{X: 0}, {X: 1}, {X: 2}},
			Indices:   []uint32{0, 1, 2}, // collinear zero-area
		},
	}

	b := mcleanTestBuilt(
		scenemodel.Part{
			MeshID:     1,
			MaterialID: 5,
			Material:   scenemodel.Material{Name: "used_mat", BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.2, W: 1}},
			Mesh:       cube,
		},
		degenPart,
	)
	// Attach a glTF model doc with 3 materials where only material 0 is referenced by a primitive.
	b.Models = map[string]*scenemodel.Model{
		"test": {
			Doc: &gltf.Document{
				Materials: []gltf.Material{
					{Name: "used_mat"},
					{Name: "unused_mat_1"},
					{Name: "unused_mat_2"},
				},
				Meshes: []gltf.Mesh{{
					Primitives: []gltf.Primitive{{
						Mode:     gltf.ModeTriangles,
						Material: 0,
					}},
				}},
			},
		},
	}

	rep, err := CleanBuiltMesh(b, DefaultMeshCleanOptions())
	if err != nil {
		t.Fatalf("CleanBuiltMesh: %v", err)
	}
	if rep.EmptyPrimitivesRemoved != 1 {
		t.Fatalf("EmptyPrimitivesRemoved = %d, want 1", rep.EmptyPrimitivesRemoved)
	}
	if rep.MaterialsBefore < 3 {
		t.Fatalf("MaterialsBefore = %d, want >= 3", rep.MaterialsBefore)
	}
	if rep.MaterialsAfter != 1 {
		t.Fatalf("MaterialsAfter = %d, want 1", rep.MaterialsAfter)
	}
	if len(b.Models["test"].Doc.Materials) != 1 {
		t.Fatalf("doc materials = %d, want 1", len(b.Models["test"].Doc.Materials))
	}
	if b.Drawables[0].Parts[0].MaterialID != 1 {
		t.Fatalf("compacted MaterialID = %d, want 1", b.Drawables[0].Parts[0].MaterialID)
	}

	// Verify GLB export has exactly 1 material.
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	doc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Materials) != 1 {
		t.Fatalf("exported GLB materials = %d, want 1", len(doc.Materials))
	}
}

func TestMeshCleanGLBRoundTripSkinningAndDeterminism(t *testing.T) {
	makeSkinnedBuilt := func() *scenemodel.Built {
		root := scene3d.NewNode("root")
		joint0 := scene3d.NewNode("bone0")
		joint0.SetParent(root, false)
		joint1 := scene3d.NewNode("bone1")
		joint1.SetParent(joint0, false)
		meshNode := scene3d.NewNode("skinned_mesh")
		meshNode.SetParent(root, false)

		skin := &scenemodel.Skin{
			Name:        "rig",
			Joints:      []*scene3d.Node{joint0, joint1},
			InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()},
		}

		// Inverted cube with vertex colors, UVs, skinning, plus 2 loose vertices and 1 duplicate triangle.
		m := mcleanTestCube(true, false)
		m.Indices = append(m.Indices, m.Indices[0], m.Indices[1], m.Indices[2]) // duplicate tri
		m.Positions = append(m.Positions, math3d.Vec3{X: 10, Y: 0, Z: 0}, math3d.Vec3{X: 20, Y: 0, Z: 0})
		m.Normals = append(m.Normals, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1})
		m.UVs = append(m.UVs, math3d.Vec2{}, math3d.Vec2{})

		n := len(m.Positions)
		vcols := make([]math3d.Vec4, n)
		cols := make([]core.Color, n)
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			vcols[i] = math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.9, W: 1}
			cols[i] = core.Color(0xff3399e6)
			joints[i] = [4]uint16{0, 1, 0, 0}
			weights[i] = math3d.Vec4{X: 0.75, Y: 0.25}
		}
		m.Colors = cols
		m.LinearColors = vcols

		part := scenemodel.Part{
			MeshID:       1,
			MaterialID:   1,
			Material:     scenemodel.Material{Name: "skin_mat", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}},
			Mesh:         m,
			VertexColors: vcols,
			Skin: &scenemodel.PartSkin{
				Joints:  joints,
				Weights: weights,
			},
		}
		return &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{"skinned_mesh": meshNode, "bone0": joint0, "bone1": joint1},
			Skins:   []*scenemodel.Skin{skin},
			Drawables: []*scenemodel.Drawable{{
				Node:   meshNode,
				Object: "skinned_mesh",
				Skin:   skin,
				Parts:  []scenemodel.Part{part},
			}},
		}
	}

	b1 := makeSkinnedBuilt()
	rep1, err := CleanBuiltMesh(b1, DefaultMeshCleanOptions())
	if err != nil {
		t.Fatalf("CleanBuiltMesh run 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB run 1: %v", err)
	}

	b2 := makeSkinnedBuilt()
	rep2, err := CleanBuiltMesh(b2, DefaultMeshCleanOptions())
	if err != nil {
		t.Fatalf("CleanBuiltMesh run 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB run 2: %v", err)
	}

	if rep1 != rep2 {
		t.Fatalf("non-deterministic report: %+v vs %+v", rep1, rep2)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}

	// Verify GLB round-trip via gltf.Load and ensure skinning & vertex colors survived.
	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Skins) != 1 {
		t.Fatalf("skins = %d, want 1", len(doc.Skins))
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected meshes/primitives: %d", len(doc.Meshes))
	}
	prim := doc.Meshes[0].Primitives[0]
	for _, attr := range []string{"POSITION", "NORMAL", "TEXCOORD_0", "COLOR_0", "JOINTS_0", "WEIGHTS_0"} {
		if _, ok := prim.Attributes[attr]; !ok {
			t.Fatalf("missing expected attribute %s after meshclean round-trip", attr)
		}
	}
	if rep1.ShellsFlipped != 1 || rep1.LooseVerticesRemoved != 2 || rep1.DuplicatesRemoved != 1 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
}

// TestMeshCleanKeepDuplicatesForDoubleSidedSheet keeps the back face of a sheet that reuses its front's vertices when RemoveDuplicates is off, and drops it by default.
func TestMeshCleanKeepDuplicatesForDoubleSidedSheet(t *testing.T) {
	sheet := func() render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
			Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
			Indices:   []uint32{0, 1, 2, 0, 2, 1},
		}
	}
	rep, err := CleanBuiltMesh(mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: sheet()}), DefaultMeshCleanOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.DuplicatesRemoved != 1 || rep.TrianglesAfter != 1 {
		t.Fatalf("default: %+v", rep)
	}
	opts := DefaultMeshCleanOptions()
	opts.RemoveDuplicates = false
	opts.FixWinding = false
	rep, err = CleanBuiltMesh(mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: sheet()}), opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.DuplicatesRemoved != 0 || rep.TrianglesAfter != 2 {
		t.Fatalf("RemoveDuplicates off: %+v", rep)
	}
}

// TestMeshCleanFixNormals replaces a NaN and a zero normal with the face normal and normalizes a long one, counting all three.
func TestMeshCleanFixNormals(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		Normals:   []math3d.Vec3{{X: float32(math.NaN())}, {}, {Z: 3}},
		Indices:   []uint32{0, 1, 2},
	}
	opts := DefaultMeshCleanOptions()
	opts.FixNormals = true
	b := mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: m})
	rep, err := CleanBuiltMesh(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.NormalsFixed != 3 {
		t.Fatalf("NormalsFixed = %d, want 3", rep.NormalsFixed)
	}
	for i, n := range b.Drawables[0].Parts[0].Mesh.Normals {
		if n != (math3d.Vec3{Z: 1}) {
			t.Fatalf("normal %d = %v, want +Z", i, n)
		}
	}

	untouched := mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: render3d.Mesh{
		Positions: m.Positions, Normals: []math3d.Vec3{{Z: 3}, {Z: 3}, {Z: 3}}, Indices: m.Indices,
	}})
	if rep, err := CleanBuiltMesh(untouched, DefaultMeshCleanOptions()); err != nil || rep.NormalsFixed != 0 || untouched.Drawables[0].Parts[0].Mesh.Normals[0].Z != 3 {
		t.Fatalf("FixNormals off changed normals: %+v %v", rep, err)
	}
}

// The NaN and tangent repairs of the former kiln meshnormalize.
func TestMeshCleanFixNaNAndTangents(t *testing.T) {
	nan := float32(math.NaN())
	inf := float32(math.Inf(1))
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: nan}, {X: 1}, {Y: 1}},
		// A tangent along the normal, a scaled one with w -3 and a NaN one.
		Tangents: []math3d.Vec4{{X: 1, Z: 1, W: 1}, {X: 2, W: -3}, {X: nan, W: inf}},
		Indices:  []uint32{0, 1, 2},
	}
	opts := DefaultMeshCleanOptions()
	opts.FixNaN = true
	opts.FixTangents = true
	b := mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: m})
	rep, err := CleanBuiltMesh(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.NaNsFixed != 3 || rep.TangentsFixed != 3 {
		t.Fatalf("NaNsFixed %d, TangentsFixed %d, want 3 and 3", rep.NaNsFixed, rep.TangentsFixed)
	}
	got := b.Drawables[0].Parts[0].Mesh
	if got.UVs[0] != (math3d.Vec2{}) {
		t.Fatalf("NaN UV = %v, want 0", got.UVs[0])
	}
	want := []math3d.Vec4{{X: 1, W: 1}, {X: 1, W: -1}, {X: 1, W: 1}}
	for i, tg := range got.Tangents {
		if math.Abs(float64(tg.X-want[i].X)) > 1e-6 || math.Abs(float64(tg.Y)) > 1e-6 || math.Abs(float64(tg.Z)) > 1e-6 || tg.W != want[i].W {
			t.Fatalf("tangent %d = %v, want %v", i, tg, want[i])
		}
	}

	// Off by default: the same mesh keeps its tangents.
	b = mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: render3d.Mesh{
		Positions: m.Positions, Normals: m.Normals, Tangents: []math3d.Vec4{{X: 2, W: -3}, {X: 2, W: -3}, {X: 2, W: -3}}, Indices: m.Indices,
	}})
	if rep, err := CleanBuiltMesh(b, DefaultMeshCleanOptions()); err != nil || rep.TangentsFixed != 0 || rep.NaNsFixed != 0 || b.Drawables[0].Parts[0].Mesh.Tangents[0].X != 2 {
		t.Fatalf("defaults changed tangents: %+v %v", rep, err)
	}
}

// TestMeshCleanWeldMovesWholePlaces welds two places 6 µm apart that a smooth face shares, where a hard edge keeps other vertices at one of them apart: those must move along, or the weld tears the hard edge open.
func TestMeshCleanWeldMovesWholePlaces(t *testing.T) {
	up, side := math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}
	a, b := math3d.Vec3{X: 1}, math3d.Vec3{X: 1.000006}
	top := []math3d.Vec3{a, {X: 0.5, Z: -1}, {}, b, {X: 1.5, Z: -1}, {X: 0.5, Z: -1}}
	front := []math3d.Vec3{b, {X: 1, Y: -1}, {X: 2, Y: -1}}
	m := render3d.Mesh{Positions: append(top, front...), Normals: []math3d.Vec3{up, up, up, up, up, up, side, side, side}, Indices: []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8}}
	built := mcleanTestBuilt(scenemodel.Part{MeshID: 1, MaterialID: 1, Mesh: m})
	if _, err := CleanBuiltMesh(built, DefaultMeshCleanOptions()); err != nil {
		t.Fatal(err)
	}
	got := built.Drawables[0].Parts[0].Mesh
	near := 0
	for _, p := range got.Positions {
		if p == b {
			t.Errorf("a vertex stayed at %v, off the place it was welded to", p)
		}
		if p == a {
			near++
		}
	}
	if near != 2 || len(got.Indices) != 9 {
		t.Errorf("%d vertices at the welded place and %d indices, want one for each side of the hard edge and 9", near, len(got.Indices))
	}
	if m.Positions[3] != b {
		t.Error("the caller's own positions changed")
	}
}
