package authormeshchair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mmirModTestHalfBoxBuilt(minX, maxX, minY, maxY, minZ, maxZ float32) *scenemodel.Built {
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		// +Z
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: minX, Y: minY, Z: maxZ}, {X: maxX, Y: minY, Z: maxZ}, {X: maxX, Y: maxY, Z: maxZ}, {X: minX, Y: maxY, Z: maxZ}}},
		// -Z
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: maxX, Y: minY, Z: minZ}, {X: minX, Y: minY, Z: minZ}, {X: minX, Y: maxY, Z: minZ}, {X: maxX, Y: maxY, Z: minZ}}},
		// +X
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: maxX, Y: minY, Z: maxZ}, {X: maxX, Y: minY, Z: minZ}, {X: maxX, Y: maxY, Z: minZ}, {X: maxX, Y: maxY, Z: maxZ}}},
		// -X
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: minX, Y: minY, Z: minZ}, {X: minX, Y: minY, Z: maxZ}, {X: minX, Y: maxY, Z: maxZ}, {X: minX, Y: maxY, Z: minZ}}},
		// +Y
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: minX, Y: maxY, Z: maxZ}, {X: maxX, Y: maxY, Z: maxZ}, {X: maxX, Y: maxY, Z: minZ}, {X: minX, Y: maxY, Z: minZ}}},
		// -Y
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: minX, Y: minY, Z: minZ}, {X: maxX, Y: minY, Z: minZ}, {X: maxX, Y: minY, Z: maxZ}, {X: minX, Y: minY, Z: maxZ}}},
	}

	m := render3d.Mesh{}
	uvs := [4]math3d.Vec2{
		{X: 0.1, Y: 0.2},
		{X: 0.4, Y: 0.2},
		{X: 0.4, Y: 0.7},
		{X: 0.1, Y: 0.7},
	}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[i])
			m.Tangents = append(m.Tangents, math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1})
		}
		// Outward CCW winding.
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("half_box")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"half_box": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "half_box",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "steel",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.75, W: 1},
							Roughness: 0.4,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func mmirModTestSignedVolume(m render3d.Mesh) float64 {
	tc := len(m.Indices) / 3
	vol := 0.0
	for t := range tc {
		p0 := m.Positions[m.Indices[t*3]]
		p1 := m.Positions[m.Indices[t*3+1]]
		p2 := m.Positions[m.Indices[t*3+2]]
		a := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
		b := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
		c := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
		vol += mmirModDot3(a, mmirModCross3(b, c)) / 6.0
	}
	return vol
}

