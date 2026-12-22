package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

func mflpMakeBoxMesh(cx, cy, cz, size float32, inverted bool) render3d.Mesh {
	half := size * 0.5
	type faceSpec struct {
		n math3d.Vec3
		t math3d.Vec4
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, math3d.Vec4{X: 1, W: 1}, [4]math3d.Vec3{{X: cx - half, Y: cy - half, Z: cz + half}, {X: cx + half, Y: cy - half, Z: cz + half}, {X: cx + half, Y: cy + half, Z: cz + half}, {X: cx - half, Y: cy + half, Z: cz + half}}},
		{math3d.Vec3{Z: -1}, math3d.Vec4{X: -1, W: 1}, [4]math3d.Vec3{{X: cx + half, Y: cy - half, Z: cz - half}, {X: cx - half, Y: cy - half, Z: cz - half}, {X: cx - half, Y: cy + half, Z: cz - half}, {X: cx + half, Y: cy + half, Z: cz - half}}},
		{math3d.Vec3{X: 1}, math3d.Vec4{Z: -1, W: 1}, [4]math3d.Vec3{{X: cx + half, Y: cy - half, Z: cz + half}, {X: cx + half, Y: cy - half, Z: cz - half}, {X: cx + half, Y: cy + half, Z: cz - half}, {X: cx + half, Y: cy + half, Z: cz + half}}},
		{math3d.Vec3{X: -1}, math3d.Vec4{Z: 1, W: 1}, [4]math3d.Vec3{{X: cx - half, Y: cy - half, Z: cz - half}, {X: cx - half, Y: cy - half, Z: cz + half}, {X: cx - half, Y: cy + half, Z: cz + half}, {X: cx - half, Y: cy + half, Z: cz - half}}},
		{math3d.Vec3{Y: 1}, math3d.Vec4{X: 1, W: 1}, [4]math3d.Vec3{{X: cx - half, Y: cy + half, Z: cz + half}, {X: cx + half, Y: cy + half, Z: cz + half}, {X: cx + half, Y: cy + half, Z: cz - half}, {X: cx - half, Y: cy + half, Z: cz - half}}},
		{math3d.Vec3{Y: -1}, math3d.Vec4{X: 1, W: 1}, [4]math3d.Vec3{{X: cx - half, Y: cy - half, Z: cz - half}, {X: cx + half, Y: cy - half, Z: cz - half}, {X: cx + half, Y: cy - half, Z: cz + half}, {X: cx - half, Y: cy - half, Z: cz + half}}},
	}
	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		n := f.n
		t := f.t
		if inverted {
			n = math3d.Vec3{X: -n.X, Y: -n.Y, Z: -n.Z}
			t.W = -t.W
		}
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
			m.Tangents = append(m.Tangents, t)
			m.Colors = append(m.Colors, core.Color(0xc89664ff))
		}
		if inverted {
			m.Indices = append(m.Indices, base, base+2, base+1, base, base+3, base+2)
		} else {
			m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
		}
	}
	return m
}

func mflpMakeSharedCubeMesh(size float32, inverted bool) render3d.Mesh {
	h := size * 0.5
	positions := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h}, // 0
		{X: h, Y: -h, Z: -h},  // 1
		{X: h, Y: h, Z: -h},   // 2
		{X: -h, Y: h, Z: -h},  // 3
		{X: -h, Y: -h, Z: h},  // 4
		{X: h, Y: -h, Z: h},   // 5
		{X: h, Y: h, Z: h},    // 6
		{X: -h, Y: h, Z: h},   // 7
	}
	// Outward CCW faces.
	indices := []uint32{
		4, 5, 6, 4, 6, 7, // +Z
		1, 0, 3, 1, 3, 2, // -Z
		5, 1, 2, 5, 2, 6, // +X
		0, 4, 7, 0, 7, 3, // -X
		7, 6, 2, 7, 2, 3, // +Y
		0, 1, 5, 0, 5, 4, // -Y
	}
	if inverted {
		for t := 0; t < len(indices); t += 3 {
			indices[t+1], indices[t+2] = indices[t+2], indices[t+1]
		}
	}
	uvs := make([]math3d.Vec2, len(positions))
	for i := range uvs {
		uvs[i] = math3d.Vec2{X: float32(i%4) * 0.25, Y: float32(i/4) * 0.5}
	}
	return render3d.Mesh{
		Positions: positions,
		UVs:       uvs,
		Indices:   indices,
	}
}

func mflpWrapBuilt(parts ...scenemodel.Part) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	root.AddChild(node)
	for i := range parts {
		parts[i].MeshID = uint32(i)
		parts[i].MaterialID = uint32(i)
		if parts[i].Material.Name == "" {
			parts[i].Material = scenemodel.Material{
				Name:      "mat",
				BaseColor: math3d.Vec4{X: 0.8, Y: 0.7, Z: 0.6, W: 1},
				Roughness: 0.5,
			}
		}
	}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "mesh",
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
}

