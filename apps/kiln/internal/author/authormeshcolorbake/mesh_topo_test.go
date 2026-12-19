package authormeshcolorbake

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
)

func mtopoTestWeldedCube() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5}, // 0
		{X: 0.5, Y: -0.5, Z: -0.5},  // 1
		{X: 0.5, Y: 0.5, Z: -0.5},   // 2
		{X: -0.5, Y: 0.5, Z: -0.5},  // 3
		{X: -0.5, Y: -0.5, Z: 0.5},  // 4
		{X: 0.5, Y: -0.5, Z: 0.5},   // 5
		{X: 0.5, Y: 0.5, Z: 0.5},    // 6
		{X: -0.5, Y: 0.5, Z: 0.5},   // 7
	}
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	uv2s := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		l := float32(math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)))
		nrm[i] = math3d.Vec3{X: p.X / l, Y: p.Y / l, Z: p.Z / l}
		uvs[i] = math3d.Vec2{X: p.X + 0.5, Y: p.Y + 0.5}
		uv2s[i] = math3d.Vec2{X: p.Z + 0.5, Y: p.Y + 0.5}
	}
	idx := []uint32{
		// +Z front
		4, 5, 6, 4, 6, 7,
		// -Z back
		1, 0, 3, 1, 3, 2,
		// +X right
		5, 1, 2, 5, 2, 6,
		// -X left
		0, 4, 7, 0, 7, 3,
		// +Y top
		7, 6, 2, 7, 2, 3,
		// -Y bottom
		0, 1, 5, 0, 5, 4,
	}
	return render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		UV2s:      uv2s,
		Indices:   idx,
	}
}

func mtopoTestSignedVolume(m render3d.Mesh) float64 {
	var vol6 float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		p0 := mtopoVec3To64(m.Positions[m.Indices[i]])
		p1 := mtopoVec3To64(m.Positions[m.Indices[i+1]])
		p2 := mtopoVec3To64(m.Positions[m.Indices[i+2]])
		cx := p1[1]*p2[2] - p1[2]*p2[1]
		cy := p1[2]*p2[0] - p1[0]*p2[2]
		cz := p1[0]*p2[1] - p1[1]*p2[0]
		vol6 += p0[0]*cx + p0[1]*cy + p0[2]*cz
	}
	return vol6 / 6.0
}