func TestMeshMirrorAxisXOutwardAndBounds(t *testing.T) {
	b := mmirModTestHalfBoxBuilt(0, 1, 0, 1, 0, 1)
	opts := DefaultMeshMirrorOptions()
	opts.Axes = "x"

	rep, err := MirrorMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("MirrorMeshBuilt: %v", err)
	}
	if rep.PrimitivesProcessed != 1 {
		t.Fatalf("PrimitivesProcessed = %d, want 1", rep.PrimitivesProcessed)
	}
	if rep.VerticesBefore != 24 || rep.VerticesAfter != 48 {
		t.Fatalf("Vertices = %d -> %d, want 24 -> 48", rep.VerticesBefore, rep.VerticesAfter)
	}
	if rep.TrianglesBefore != 12 || rep.TrianglesAfter != 24 {
		t.Fatalf("Triangles = %d -> %d, want 12 -> 24", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	if math.Abs(rep.BoundsMin[0]+1.0) > 1e-5 || math.Abs(rep.BoundsMax[0]-1.0) > 1e-5 {
		t.Fatalf("X bounds = [%v, %v], want [-1, 1]", rep.BoundsMin[0], rep.BoundsMax[0])
	}

	mesh := b.Drawables[0].Parts[0].Mesh
	vol := mmirModTestSignedVolume(mesh)
	if math.Abs(vol-2.0) > 1e-4 {
		t.Fatalf("signed volume = %v, want +2.0 (strictly outward)", vol)
	}

	// Verify geometric face normal agrees with vertex normal on every mirrored triangle.
	for tri := 12; tri < 24; tri++ {
		i0, i1, i2 := mesh.Indices[tri*3], mesh.Indices[tri*3+1], mesh.Indices[tri*3+2]
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
		e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
		fn, ok := mmirModNormalize3(mmirModCross3(e1, e2))
		if !ok {
			t.Fatalf("degenerate mirrored triangle %d", tri)
		}
		vn := mesh.Normals[i0]
		dot := fn[0]*float64(vn.X) + fn[1]*float64(vn.Y) + fn[2]*float64(vn.Z)
		if dot < 0.99 {
			t.Fatalf("mirrored tri %d face normal %v disagrees with vertex normal %v (dot=%v)", tri, fn, vn, dot)
		}
	}

	// Verify tangent handedness flipped on mirrored half.
	for i := 24; i < 48; i++ {
		if mesh.Tangents[i].W != -1 {
			t.Fatalf("mirrored tangent[%d].W = %v, want -1", i, mesh.Tangents[i].W)
		}
	}
}

func TestMeshMirrorAxesXZQuadruples(t *testing.T) {
	b := mmirModTestHalfBoxBuilt(0, 1, 0, 1, 0, 1)
	opts := DefaultMeshMirrorOptions()
	opts.Axes = "xz"

	rep, err := MirrorMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("MirrorMeshBuilt: %v", err)
	}
	if rep.Axes != "xz" {
		t.Fatalf("Axes = %q, want xz", rep.Axes)
	}
	if rep.TrianglesBefore != 12 || rep.TrianglesAfter != 48 {
		t.Fatalf("Triangles = %d -> %d, want 12 -> 48", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	if rep.VerticesBefore != 24 || rep.VerticesAfter != 96 {
		t.Fatalf("Vertices = %d -> %d, want 24 -> 96", rep.VerticesBefore, rep.VerticesAfter)
	}
	if math.Abs(rep.BoundsMin[0]+1.0) > 1e-5 || math.Abs(rep.BoundsMax[0]-1.0) > 1e-5 ||
		math.Abs(rep.BoundsMin[2]+1.0) > 1e-5 || math.Abs(rep.BoundsMax[2]-1.0) > 1e-5 {
		t.Fatalf("bounds = min %v max %v, want X[-1,1] Z[-1,1]", rep.BoundsMin, rep.BoundsMax)
	}

	vol := mmirModTestSignedVolume(b.Drawables[0].Parts[0].Mesh)
	if math.Abs(vol-4.0) > 1e-4 {
		t.Fatalf("signed volume = %v, want +4.0", vol)
	}
}

func TestMeshMirrorPlaneOffset(t *testing.T) {
	// Box spans X in [2, 3]; mirroring across Plane = 2.0 produces X in [1, 3].
	b := mmirModTestHalfBoxBuilt(2, 3, 0, 1, 0, 1)
	opts := DefaultMeshMirrorOptions()
	opts.Axes = "x"
	opts.Plane = 2.0

	rep, err := MirrorMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("MirrorMeshBuilt: %v", err)
	}
	if rep.Plane != 2.0 {
		t.Fatalf("Plane = %v, want 2.0", rep.Plane)
	}
	if math.Abs(rep.BoundsMin[0]-1.0) > 1e-5 || math.Abs(rep.BoundsMax[0]-3.0) > 1e-5 {
		t.Fatalf("X bounds = [%v, %v], want [1, 3]", rep.BoundsMin[0], rep.BoundsMax[0])
	}
}

func TestMeshMirrorClipSnapsSeamVertices(t *testing.T) {
	// Near-plane vertices at x = 0.0005 should snap to exact Plane = 0.0 when Clip=true and MergeThreshold=0.001.
	b := mmirModTestHalfBoxBuilt(0.0005, 1.0, 0, 1, 0, 1)
	opts := DefaultMeshMirrorOptions()
	opts.Axes = "x"
	opts.Plane = 0.0
	opts.Clip = true
	opts.MergeThreshold = 0.001
	opts.MergeThresholdSet = true

	rep, err := MirrorMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("MirrorMeshBuilt: %v", err)
	}
	if rep.VerticesClipped == 0 {
		t.Fatalf("expected VerticesClipped > 0, got 0")
	}

	mesh := b.Drawables[0].Parts[0].Mesh
	for i, pos := range mesh.Positions {
		if math.Abs(float64(pos.X)) < 0.5 && pos.X != 0 {
			t.Fatalf("vertex %d near plane was not snapped to 0: X=%v", i, pos.X)
		}
	}
}

