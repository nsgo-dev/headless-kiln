package authoruv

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

func tripuvTestSharedBox(hx, hy, hz float32) render3d.Mesh {
	// 8 shared corner vertices, 12 outward CCW triangles.
	pos := []math3d.Vec3{
		{X: -hx, Y: -hy, Z: -hz}, // 0
		{X: hx, Y: -hy, Z: -hz},  // 1
		{X: hx, Y: hy, Z: -hz},   // 2
		{X: -hx, Y: hy, Z: -hz},  // 3
		{X: -hx, Y: -hy, Z: hz},  // 4
		{X: hx, Y: -hy, Z: hz},   // 5
		{X: hx, Y: hy, Z: hz},    // 6
		{X: -hx, Y: hy, Z: hz},   // 7
	}
	norms := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		norms[i] = p.Norm()
		uvs[i] = math3d.Vec2{X: float32(i) * 0.1, Y: float32(i) * 0.05}
	}
	idx := []uint32{
		// +Z
		4, 5, 6, 4, 6, 7,
		// -Z
		1, 0, 3, 1, 3, 2,
		// +X
		5, 1, 2, 5, 2, 6,
		// -X
		0, 4, 7, 0, 7, 3,
		// +Y
		7, 6, 2, 7, 2, 3,
		// -Y
		0, 1, 5, 0, 5, 4,
	}
	return render3d.Mesh{
		Positions: pos,
		Normals:   norms,
		UVs:       uvs,
		Indices:   idx,
	}
}

func tripuvTestHardBox(hx, hy, hz float32) render3d.Mesh {
	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: hz}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: hz}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: hz}, {X: -hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: hz}, {X: -hx, Y: -hy, Z: hz}}},
	}
	var m render3d.Mesh
	for fi, f := range faces {
		base := uint32(len(m.Positions))
		for ci, pt := range f.p {
			m.Positions = append(m.Positions, pt)
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(fi)*0.1 + float32(ci)*0.01, Y: 0.25})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func tripuvTestBuilt(mesh render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("cube")
	n.SetParent(root, false)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "cube",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "brick", BaseColor: math3d.Vec4{X: 0.7, Y: 0.3, Z: 0.2, W: 1}},
				Mesh:       mesh,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func TestTriplanarUVCubeExactScaleAndUpright(t *testing.T) {
	// 2m x 2m x 2m cube with 8 shared vertices.
	b := tripuvTestBuilt(tripuvTestSharedBox(1, 1, 1))
	opts := DefaultTriplanarUVOptions()
	rep, err := ProjectBuiltTriplanarUV(b, opts)
	if err != nil {
		t.Fatalf("ProjectBuiltTriplanarUV: %v", err)
	}

	if rep.Triangles != 12 {
		t.Fatalf("Triangles = %d, want 12", rep.Triangles)
	}
	if rep.XPlaneTris != 4 || rep.YPlaneTris != 4 || rep.ZPlaneTris != 4 {
		t.Fatalf("plane tris = (X:%d Y:%d Z:%d), want (4, 4, 4)", rep.XPlaneTris, rep.YPlaneTris, rep.ZPlaneTris)
	}
	if rep.VerticesBefore != 8 || rep.VerticesAfter != 24 {
		t.Fatalf("verts = %d -> %d, want 8 -> 24", rep.VerticesBefore, rep.VerticesAfter)
	}
	if rep.UVBoundsMin != [2]float64{-1, -1} || rep.UVBoundsMax != [2]float64{1, 1} {
		t.Fatalf("uv bounds = %v..%v, want [-1,-1]..[1,1]", rep.UVBoundsMin, rep.UVBoundsMax)
	}

	m := b.Drawables[0].Parts[0].Mesh
	if len(m.Tangents) != len(m.Positions) {
		t.Fatalf("tangents len = %d, want %d", len(m.Tangents), len(m.Positions))
	}

	// Verify every face (pair of triangles, 6 faces total) spans exact 2.0 x 2.0 UV units,
	// and every vertical wall (+X, -X, +Z, -Z) has upright +V == +Y.
	for face := range 6 {
		minU, minV := math.Inf(1), math.Inf(1)
		maxU, maxV := math.Inf(-1), math.Inf(-1)
		triStart := face * 2
		i0, i1, i2 := m.Indices[triStart*3], m.Indices[triStart*3+1], m.Indices[triStart*3+2]
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		fn := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
		isVerticalWall := math.Abs(float64(fn.Y)) < 0.5

		for ti := triStart; ti < triStart+2; ti++ {
			for k := range 3 {
				vi := m.Indices[ti*3+k]
				uv := m.UVs[vi]
				pos := m.Positions[vi]
				minU, maxU = min(minU, float64(uv.X)), max(maxU, float64(uv.X))
				minV, maxV = min(minV, float64(uv.Y)), max(maxV, float64(uv.Y))
				if isVerticalWall && math.Abs(float64(uv.Y)-float64(pos.Y)) > 1e-5 {
					t.Fatalf("face %d vertical wall vertex %d: v=%v, want y=%v (+V=+Y)", face, vi, uv.Y, pos.Y)
				}
			}
		}
		spanU, spanV := maxU-minU, maxV-minV
		if math.Abs(spanU-2.0) > 1e-5 || math.Abs(spanV-2.0) > 1e-5 {
			t.Fatalf("face %d UV span = (%.6f, %.6f), want (2.0, 2.0)", face, spanU, spanV)
		}
	}

	// Hard-edged 24-vertex cube should not split any extra vertices.
	bHard := tripuvTestBuilt(tripuvTestHardBox(1, 1, 1))
	repHard, err := ProjectBuiltTriplanarUV(bHard, DefaultTriplanarUVOptions())
	if err != nil {
		t.Fatalf("ProjectBuiltTriplanarUV (hard): %v", err)
	}
	if repHard.VerticesBefore != 24 || repHard.VerticesAfter != 24 {
		t.Fatalf("hard cube verts = %d -> %d, want 24 -> 24", repHard.VerticesBefore, repHard.VerticesAfter)
	}
}