func mflpMeshSignedVolume(m *render3d.Mesh) float64 {
	tc := len(m.Indices) / 3
	vol := 0.0
	for t := range tc {
		p0 := m.Positions[m.Indices[3*t]]
		p1 := m.Positions[m.Indices[3*t+1]]
		p2 := m.Positions[m.Indices[3*t+2]]
		v0 := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
		v1 := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
		v2 := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
		vol += mflpDot3(v0, mflpCross3(v1, v2)) / 6.0
	}
	return vol
}

func TestMeshFlipParseMode(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want MeshFlipMode
	}{
		{"outward", MeshFlipModeOutward},
		{"  OUTWARD ", MeshFlipModeOutward},
		{"inward", MeshFlipModeInward},
		{"flip", MeshFlipModeFlip},
	} {
		got, err := ParseMeshFlipMode(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("ParseMeshFlipMode(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParseMeshFlipMode("sideways"); err == nil {
		t.Fatal("expected error for invalid mode")
	}
}

func TestMeshFlipUnconditionalFlipAndAttributes(t *testing.T) {
	m := mflpMakeBoxMesh(0, 0, 0, 1.0, false)
	origUVs := append([]math3d.Vec2(nil), m.UVs...)
	origColors := append([]core.Color(nil), m.Colors...)
	origNorm0 := m.Normals[0]
	origTan0 := m.Tangents[0]

	n := len(m.Positions)
	joints := make([][4]uint16, n)
	weights := make([]math3d.Vec4, n)
	for i := range n {
		joints[i] = [4]uint16{1, 2, 0, 0}
		weights[i] = math3d.Vec4{X: 0.7, Y: 0.3}
	}
	part := scenemodel.Part{
		Mesh: m,
		Skin: &scenemodel.PartSkin{Joints: joints, Weights: weights},
	}
	b := mflpWrapBuilt(part)

	opts := DefaultMeshFlipOptions()
	opts.Mode = MeshFlipModeFlip
	rep, err := FlipMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("FlipMeshBuilt: %v", err)
	}
	if rep.TotalShells != 1 || rep.ShellsFlipped != 1 || rep.TrianglesFlipped != 12 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if math.Abs(rep.SignedVolumeBefore-1.0) > 1e-5 || math.Abs(rep.SignedVolumeAfter+1.0) > 1e-5 {
		t.Fatalf("unexpected volume before=%v after=%v", rep.SignedVolumeBefore, rep.SignedVolumeAfter)
	}

	outPart := &b.Drawables[0].Parts[0]
	if vol := mflpMeshSignedVolume(&outPart.Mesh); math.Abs(vol+1.0) > 1e-5 {
		t.Fatalf("mesh signed volume = %v, want -1.0", vol)
	}
	if outPart.Mesh.Normals[0] != (math3d.Vec3{X: -origNorm0.X, Y: -origNorm0.Y, Z: -origNorm0.Z}) {
		t.Fatalf("normal[0] = %v, want negated %v", outPart.Mesh.Normals[0], origNorm0)
	}
	if outPart.Mesh.Tangents[0].W != -origTan0.W {
		t.Fatalf("tangent[0].W = %v, want %v", outPart.Mesh.Tangents[0].W, -origTan0.W)
	}
	for i := range origUVs {
		if outPart.Mesh.UVs[i] != origUVs[i] {
			t.Fatalf("UV[%d] changed", i)
		}
		if outPart.Mesh.Colors[i] != origColors[i] {
			t.Fatalf("Color[%d] changed", i)
		}
		if outPart.Skin.Joints[i] != joints[i] || outPart.Skin.Weights[i] != weights[i] {
			t.Fatalf("Skin[%d] changed", i)
		}
	}
}

func TestMeshFlipOutwardMultiShell(t *testing.T) {
	outwardBox := mflpMakeBoxMesh(-2, 0, 0, 1.0, false)
	inwardBox := mflpMakeBoxMesh(2, 0, 0, 1.0, true)
	b := mflpWrapBuilt(
		scenemodel.Part{Mesh: outwardBox},
		scenemodel.Part{Mesh: inwardBox},
	)

	rep, err := FlipMeshBuilt(b, DefaultMeshFlipOptions())
	if err != nil {
		t.Fatalf("FlipMeshBuilt: %v", err)
	}
	if rep.TotalShells != 2 || rep.ShellsFlipped != 1 || rep.TrianglesFlipped != 12 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if math.Abs(rep.SignedVolumeBefore) > 1e-5 {
		t.Fatalf("SignedVolumeBefore = %v, want ~0", rep.SignedVolumeBefore)
	}
	if math.Abs(rep.SignedVolumeAfter-2.0) > 1e-5 {
		t.Fatalf("SignedVolumeAfter = %v, want ~2.0", rep.SignedVolumeAfter)
	}
	for pi := range b.Drawables[0].Parts {
		vol := mflpMeshSignedVolume(&b.Drawables[0].Parts[pi].Mesh)
		if math.Abs(vol-1.0) > 1e-5 {
			t.Fatalf("part %d signed volume = %v, want +1.0", pi, vol)
		}
	}

	// Second outward pass should be a no-op.
	rep2, err := FlipMeshBuilt(b, DefaultMeshFlipOptions())
	if err != nil {
		t.Fatalf("second FlipMeshBuilt: %v", err)
	}
	if rep2.ShellsFlipped != 0 || rep2.TrianglesFlipped != 0 {
		t.Fatalf("expected 0 flips on second pass, got %+v", rep2)
	}
}