func TestMeshMirrorFlipUVAndRecomputeNormals(t *testing.T) {
	b := mmirModTestHalfBoxBuilt(0, 1, 0, 1, 0, 1)
	opts := DefaultMeshMirrorOptions()
	opts.Axes = "x"
	opts.FlipU = true
	opts.FlipV = true
	opts.RecomputeNormals = true

	_, err := MirrorMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("MirrorMeshBuilt: %v", err)
	}
	mesh := b.Drawables[0].Parts[0].Mesh
	for i := range 24 {
		orig := mesh.UVs[i]
		mir := mesh.UVs[24+i]
		if math.Abs(float64(mir.X)-(1.0-float64(orig.X))) > 1e-5 {
			t.Fatalf("uv[%d].X mirrored = %v, want %v", i, mir.X, 1.0-orig.X)
		}
		if math.Abs(float64(mir.Y)-(1.0-float64(orig.Y))) > 1e-5 {
			t.Fatalf("uv[%d].Y mirrored = %v, want %v", i, mir.Y, 1.0-orig.Y)
		}
	}
	// All recomputed normals must be unit-length.
	for i, n := range mesh.Normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal[%d] length = %v, want 1", i, l)
		}
	}
}

func TestMeshMirrorGLBDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "half.glb")
	out1 := filepath.Join(dir, "m1.glb")
	out2 := filepath.Join(dir, "m2.glb")

	glb, _, err := sceneexportglb.ExportGLB(mmirModTestHalfBoxBuilt(0.0004, 1, 0, 1, 0, 1), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshMirrorOptions()
	opts.Axes = "xz"
	opts.Clip = true
	opts.FlipU = true

	if _, err := MirrorMeshGLB(inPath, out1, opts); err != nil {
		t.Fatalf("MirrorMeshGLB run 1: %v", err)
	}
	if _, err := MirrorMeshGLB(inPath, out2, opts); err != nil {
		t.Fatalf("MirrorMeshGLB run 2: %v", err)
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
		t.Fatalf("MirrorMeshGLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshMirrorInvalidOptions(t *testing.T) {
	b := mmirModTestHalfBoxBuilt(0, 1, 0, 1, 0, 1)

	if _, err := MirrorMeshBuilt(nil, DefaultMeshMirrorOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	badOpts := []MeshMirrorOptions{
		{Axes: "w"},
		{Axes: "xx"},
		{Axes: "xyw"},
		{Axes: "x", Plane: math.NaN()},
		{Axes: "x", Plane: math.Inf(1)},
		{Axes: "x", MergeThreshold: -0.01, MergeThresholdSet: true},
		{Axes: "x", MergeThreshold: math.NaN(), MergeThresholdSet: true},
	}
	for i, opts := range badOpts {
		if _, err := MirrorMeshBuilt(b, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	if _, err := MirrorMeshGLB("", "out.glb", DefaultMeshMirrorOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := MirrorMeshGLB("in.glb", "", DefaultMeshMirrorOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