func TestTriplanarUVTileSizeHalvesSpan(t *testing.T) {
	b := tripuvTestBuilt(tripuvTestSharedBox(1, 1, 1))
	opts := DefaultTriplanarUVOptions()
	opts.TileSize = 2.0
	rep, err := ProjectBuiltTriplanarUV(b, opts)
	if err != nil {
		t.Fatalf("ProjectBuiltTriplanarUV: %v", err)
	}
	if rep.TileSize != 2.0 {
		t.Fatalf("TileSize = %v, want 2.0", rep.TileSize)
	}
	if rep.UVBoundsMin != [2]float64{-0.5, -0.5} || rep.UVBoundsMax != [2]float64{0.5, 0.5} {
		t.Fatalf("uv bounds = %v..%v, want [-0.5,-0.5]..[0.5,0.5]", rep.UVBoundsMin, rep.UVBoundsMax)
	}

	m := b.Drawables[0].Parts[0].Mesh
	for face := range 6 {
		minU, minV := math.Inf(1), math.Inf(1)
		maxU, maxV := math.Inf(-1), math.Inf(-1)
		for ti := face * 2; ti < face*2+2; ti++ {
			for k := range 3 {
				uv := m.UVs[m.Indices[ti*3+k]]
				minU, maxU = min(minU, float64(uv.X)), max(maxU, float64(uv.X))
				minV, maxV = min(minV, float64(uv.Y)), max(maxV, float64(uv.Y))
			}
		}
		if math.Abs((maxU-minU)-1.0) > 1e-5 || math.Abs((maxV-minV)-1.0) > 1e-5 {
			t.Fatalf("face %d UV span = (%.6f, %.6f), want (1.0, 1.0)", face, maxU-minU, maxV-minV)
		}
	}
}

