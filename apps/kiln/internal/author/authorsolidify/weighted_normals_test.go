package authorsolidify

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

func wnormTestSharpCube(size float32) render3d.Mesh {
	h := size * 0.5
	corners := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h},
		{X: h, Y: -h, Z: -h},
		{X: h, Y: h, Z: -h},
		{X: -h, Y: h, Z: -h},
		{X: -h, Y: -h, Z: h},
		{X: h, Y: -h, Z: h},
		{X: h, Y: h, Z: h},
		{X: -h, Y: h, Z: h},
	}
	faces := []struct {
		v [4]int
		n math3d.Vec3
	}{
		{[4]int{0, 3, 2, 1}, math3d.Vec3{Z: -1}},
		{[4]int{4, 5, 6, 7}, math3d.Vec3{Z: 1}},
		{[4]int{0, 1, 5, 4}, math3d.Vec3{Y: -1}},
		{[4]int{3, 7, 6, 2}, math3d.Vec3{Y: 1}},
		{[4]int{0, 4, 7, 3}, math3d.Vec3{X: -1}},
		{[4]int{1, 2, 6, 5}, math3d.Vec3{X: 1}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	var pos, nrm []math3d.Vec3
	var uv []math3d.Vec2
	var idx []uint32
	for _, f := range faces {
		off := uint32(len(pos))
		for k, ci := range f.v {
			pos = append(pos, corners[ci])
			nrm = append(nrm, f.n)
			uv = append(uv, uvs[k])
		}
		idx = append(idx, off+0, off+1, off+2, off+0, off+2, off+3)
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}
}

func wnormTestWeldedCube(size float32) render3d.Mesh {
	h := size * 0.5
	pos := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h},
		{X: h, Y: -h, Z: -h},
		{X: h, Y: h, Z: -h},
		{X: -h, Y: h, Z: -h},
		{X: -h, Y: -h, Z: h},
		{X: h, Y: -h, Z: h},
		{X: h, Y: h, Z: h},
		{X: -h, Y: h, Z: h},
	}
	nrm := make([]math3d.Vec3, len(pos))
	uv := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		nrm[i] = wnormNormalizeVec3(p)
		uv[i] = math3d.Vec2{X: p.X + h, Y: p.Y + h}
	}
	idx := []uint32{
		0, 3, 2, 0, 2, 1, // -Z
		4, 5, 6, 4, 6, 7, // +Z
		0, 1, 5, 0, 5, 4, // -Y
		3, 7, 6, 3, 6, 2, // +Y
		0, 4, 7, 0, 7, 3, // -X
		1, 2, 6, 1, 6, 5, // +X
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}
}

// wnormTestChamferedBox builds a beveled 1x1x1 cube with 1-segment 45-degree chamfers via BevelMesh
// and resets its normals to unweighted averages so tests can measure weighted-normal improvement.
func wnormTestChamferedBox(t *testing.T, bevelWidth float64) render3d.Mesh {
	t.Helper()
	cube := wnormTestSharpCube(1.0)
	beveled, _, err := BevelMesh(cube, BevelOptions{
		Width:           bevelWidth,
		Segments:        1,
		AngleDeg:        30,
		ClampOverlap:    true,
		WeightedNormals: false,
	})
	if err != nil {
		t.Fatalf("BevelMesh: %v", err)
	}
	return beveled
}

// wnormTestChamferedL builds a minimal large flat top quad (1.0 x 1.0, normal +Y) joined along
// one edge to a small 45-degree bevel strip (width d, normal normalize(0, 1, 1)), with shared
// seam vertices so unweighted vs weighted normals can be compared analytically.
func wnormTestChamferedL(bevelWidth float32) render3d.Mesh {
	d := bevelWidth * float32(math.Sqrt2*0.5)
	pos := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},      // 0: back-left of large top face
		{X: 0, Y: 0, Z: 1},      // 1: shared chamfer edge left
		{X: 1, Y: 0, Z: 1},      // 2: shared chamfer edge right
		{X: 1, Y: 0, Z: 0},      // 3: back-right of large top face
		{X: 0, Y: -d, Z: 1 + d}, // 4: bottom-left of 45-deg bevel
		{X: 1, Y: -d, Z: 1 + d}, // 5: bottom-right of 45-deg bevel
	}
	nrm := make([]math3d.Vec3, len(pos))
	for i := range nrm {
		nrm[i] = math3d.Vec3{Y: 1}
	}
	uv := []math3d.Vec2{
		{X: 0, Y: 0}, {X: 0, Y: 0.8}, {X: 1, Y: 0.8}, {X: 1, Y: 0},
		{X: 0, Y: 1}, {X: 1, Y: 1},
	}
	// Large top quad (+Y): (0, 1, 2), (0, 2, 3)
	// Small 45-deg bevel (+Y/+Z): (1, 4, 5), (1, 5, 2)
	idx := []uint32{
		0, 1, 2,
		0, 2, 3,
		1, 4, 5,
		1, 5, 2,
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}
}