func TestMeshFlipInwardMode(t *testing.T) {
	outwardBox := mflpMakeBoxMesh(0, 0, 0, 1.0, false)
	b := mflpWrapBuilt(scenemodel.Part{Mesh: outwardBox})

	opts := DefaultMeshFlipOptions()
	opts.Mode = MeshFlipModeInward
	rep, err := FlipMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("FlipMeshBuilt inward: %v", err)
	}
	if rep.TotalShells != 1 || rep.ShellsFlipped != 1 || rep.TrianglesFlipped != 12 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if math.Abs(rep.SignedVolumeAfter+1.0) > 1e-5 {
		t.Fatalf("SignedVolumeAfter = %v, want -1.0", rep.SignedVolumeAfter)
	}
}

func TestMeshFlipRecomputeNormalsCrease(t *testing.T) {
	// Inverted 8-vertex shared cube with 90-degree dihedral angles.
	m := mflpMakeSharedCubeMesh(1.0, true)
	joints := make([][4]uint16, len(m.Positions))
	weights := make([]math3d.Vec4, len(m.Positions))
	for i := range joints {
		joints[i] = [4]uint16{uint16(i % 4), 0, 0, 0}
		weights[i] = math3d.Vec4{X: 1}
	}
	b := mflpWrapBuilt(scenemodel.Part{
		Mesh: m,
		Skin: &scenemodel.PartSkin{Joints: joints, Weights: weights},
	})

	opts := DefaultMeshFlipOptions()
	opts.Mode = MeshFlipModeOutward
	opts.RecomputeNormals = true
	opts.CreaseDeg = 60
	opts.CreaseDegSet = true

	rep, err := FlipMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("FlipMeshBuilt recompute crease: %v", err)
	}
	if rep.ShellsFlipped != 1 || !rep.RecomputeNormals {
		t.Fatalf("unexpected report: %+v", rep)
	}
	// 8 shared corners split across 3 orthogonal faces => 24 vertices.
	if rep.InputVertices != 8 || rep.OutputVertices != 24 {
		t.Fatalf("vertices %d -> %d, want 8 -> 24", rep.InputVertices, rep.OutputVertices)
	}

	outPart := &b.Drawables[0].Parts[0]
	if len(outPart.Mesh.Normals) != 24 || len(outPart.Mesh.UVs) != 24 || len(outPart.Skin.Joints) != 24 {
		t.Fatalf("attribute length mismatch after crease split: pos=%d norm=%d uv=%d skin=%d",
			len(outPart.Mesh.Positions), len(outPart.Mesh.Normals), len(outPart.Mesh.UVs), len(outPart.Skin.Joints))
	}

	// Verify every triangle's vertex normals align with its outward geometric face normal.
	for tri := 0; tri < len(outPart.Mesh.Indices)/3; tri++ {
		i0, i1, i2 := outPart.Mesh.Indices[3*tri], outPart.Mesh.Indices[3*tri+1], outPart.Mesh.Indices[3*tri+2]
		p0, p1, p2 := outPart.Mesh.Positions[i0], outPart.Mesh.Positions[i1], outPart.Mesh.Positions[i2]
		fn, ok := mflpNormalize3(mflpCross3(
			[3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)},
			[3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)},
		))
		if !ok {
			t.Fatalf("degenerate triangle %d", tri)
		}
		for _, vi := range []uint32{i0, i1, i2} {
			vn := outPart.Mesh.Normals[vi]
			dot := mflpDot3(fn, [3]float64{float64(vn.X), float64(vn.Y), float64(vn.Z)})
			if dot < 0.999 {
				t.Fatalf("tri %d vert %d normal %v does not match outward face normal %v (dot=%v)", tri, vi, vn, fn, dot)
			}
		}
	}

	// Now test smooth shading (creaseDeg = 100 > 90) on an 8-vertex cube: should not split vertices.
	bSmooth := mflpWrapBuilt(scenemodel.Part{Mesh: mflpMakeSharedCubeMesh(1.0, false)})
	optsSmooth := DefaultMeshFlipOptions()
	optsSmooth.RecomputeNormals = true
	optsSmooth.CreaseDeg = 100
	optsSmooth.CreaseDegSet = true
	repSmooth, err := FlipMeshBuilt(bSmooth, optsSmooth)
	if err != nil {
		t.Fatalf("FlipMeshBuilt smooth: %v", err)
	}
	if repSmooth.OutputVertices != 8 {
		t.Fatalf("smooth OutputVertices = %d, want 8", repSmooth.OutputVertices)
	}
}

func TestMeshFlipGLBDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	b := mflpWrapBuilt(scenemodel.Part{Mesh: mflpMakeBoxMesh(0, 0, 0, 1.0, true)})
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshFlipOptions()
	opts.RecomputeNormals = true
	rep1, err := FlipMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("FlipMeshGLB run 1: %v", err)
	}
	rep2, err := FlipMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("FlipMeshGLB run 2: %v", err)
	}
	if rep1.ShellsFlipped != 1 || rep2.ShellsFlipped != 1 || rep1.Output != out1 {
		t.Fatalf("unexpected reports: %+v / %+v", rep1, rep2)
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
		t.Fatal("FlipMeshGLB output is not deterministic")
	}
}

func TestMeshFlipValidationErrors(t *testing.T) {
	if _, err := FlipMeshBuilt(nil, DefaultMeshFlipOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}
	b := mflpWrapBuilt(scenemodel.Part{Mesh: mflpMakeBoxMesh(0, 0, 0, 1.0, false)})

	badMode := DefaultMeshFlipOptions()
	badMode.Mode = "bogus"
	if _, err := FlipMeshBuilt(b, badMode); err == nil {
		t.Fatal("expected error for invalid mode")
	}

	badTol := DefaultMeshFlipOptions()
	badTol.WeldTol = -1e-3
	if _, err := FlipMeshBuilt(b, badTol); err == nil {
		t.Fatal("expected error for negative weld-tol")
	}

	badCrease := DefaultMeshFlipOptions()
	badCrease.CreaseDeg = 200
	badCrease.CreaseDegSet = true
	if _, err := FlipMeshBuilt(b, badCrease); err == nil {
		t.Fatal("expected error for out-of-range crease-deg")
	}

	if _, err := FlipMeshGLB("", "out.glb", DefaultMeshFlipOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := FlipMeshGLB("in.glb", "", DefaultMeshFlipOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}

// Flipping negates a morph target's normal deltas with the normals they add to, as the former kiln topo -op flip did, and keeps its position deltas.
func TestMeshFlipNegatesMorphNormals(t *testing.T) {
	m := mflpMakeBoxMesh(0, 0, 0, 1.0, false)
	b := mflpWrapBuilt(scenemodel.Part{Mesh: m})
	d := b.Drawables[0]
	n := len(m.Positions)
	deltas := make([]math3d.Vec3, n)
	normals := make([]math3d.Vec3, n)
	for i := range n {
		deltas[i] = math3d.Vec3{Y: 0.5}
		normals[i] = math3d.Vec3{X: 0.25, Z: -0.5}
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "puff", Positions: deltas, Normals: normals}}); err != nil {
		t.Fatal(err)
	}
	opts := DefaultMeshFlipOptions()
	opts.Mode = MeshFlipModeFlip
	if _, err := FlipMeshBuilt(b, opts); err != nil {
		t.Fatal(err)
	}
	targets := d.MorphTargets(0)
	if len(targets) != 1 || targets[0].Name != "puff" {
		t.Fatalf("targets %+v", targets)
	}
	for i := range n {
		if targets[0].Positions[i] != deltas[i] || targets[0].Normals[i] != (math3d.Vec3{X: -0.25, Z: 0.5}) {
			t.Fatalf("vertex %d deltas %v %v, want %v and the negated normal delta", i, targets[0].Positions[i], targets[0].Normals[i], deltas[i])
		}
	}

	// Recomputed normals leave the normal deltas alone.
	b = mflpWrapBuilt(scenemodel.Part{Mesh: mflpMakeBoxMesh(0, 0, 0, 1.0, false)})
	if err := b.Drawables[0].SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "puff", Positions: deltas, Normals: normals}}); err != nil {
		t.Fatal(err)
	}
	opts.RecomputeNormals = true
	if _, err := FlipMeshBuilt(b, opts); err != nil {
		t.Fatal(err)
	}
	if got := b.Drawables[0].MorphTargets(0); len(got) == 1 && len(got[0].Normals) == n && got[0].Normals[0] != normals[0] {
		t.Fatalf("-recompute-normals negated the normal deltas: %v", got[0].Normals[0])
	}
}