func TestTriplanarUVChannel1PreservesChannel0(t *testing.T) {
	origMesh := tripuvTestHardBox(1, 1, 1)
	origUV0 := append([]math3d.Vec2(nil), origMesh.UVs...)
	b := tripuvTestBuilt(origMesh)

	opts := DefaultTriplanarUVOptions()
	opts.Channel = 1
	rep, err := ProjectBuiltTriplanarUV(b, opts)
	if err != nil {
		t.Fatalf("ProjectBuiltTriplanarUV channel 1: %v", err)
	}
	if rep.Channel != 1 {
		t.Fatalf("Channel = %d, want 1", rep.Channel)
	}

	m := b.Drawables[0].Parts[0].Mesh
	if len(m.UV2s) != len(m.Positions) {
		t.Fatalf("UV2s len = %d, want %d", len(m.UV2s), len(m.Positions))
	}
	if len(m.UVs) != len(origUV0) {
		t.Fatalf("UVs len = %d, want %d", len(m.UVs), len(origUV0))
	}
	for i := range origUV0 {
		if m.UVs[i] != origUV0[i] {
			t.Fatalf("TEXCOORD_0 modified at %d: got %v, want %v", i, m.UVs[i], origUV0[i])
		}
	}
	// Verify UV2s actually hold the projected 2x2 cube UVs.
	if rep.UVBoundsMin != [2]float64{-1, -1} || rep.UVBoundsMax != [2]float64{1, 1} {
		t.Fatalf("UV2 bounds = %v..%v, want [-1,-1]..[1,1]", rep.UVBoundsMin, rep.UVBoundsMax)
	}
}

func TestTriplanarUVNormalize(t *testing.T) {
	// Rectangular 4m (X) x 2m (Y) x 2m (Z) box -> raw U spans [-2, 2] (4.0), raw V spans [-1, 1] (2.0).
	b := tripuvTestBuilt(tripuvTestSharedBox(2, 1, 1))
	opts := DefaultTriplanarUVOptions()
	opts.Normalize = true
	rep, err := ProjectBuiltTriplanarUV(b, opts)
	if err != nil {
		t.Fatalf("ProjectBuiltTriplanarUV normalize: %v", err)
	}

	if rep.UVBoundsMin[0] < -1e-6 || rep.UVBoundsMin[1] < -1e-6 ||
		rep.UVBoundsMax[0] > 1+1e-6 || rep.UVBoundsMax[1] > 1+1e-6 {
		t.Fatalf("normalized bounds out of [0,1]: %v..%v", rep.UVBoundsMin, rep.UVBoundsMax)
	}
	// Aspect ratio 4:2 preserved -> U spans 1.0, V spans 0.5.
	if math.Abs(rep.UVBoundsMax[0]-1.0) > 1e-5 || math.Abs(rep.UVBoundsMax[1]-0.5) > 1e-5 {
		t.Fatalf("normalized max bounds = %v, want [1.0, 0.5] (aspect preserved)", rep.UVBoundsMax)
	}
	for i, uv := range b.Drawables[0].Parts[0].Mesh.UVs {
		if uv.X < -1e-6 || uv.X > 1+1e-6 || uv.Y < -1e-6 || uv.Y > 1+1e-6 {
			t.Fatalf("vertex %d UV %v outside [0,1]", i, uv)
		}
	}
}

func TestTriplanarUVRotateAndOffset(t *testing.T) {
	b := tripuvTestBuilt(tripuvTestSharedBox(1, 1, 1))
	opts := DefaultTriplanarUVOptions()
	opts.RotateDeg = 90
	opts.Offset = [2]float64{0.25, -0.5}
	rep, err := ProjectBuiltTriplanarUV(b, opts)
	if err != nil {
		t.Fatalf("ProjectBuiltTriplanarUV rotate+offset: %v", err)
	}
	if math.Abs(rep.UVBoundsMin[0]-(-0.75)) > 1e-5 || math.Abs(rep.UVBoundsMax[0]-1.25) > 1e-5 ||
		math.Abs(rep.UVBoundsMin[1]-(-1.5)) > 1e-5 || math.Abs(rep.UVBoundsMax[1]-0.5) > 1e-5 {
		t.Fatalf("bounds = %v..%v, want [-0.75,-1.5]..[1.25,0.5]", rep.UVBoundsMin, rep.UVBoundsMax)
	}
}