func assertFiniteUnitNormals(t *testing.T, m render3d.Mesh) {
	t.Helper()
	if len(m.Normals) != len(m.Positions) {
		t.Fatalf("normals len=%d, want %d", len(m.Normals), len(m.Positions))
	}
	for i, n := range m.Normals {
		if math.IsNaN(float64(n.X)) || math.IsNaN(float64(n.Y)) || math.IsNaN(float64(n.Z)) ||
			math.IsInf(float64(n.X), 0) || math.IsInf(float64(n.Y), 0) || math.IsInf(float64(n.Z), 0) {
			t.Fatalf("vertex %d has non-finite normal %v", i, n)
		}
		l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("vertex %d normal %v length=%v, want 1.0", i, n, l)
		}
	}
}

func TestWeightedNormalsBeveledBoxAlignment(t *testing.T) {
	beveled := wnormTestChamferedBox(t, 0.06)

	opts := WeightedNormalsOptions{
		Mode:             WeightedNormalsFaceArea,
		Weight:           80,
		WeightSet:        true,
		KeepSharp:        false,
		SharpAngleDeg:    60,
		SharpAngleSet:    true,
		CoplanarAngleDeg: 1.0,
		CoplanarAngleSet: true,
		Threshold:        0.01,
		ThresholdSet:     true,
		RecalcTangents:   true,
	}
	out, rep, err := ApplyWeightedNormalsMesh(beveled, opts)
	if err != nil {
		t.Fatalf("ApplyWeightedNormalsMesh: %v", err)
	}
	assertFiniteUnitNormals(t, out)

	if rep.Mode != WeightedNormalsFaceArea || rep.Weight != 80 || rep.KeepSharp {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if rep.SharpSplits != 0 {
		t.Fatalf("expected 0 sharp splits with keep-sharp=false, got %d", rep.SharpSplits)
	}
	// A 1-segment beveled box has 6 large faces + 12 bevel strips + 8 corner tris = 26 planar faces.
	if rep.PlanarFaces != 26 {
		t.Fatalf("PlanarFaces = %d, want 26", rep.PlanarFaces)
	}

	// Check vertices on the border of the +Y large flat face (Y == +0.5):
	// With face-area weight=80, their normals must strongly align with +Y (dot > 0.98).
	checked := 0
	minDot := 2.0
	for i, p := range out.Positions {
		if math.Abs(float64(p.Y)-0.5) < 1e-4 {
			dot := float64(out.Normals[i].Y)
			if dot < minDot {
				minDot = dot
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("found no vertices on +Y large face")
	}
	if minDot <= 0.98 {
		t.Fatalf("+Y large face border min dot = %.6f, want > 0.98", minDot)
	}
}

func TestWeightedNormalsAllModesFiniteUnit(t *testing.T) {
	beveled := wnormTestChamferedBox(t, 0.08)

	for _, mode := range []WeightedNormalsMode{
		WeightedNormalsFaceArea,
		WeightedNormalsCornerAngle,
		WeightedNormalsAreaAngle,
	} {
		opts := DefaultWeightedNormalsOptions()
		opts.Mode = mode
		opts.KeepSharp = false
		out, rep, err := ApplyWeightedNormalsMesh(beveled, opts)
		if err != nil {
			t.Fatalf("mode %s failed: %v", mode, err)
		}
		assertFiniteUnitNormals(t, out)
		if rep.Mode != mode {
			t.Fatalf("report mode = %q, want %q", rep.Mode, mode)
		}
		if len(out.Tangents) != len(out.Positions) {
			t.Fatalf("mode %s: tangents len = %d, want %d", mode, len(out.Tangents), len(out.Positions))
		}
	}
}

func TestWeightedNormalsKeepSharpCube(t *testing.T) {
	for _, tc := range []struct {
		name string
		mesh render3d.Mesh
	}{
		{"unwelded_cube", wnormTestSharpCube(1.0)},
		{"welded_cube", wnormTestWeldedCube(1.0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultWeightedNormalsOptions()
			opts.KeepSharp = true
			opts.SharpAngleDeg = 60

			out, rep, err := ApplyWeightedNormalsMesh(tc.mesh, opts)
			if err != nil {
				t.Fatalf("ApplyWeightedNormalsMesh: %v", err)
			}
			assertFiniteUnitNormals(t, out)
			if rep.PlanarFaces != 6 {
				t.Fatalf("PlanarFaces = %d, want 6", rep.PlanarFaces)
			}
			if rep.SharpSplits != 16 {
				t.Fatalf("SharpSplits = %d, want 16 (2 splits x 8 corners)", rep.SharpSplits)
			}
			// Every triangle's 3 vertex normals must match the triangle's exact geometric face normal (dot == 1.0).
			for i := 0; i < len(out.Indices); i += 3 {
				i0, i1, i2 := out.Indices[i], out.Indices[i+1], out.Indices[i+2]
				v0 := [3]float64{float64(out.Positions[i0].X), float64(out.Positions[i0].Y), float64(out.Positions[i0].Z)}
				v1 := [3]float64{float64(out.Positions[i1].X), float64(out.Positions[i1].Y), float64(out.Positions[i1].Z)}
				v2 := [3]float64{float64(out.Positions[i2].X), float64(out.Positions[i2].Y), float64(out.Positions[i2].Z)}
				fn, _ := wnormTriNormalArea(v0, v1, v2)
				for _, vi := range []uint32{i0, i1, i2} {
					n := out.Normals[vi]
					dot := float64(n.X)*fn[0] + float64(n.Y)*fn[1] + float64(n.Z)*fn[2]
					if dot < 0.99999 {
						t.Fatalf("tri %d vert %d normal %v dot face %v = %.6f, want 1.0", i/3, vi, n, fn, dot)
					}
				}
			}
		})
	}
}

func TestWeightedNormalsWeightMonotonicity(t *testing.T) {
	// Use a 1.0x1.0 flat face joined to a 0.35-wide 45-degree bevel strip (area ratio ~2.86)
	// so weight=10 vs weight=90 shows a clear, strictly increasing alignment toward +Y.
	mesh := wnormTestChamferedL(0.35)

	optsLow := DefaultWeightedNormalsOptions()
	optsLow.Mode = WeightedNormalsFaceArea
	optsLow.Weight = 10
	optsLow.KeepSharp = false
	outLow, _, err := ApplyWeightedNormalsMesh(mesh, optsLow)
	if err != nil {
		t.Fatalf("weight 10: %v", err)
	}

	optsHigh := DefaultWeightedNormalsOptions()
	optsHigh.Mode = WeightedNormalsFaceArea
	optsHigh.Weight = 90
	optsHigh.KeepSharp = false
	outHigh, _, err := ApplyWeightedNormalsMesh(mesh, optsHigh)
	if err != nil {
		t.Fatalf("weight 90: %v", err)
	}

	// Vertex 1 and 2 lie on the shared chamfer edge; both should have identical normals
	// (confirming coplanar quad grouping is invariant to triangulation diagonal!).
	if math.Abs(float64(outLow.Normals[1].Y)-float64(outLow.Normals[2].Y)) > 1e-5 {
		t.Fatalf("quad diagonal bias detected at weight=10: v1=%v v2=%v", outLow.Normals[1], outLow.Normals[2])
	}
	if math.Abs(float64(outHigh.Normals[1].Y)-float64(outHigh.Normals[2].Y)) > 1e-5 {
		t.Fatalf("quad diagonal bias detected at weight=90: v1=%v v2=%v", outHigh.Normals[1], outHigh.Normals[2])
	}

	dotLow := float64(outLow.Normals[1].Y)
	dotHigh := float64(outHigh.Normals[1].Y)
	if dotHigh <= dotLow+0.01 {
		t.Fatalf("expected weight 90 dot (%.6f) > weight 10 dot (%.6f) + 0.01", dotHigh, dotLow)
	}
	if dotHigh < 0.99 {
		t.Fatalf("expected weight 90 dot (%.6f) >= 0.99", dotHigh)
	}
}

func TestWeightedNormalsUVSeamAndAttributesRoundTrip(t *testing.T) {
	// Build a beveled box wrapped in a Built scene with vertex colors and skinning,
	// run ApplyWeightedNormalsBuilt, export GLB twice and verify round-trip + determinism.
	beveled := wnormTestChamferedBox(t, 0.06)
	nv := len(beveled.Positions)

	vcols := make([]math3d.Vec4, nv)
	joints := make([][4]uint16, nv)
	weights := make([]math3d.Vec4, nv)
	for i := range nv {
		vcols[i] = math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.8, W: 1.0}
		joints[i] = [4]uint16{0, 0, 0, 0}
		weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
	}

	makeBuilt := func() *scenemodel.Built {
		root := scene3d.NewNode("root")
		joint := scene3d.NewNode("bone0")
		root.AddChild(joint)
		meshNode := scene3d.NewNode("bevel_box")
		root.AddChild(meshNode)
		mCopy := render3d.Mesh{
			Positions: append([]math3d.Vec3(nil), beveled.Positions...),
			Normals:   append([]math3d.Vec3(nil), beveled.Normals...),
			UVs:       append([]math3d.Vec2(nil), beveled.UVs...),
			Indices:   append([]uint32(nil), beveled.Indices...),
		}
		skin := &scenemodel.Skin{
			Joints:      []*scene3d.Node{joint},
			InverseBind: []math3d.Mat4{math3d.Mat4Identity()},
		}
		d := &scenemodel.Drawable{
			Node:   meshNode,
			Object: "bevel_box",
			Skin:   skin,
			Parts: []scenemodel.Part{{
				Mesh:         mCopy,
				MeshID:       1,
				MaterialID:   1,
				Material:     scenemodel.Material{Name: "box_mat", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.5},
				VertexColors: append([]math3d.Vec4(nil), vcols...),
				Skin: &scenemodel.PartSkin{
					Joints:  append([][4]uint16(nil), joints...),
					Weights: append([]math3d.Vec4(nil), weights...),
				},
			}},
		}
		return &scenemodel.Built{
			Layers:    map[string]*scene3d.Node{"main": root},
			Objects:   map[string]*scene3d.Node{"bevel_box": meshNode},
			Skins:     []*scenemodel.Skin{skin},
			Drawables: []*scenemodel.Drawable{d},
		}
	}

	opts := DefaultWeightedNormalsOptions()
	opts.Weight = 75
	opts.KeepSharp = false

	b1 := makeBuilt()
	rep1, err := ApplyWeightedNormalsBuilt(b1, opts)
	if err != nil {
		t.Fatalf("ApplyWeightedNormalsBuilt 1: %v", err)
	}
	p1 := b1.Drawables[0].Parts[0]
	if len(p1.VertexColors) != len(p1.Mesh.Positions) {
		t.Fatalf("VertexColors len = %d, want %d", len(p1.VertexColors), len(p1.Mesh.Positions))
	}
	if p1.Skin == nil || len(p1.Skin.Joints) != len(p1.Mesh.Positions) || len(p1.Skin.Weights) != len(p1.Mesh.Positions) {
		t.Fatalf("Skin not preserved: %+v", p1.Skin)
	}
	if len(p1.Mesh.Tangents) != len(p1.Mesh.Positions) {
		t.Fatalf("Tangents len = %d, want %d", len(p1.Mesh.Tangents), len(p1.Mesh.Positions))
	}

	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatal("reloaded GLB has no meshes")
	}

	// Byte-for-byte determinism check.
	b2 := makeBuilt()
	rep2, err := ApplyWeightedNormalsBuilt(b2, opts)
	if err != nil {
		t.Fatalf("ApplyWeightedNormalsBuilt 2: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("non-deterministic reports: %+v vs %+v", rep1, rep2)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output not deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
}

// TestWeightedNormalsFlatKeepsMorphTargets checks that flat normals share vertices only within a flat face and carry morph targets over to the split ones.
func TestWeightedNormalsFlatKeepsMorphTargets(t *testing.T) {
	d := &scenemodel.Drawable{Node: scene3d.NewNode("cube"), Object: "cube", Parts: []scenemodel.Part{{Mesh: wnormTestWeldedCube(1)}}}
	orig := append([]math3d.Vec3(nil), d.Parts[0].Mesh.Positions...)
	deltas, normals := make([]math3d.Vec3, len(orig)), make([]math3d.Vec3, len(orig))
	for i := range orig {
		deltas[i], normals[i] = math3d.Vec3{Y: float32(i)}, math3d.Vec3{X: float32(i)}
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "lift", Positions: deltas, Normals: normals}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyWeightedNormalsBuilt(&scenemodel.Built{Drawables: []*scenemodel.Drawable{d}}, WeightedNormalsOptions{Mode: WeightedNormalsFlat}); err != nil {
		t.Fatal(err)
	}
	m, targets := d.Parts[0].Mesh, d.MorphTargets(0)
	if len(m.Positions) != 24 || len(targets) != 1 || targets[0].Name != "lift" || len(targets[0].Positions) != 24 || len(targets[0].Normals) != 24 {
		t.Fatalf("flat normals gave %d vertices, want 4 for each of the cube's 6 faces, and targets %+v", len(m.Positions), targets)
	}
	for i, p := range m.Positions {
		n := m.Normals[i]
		if a := math.Abs(float64(n.X)) + math.Abs(float64(n.Y)) + math.Abs(float64(n.Z)); math.Abs(a-1) > 1e-6 || p.Dot(n) < 0.49 {
			t.Errorf("vertex %d at %v has normal %v, want its face's", i, p, n)
		}
		src := -1
		for k, o := range orig {
			if o == p {
				src = k
			}
		}
		if targets[0].Positions[i] != deltas[src] || targets[0].Normals[i] != normals[src] {
			t.Errorf("vertex %d from corner %d has deltas %v %v, want %v %v", i, src, targets[0].Positions[i], targets[0].Normals[i], deltas[src], normals[src])
		}
	}
}