func mtopoTestBuiltFromMesh(m render3d.Mesh, withAttrs bool) *scenemodel.Built {
	node := scene3d.NewNode("cube")
	root := scene3d.NewNode("root")
	root.AddChild(node)
	part := scenemodel.Part{
		Mesh:       mtopoCloneMesh(m),
		MeshID:     1,
		MaterialID: 1,
	}
	if withAttrs {
		n := len(m.Positions)
		part.VertexColors = make([]math3d.Vec4, n)
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i, p := range m.Positions {
			if p.Y >= 0 {
				part.VertexColors[i] = math3d.Vec4{X: 1, Y: 0.2, Z: 0.1, W: 1}
				joints[i] = [4]uint16{1, 0, 0, 0}
				weights[i] = math3d.Vec4{X: 0.75, Y: 0.25}
			} else {
				part.VertexColors[i] = math3d.Vec4{X: 0.1, Y: 0.2, Z: 1, W: 1}
				joints[i] = [4]uint16{0, 1, 0, 0}
				weights[i] = math3d.Vec4{X: 0.75, Y: 0.25}
			}
		}
		part.Mesh.LinearColors = append([]math3d.Vec4(nil), part.VertexColors...)
		part.Skin = &scenemodel.PartSkin{
			Joints:  joints,
			Weights: weights,
		}
	}
	d := &scenemodel.Drawable{
		Node:   node,
		Object: "cube",
		Parts:  []scenemodel.Part{part},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMeshTopoSubdivide(t *testing.T) {
	cube := mtopoTestWeldedCube()

	// Level 1: 12 -> 48 triangles, exact same bounds and volume.
	out1, rep1, err := TopoMesh(cube, TopoOptions{
		Op:                TopoOpSubdivide,
		Levels:            1,
		LevelsSet:         true,
		RecalcTangents:    true,
		RecalcTangentsSet: true,
	})
	if err != nil {
		t.Fatalf("subdivide level 1: %v", err)
	}
	if rep1.TrianglesBefore != 12 || rep1.TrianglesAfter != 48 {
		t.Fatalf("level 1 triangles = %d -> %d, want 12 -> 48", rep1.TrianglesBefore, rep1.TrianglesAfter)
	}
	if len(out1.Indices)/3 != 48 {
		t.Fatalf("level 1 mesh triangles = %d, want 48", len(out1.Indices)/3)
	}
	for axis := range 3 {
		if math.Abs(rep1.Bounds.Min[axis]+0.5) > 1e-5 || math.Abs(rep1.Bounds.Max[axis]-0.5) > 1e-5 {
			t.Fatalf("level 1 axis %d bounds = [%v, %v], want [-0.5, 0.5]", axis, rep1.Bounds.Min[axis], rep1.Bounds.Max[axis])
		}
	}
	vol1 := mtopoTestSignedVolume(out1)
	if math.Abs(vol1-1.0) > 1e-4 {
		t.Fatalf("level 1 signed volume = %v, want 1.0", vol1)
	}
	if len(out1.UVs) != len(out1.Positions) || len(out1.UV2s) != len(out1.Positions) || len(out1.Tangents) != len(out1.Positions) {
		t.Fatalf("level 1 attribute lengths mismatch: pos=%d uv=%d uv2=%d tan=%d",
			len(out1.Positions), len(out1.UVs), len(out1.UV2s), len(out1.Tangents))
	}

	// Level 2: 12 -> 192 triangles, exact same bounds and volume.
	out2, rep2, err := TopoMesh(cube, TopoOptions{
		Op:        TopoOpSubdivide,
		Levels:    2,
		LevelsSet: true,
	})
	if err != nil {
		t.Fatalf("subdivide level 2: %v", err)
	}
	if rep2.TrianglesAfter != 192 || len(out2.Indices)/3 != 192 {
		t.Fatalf("level 2 triangles = %d (report %d), want 192", len(out2.Indices)/3, rep2.TrianglesAfter)
	}
	vol2 := mtopoTestSignedVolume(out2)
	if math.Abs(vol2-1.0) > 1e-4 {
		t.Fatalf("level 2 signed volume = %v, want 1.0", vol2)
	}
}

func TestMeshTopoPoke(t *testing.T) {
	cube := mtopoTestWeldedCube()
	out, rep, err := TopoMesh(cube, TopoOptions{
		Op:         TopoOpPoke,
		PokeOffset: 0.1,
	})
	if err != nil {
		t.Fatalf("poke: %v", err)
	}
	if rep.TrianglesBefore != 12 || rep.TrianglesAfter != 36 {
		t.Fatalf("poke triangles = %d -> %d, want 12 -> 36", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	if rep.VerticesAfter != 8+12 {
		t.Fatalf("poke vertices = %d, want 20", rep.VerticesAfter)
	}
	for axis := range 3 {
		if math.Abs(rep.Bounds.Min[axis]+0.6) > 1e-5 || math.Abs(rep.Bounds.Max[axis]-0.6) > 1e-5 {
			t.Fatalf("poke axis %d bounds = [%v, %v], want [-0.6, 0.6]", axis, rep.Bounds.Min[axis], rep.Bounds.Max[axis])
		}
	}
	if len(out.Tangents) != len(out.Positions) {
		t.Fatalf("poke tangents len = %d, want %d", len(out.Tangents), len(out.Positions))
	}
}

func TestMeshTopoFlatAndSmooth(t *testing.T) {
	cube := mtopoTestWeldedCube()

	// Flat: welded 8-vertex cube splits to 36 vertices with exact perpendicular face normals.
	flat, repFlat, err := TopoMesh(cube, TopoOptions{Op: TopoOpFlat})
	if err != nil {
		t.Fatalf("flat: %v", err)
	}
	if repFlat.VerticesBefore != 8 || repFlat.VerticesAfter != 36 {
		t.Fatalf("flat vertices = %d -> %d, want 8 -> 36", repFlat.VerticesBefore, repFlat.VerticesAfter)
	}
	if len(flat.Normals) != 36 {
		t.Fatalf("flat normals = %d, want 36", len(flat.Normals))
	}
	for i := 0; i < len(flat.Indices); i += 3 {
		p0 := mtopoVec3To64(flat.Positions[flat.Indices[i]])
		p1 := mtopoVec3To64(flat.Positions[flat.Indices[i+1]])
		p2 := mtopoVec3To64(flat.Positions[flat.Indices[i+2]])
		fn, _ := mtopoTriangleNormalArea(p0, p1, p2)
		for c := range 3 {
			n := flat.Normals[flat.Indices[i+c]]
			dot := float64(n.X)*fn[0] + float64(n.Y)*fn[1] + float64(n.Z)*fn[2]
			if math.Abs(dot-1.0) > 1e-5 {
				t.Fatalf("flat tri %d corner %d normal=%v want %v (dot=%v)", i/3, c, n, fn, dot)
			}
		}
	}

	// Smooth: flat-shaded 36-vertex cube averages corner normals to (±1, ±1, ±1)/√3.
	smooth, repSmooth, err := TopoMesh(flat, TopoOptions{Op: TopoOpSmooth})
	if err != nil {
		t.Fatalf("smooth: %v", err)
	}
	if repSmooth.VerticesAfter != 36 || repSmooth.TrianglesAfter != 12 {
		t.Fatalf("smooth counts = %d verts, %d tris, want 36, 12", repSmooth.VerticesAfter, repSmooth.TrianglesAfter)
	}
	invSqrt3 := 1.0 / math.Sqrt(3.0)
	for i, p := range smooth.Positions {
		n := smooth.Normals[i]
		wantX := math.Copysign(invSqrt3, float64(p.X))
		wantY := math.Copysign(invSqrt3, float64(p.Y))
		wantZ := math.Copysign(invSqrt3, float64(p.Z))
		if math.Abs(float64(n.X)-wantX) > 1e-4 || math.Abs(float64(n.Y)-wantY) > 1e-4 || math.Abs(float64(n.Z)-wantZ) > 1e-4 {
			t.Fatalf("smooth vert %d pos=%v normal=%v want (%.4f, %.4f, %.4f)", i, p, n, wantX, wantY, wantZ)
		}
	}
}

func TestMeshTopoFlip(t *testing.T) {
	cube := mtopoTestWeldedCube()
	origVol := mtopoTestSignedVolume(cube)
	if math.Abs(origVol-1.0) > 1e-5 {
		t.Fatalf("orig volume = %v, want 1.0", origVol)
	}

	flipped, rep, err := TopoMesh(cube, TopoOptions{Op: TopoOpFlip})
	if err != nil {
		t.Fatalf("flip: %v", err)
	}
	if rep.VerticesAfter != 8 || rep.TrianglesAfter != 12 {
		t.Fatalf("flip counts = %d verts, %d tris, want 8, 12", rep.VerticesAfter, rep.TrianglesAfter)
	}
	flipVol := mtopoTestSignedVolume(flipped)
	if math.Abs(flipVol+1.0) > 1e-5 {
		t.Fatalf("flipped volume = %v, want -1.0", flipVol)
	}
	for i := range cube.Normals {
		a, b := cube.Normals[i], flipped.Normals[i]
		if math.Abs(float64(a.X+b.X)) > 1e-5 || math.Abs(float64(a.Y+b.Y)) > 1e-5 || math.Abs(float64(a.Z+b.Z)) > 1e-5 {
			t.Fatalf("flip normal %d not negated: orig=%v flipped=%v", i, a, b)
		}
	}

	// Flipping twice recovers +1.0 volume and original normals.
	restored, _, err := TopoMesh(flipped, TopoOptions{Op: TopoOpFlip})
	if err != nil {
		t.Fatalf("flip twice: %v", err)
	}
	restVol := mtopoTestSignedVolume(restored)
	if math.Abs(restVol-1.0) > 1e-5 {
		t.Fatalf("restored volume = %v, want +1.0", restVol)
	}
}

func TestMeshTopoBuiltAttributesAndGLBRoundTrip(t *testing.T) {
	cube := mtopoTestWeldedCube()
	ops := []TopoOptions{
		{Op: TopoOpSubdivide, Levels: 1, LevelsSet: true},
		{Op: TopoOpPoke, PokeOffset: 0.05},
		{Op: TopoOpFlat},
		{Op: TopoOpSmooth},
		{Op: TopoOpFlip},
	}

	for _, opt := range ops {
		t.Run(string(opt.Op), func(t *testing.T) {
			b1 := mtopoTestBuiltFromMesh(cube, true)
			rep1, err := TopoBuilt(b1, opt)
			if err != nil {
				t.Fatalf("TopoBuilt 1 (%s): %v", opt.Op, err)
			}
			part := b1.Drawables[0].Parts[0]
			n := len(part.Mesh.Positions)
			if len(part.VertexColors) != n {
				t.Fatalf("VertexColors len=%d want %d", len(part.VertexColors), n)
			}
			if part.Skin == nil || len(part.Skin.Joints) != n || len(part.Skin.Weights) != n {
				t.Fatalf("Skin not preserved for %s (n=%d)", opt.Op, n)
			}
			for i, w := range part.Skin.Weights {
				sum := float64(w.X) + float64(w.Y) + float64(w.Z) + float64(w.W)
				if math.Abs(sum-1.0) > 1e-4 {
					t.Fatalf("vert %d skin weights sum=%v want 1.0", i, sum)
				}
			}

			// GLB round-trip & byte determinism.
			glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
			if err != nil {
				t.Fatalf("ExportGLB 1: %v", err)
			}
			doc, err := gltf.Load(glb1, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
				t.Fatalf("expected non-empty glTF mesh after round-trip")
			}

			b2 := mtopoTestBuiltFromMesh(cube, true)
			rep2, err := TopoBuilt(b2, opt)
			if err != nil {
				t.Fatalf("TopoBuilt 2 (%s): %v", opt.Op, err)
			}
			if rep1 != rep2 {
				t.Fatalf("non-deterministic report: %+v != %+v", rep1, rep2)
			}
			glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
			if err != nil {
				t.Fatalf("ExportGLB 2: %v", err)
			}
			if !bytes.Equal(glb1, glb2) {
				t.Fatalf("non-deterministic GLB output for op %s", opt.Op)
			}
		})
	}
}

func TestMeshTopoValidationErrors(t *testing.T) {
	cube := mtopoTestWeldedCube()
	badOpts := []TopoOptions{
		{Op: ""},
		{Op: "bevel"},
		{Op: TopoOpSubdivide, Levels: 0, LevelsSet: true},
		{Op: TopoOpSubdivide, Levels: 5, LevelsSet: true},
		{Op: TopoOpPoke, PokeOffset: math.NaN()},
		{Op: TopoOpPoke, PokeOffset: math.Inf(1)},
	}
	for _, opt := range badOpts {
		if _, _, err := TopoMesh(cube, opt); err == nil {
			t.Fatalf("expected error for invalid options %+v", opt)
		}
	}
	if _, err := TopoBuilt(nil, DefaultTopoOptions()); err == nil {
		t.Fatalf("expected error for nil Built")
	}
}