func TestTriplanarUVPreservesAttributesAcrossSplit(t *testing.T) {
	mesh := tripuvTestSharedBox(1, 1, 1)
	n := len(mesh.Positions)
	mesh.Colors = make([]core.Color, n)
	mesh.LinearColors = make([]math3d.Vec4, n)
	vertColors := make([]math3d.Vec4, n)
	joints := make([][4]uint16, n)
	weights := make([]math3d.Vec4, n)
	morphPos := make([]math3d.Vec3, n)
	for i := range n {
		mesh.Colors[i] = core.RGB(uint32(i * 0x111111))
		mesh.LinearColors[i] = math3d.Vec4{X: float32(i) / 8, Y: 0.5, Z: 1, W: 1}
		vertColors[i] = math3d.Vec4{X: 1, Y: float32(i) / 8, Z: 0, W: 1}
		joints[i] = [4]uint16{uint16(i % 2), 0, 0, 0}
		weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
		morphPos[i] = math3d.Vec3{Y: float32(i) * 0.01}
	}
	b := tripuvTestBuilt(mesh)
	b.Drawables[0].Parts[0].VertexColors = vertColors
	b.Drawables[0].Parts[0].Skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
	if err := b.Drawables[0].SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "lift", Positions: morphPos}}); err != nil {
		t.Fatalf("SetMorphTargets: %v", err)
	}

	opts := DefaultTriplanarUVOptions()
	opts.RecalcTangents = false
	if _, err := ProjectBuiltTriplanarUV(b, opts); err != nil {
		t.Fatalf("ProjectBuiltTriplanarUV: %v", err)
	}

	p := &b.Drawables[0].Parts[0]
	gotN := len(p.Mesh.Positions)
	if gotN != 24 {
		t.Fatalf("verts = %d, want 24", gotN)
	}
	if len(p.Mesh.Normals) != gotN || len(p.Mesh.Colors) != gotN || len(p.Mesh.LinearColors) != gotN {
		t.Fatalf("mesh attribute counts mismatch: normals=%d colors=%d linColors=%d (want %d)",
			len(p.Mesh.Normals), len(p.Mesh.Colors), len(p.Mesh.LinearColors), gotN)
	}
	if len(p.VertexColors) != gotN {
		t.Fatalf("VertexColors len = %d, want %d", len(p.VertexColors), gotN)
	}
	if p.Skin == nil || len(p.Skin.Joints) != gotN || len(p.Skin.Weights) != gotN {
		t.Fatalf("Skin not expanded to %d vertices", gotN)
	}
	mts := b.Drawables[0].MorphTargets(0)
	if len(mts) != 1 || len(mts[0].Positions) != gotN {
		t.Fatalf("MorphTargets not expanded to %d vertices", gotN)
	}
}

func TestTriplanarUVGLBRoundTripAndDeterminism(t *testing.T) {
	runOnce := func() []byte {
		b := tripuvTestBuilt(tripuvTestSharedBox(1, 1, 1))
		if _, err := ProjectBuiltTriplanarUV(b, DefaultTriplanarUVOptions()); err != nil {
			t.Fatalf("ProjectBuiltTriplanarUV: %v", err)
		}
		glb, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatalf("ExportGLB: %v", err)
		}
		return glb
	}

	glb1 := runOnce()
	glb2 := runOnce()
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}

	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected GLB mesh structure: %d meshes", len(doc.Meshes))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) != 24 {
		t.Fatalf("round-tripped GLB TexCoords0 = %d, want 24", len(prim.TexCoords0))
	}
	if len(prim.Tangents) != 24 {
		t.Fatalf("round-tripped GLB Tangents = %d, want 24", len(prim.Tangents))
	}
}

func TestTriplanarUVValidationErrors(t *testing.T) {
	b := tripuvTestBuilt(tripuvTestSharedBox(1, 1, 1))
	if _, err := ProjectBuiltTriplanarUV(nil, DefaultTriplanarUVOptions()); err == nil {
		t.Fatal("expected error for nil Built")
	}
	if _, err := ProjectBuiltTriplanarUV(b, TriplanarUVOptions{TileSize: -1}); err == nil {
		t.Fatal("expected error for negative tile-size")
	}
	if _, err := ProjectBuiltTriplanarUV(b, TriplanarUVOptions{TileSize: 1, Channel: 2}); err == nil {
		t.Fatal("expected error for channel 2")
	}
	if _, err := ProjectBuiltTriplanarUV(b, TriplanarUVOptions{TileSize: 1, RotateDeg: math.NaN()}); err == nil {
		t.Fatal("expected error for NaN rotate")
	}
	if _, err := ParseTriplanarUVOffset("1.0"); err == nil {
		t.Fatal("expected error for malformed offset")
	}
}

// TestTriplanarUVStretchNormalize fills [0, 1] on each axis when Stretch is set, as the former kiln meshuvproject -normalize did.
func TestTriplanarUVStretchNormalize(t *testing.T) {
	b := tripuvTestBuilt(tripuvTestSharedBox(2, 1, 1))
	opts := DefaultTriplanarUVOptions()
	opts.Normalize = true
	opts.Stretch = true
	rep, err := ProjectBuiltTriplanarUV(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.UVBoundsMin != [2]float64{0, 0} || rep.UVBoundsMax != [2]float64{1, 1} {
		t.Fatalf("stretched bounds = %v..%v, want the unit square", rep.UVBoundsMin, rep.UVBoundsMax)
	}
}

// TestTriplanarUVOutwardUnmirrors lays every face out as seen from outside it with Outward, as the former kiln meshuvproject -mode box did, where by default the X and Y faces mirror theirs.
func TestTriplanarUVOutwardUnmirrors(t *testing.T) {
	// faceSigns returns the sign of each face's UV winding relative to its geometric winding seen from outside, +1 when the texture reads unmirrored.
	faceSigns := func(outward bool) []float64 {
		b := tripuvTestBuilt(tripuvTestHardBox(1, 1, 1))
		opts := DefaultTriplanarUVOptions()
		opts.Outward = outward
		if _, err := ProjectBuiltTriplanarUV(b, opts); err != nil {
			t.Fatal(err)
		}
		m := b.Drawables[0].Parts[0].Mesh
		var signs []float64
		for ti := 0; ti < len(m.Indices); ti += 3 {
			a, bb, c := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
			e1, e2 := m.Positions[bb].Sub(m.Positions[a]), m.Positions[c].Sub(m.Positions[a])
			n := e1.Cross(e2)
			centroid := m.Positions[a].Add(m.Positions[bb]).Add(m.Positions[c])
			geo := math.Copysign(1, float64(n.Dot(centroid)))
			du1, dv1 := m.UVs[bb].X-m.UVs[a].X, m.UVs[bb].Y-m.UVs[a].Y
			du2, dv2 := m.UVs[c].X-m.UVs[a].X, m.UVs[c].Y-m.UVs[a].Y
			signs = append(signs, geo*math.Copysign(1, float64(du1*dv2-dv1*du2)))
		}
		return signs
	}
	mirrored := 0
	for _, s := range faceSigns(false) {
		if s < 0 {
			mirrored++
		}
	}
	if mirrored == 0 {
		t.Fatal("expected the default Blender layout to mirror some faces")
	}
	for i, s := range faceSigns(true) {
		if s < 0 {
			t.Fatalf("triangle %d is mirrored with Outward", i)
		}
	}
}

// TestTriplanarUVLocalIgnoresNodeScale projects in the mesh's own space with Local, as the former kiln meshuvproject did.
func TestTriplanarUVLocalIgnoresNodeScale(t *testing.T) {
	for _, tc := range []struct {
		local bool
		want  float64
	}{{false, 2}, {true, 1}} {
		b := tripuvTestBuilt(tripuvTestSharedBox(1, 1, 1))
		b.Drawables[0].Node.SetScale(math3d.Vec3{X: 2, Y: 2, Z: 2})
		opts := DefaultTriplanarUVOptions()
		opts.Local = tc.local
		rep, err := ProjectBuiltTriplanarUV(b, opts)
		if err != nil {
			t.Fatal(err)
		}
		if rep.UVBoundsMax[0] != tc.want {
			t.Fatalf("local=%v: max U = %v, want %v", tc.local, rep.UVBoundsMax[0], tc.want)
		}
	}
}
