package authormeshchest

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

type muvpkQuadSpec struct {
	x0, y0, z float32
	w, h      float32
	u0, v0    float32
	uw, vh    float32
}

func muvpkBuildQuadsScene(quads []muvpkQuadSpec, withTangents bool) *scenemodel.Built {
	var (
		positions []math3d.Vec3
		normals   []math3d.Vec3
		uvs       []math3d.Vec2
		indices   []uint32
	)
	for _, q := range quads {
		base := uint32(len(positions))
		positions = append(positions,
			math3d.Vec3{X: q.x0, Y: q.y0, Z: q.z},
			math3d.Vec3{X: q.x0 + q.w, Y: q.y0, Z: q.z},
			math3d.Vec3{X: q.x0 + q.w, Y: q.y0 + q.h, Z: q.z},
			math3d.Vec3{X: q.x0, Y: q.y0 + q.h, Z: q.z},
		)
		normals = append(normals,
			math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1},
		)
		uvs = append(uvs,
			math3d.Vec2{X: q.u0, Y: q.v0},
			math3d.Vec2{X: q.u0 + q.uw, Y: q.v0},
			math3d.Vec2{X: q.u0 + q.uw, Y: q.v0 + q.vh},
			math3d.Vec2{X: q.u0, Y: q.v0 + q.vh},
		)
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	m := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	if withTangents {
		mtanComputeMeshTangents(&m, DefaultMeshTangentsOptions(), nil)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("quads")
	root.AddChild(node)

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quads": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "quads",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func muvpkQuadUVBounds(uvs []math3d.Vec2, quadIdx int) (minU, minV, maxU, maxV float64) {
	minU, minV = math.Inf(1), math.Inf(1)
	maxU, maxV = math.Inf(-1), math.Inf(-1)
	base := quadIdx * 4
	for i := base; i < base+4; i++ {
		u, v := float64(uvs[i].X), float64(uvs[i].Y)
		if u < minU {
			minU = u
		}
		if v < minV {
			minV = v
		}
		if u > maxU {
			maxU = u
		}
		if v > maxV {
			maxV = v
		}
	}
	return
}

func muvpkQuadUVArea(uvs []math3d.Vec2, quadIdx int) float64 {
	b := quadIdx * 4
	return muvpkTriUVArea(uvs[b], uvs[b+1], uvs[b+2]) + muvpkTriUVArea(uvs[b], uvs[b+2], uvs[b+3])
}

func TestMeshUVPackOverlappingQuads(t *testing.T) {
	built := muvpkBuildQuadsScene([]muvpkQuadSpec{
		{x0: 0, y0: 0, z: 0, w: 1, h: 1, u0: 0, v0: 0, uw: 1, vh: 1},
		{x0: 2, y0: 0, z: 0, w: 1, h: 1, u0: 0, v0: 0, uw: 1, vh: 1},
	}, false)

	opts := DefaultMeshUVPackOptions()
	opts.Margin = 0.02

	rep, err := PackMeshUVBuilt(built, opts)
	if err != nil {
		t.Fatalf("PackMeshUVBuilt: %v", err)
	}
	if rep.IslandCount != 2 {
		t.Fatalf("IslandCount = %d, want 2", rep.IslandCount)
	}
	if rep.Triangles != 4 {
		t.Fatalf("Triangles = %d, want 4", rep.Triangles)
	}
	if rep.UVMin[0] < opts.Margin-1e-5 || rep.UVMin[1] < opts.Margin-1e-5 {
		t.Fatalf("UVMin %v violates border margin %v", rep.UVMin, opts.Margin)
	}
	if rep.UVMax[0] > 1.0-opts.Margin+1e-5 || rep.UVMax[1] > 1.0-opts.Margin+1e-5 {
		t.Fatalf("UVMax %v violates border margin %v", rep.UVMax, opts.Margin)
	}
	if rep.Coverage <= 0 || rep.Coverage > 1.0 {
		t.Fatalf("Coverage = %v, want in (0, 1]", rep.Coverage)
	}

	uvs := built.Drawables[0].Parts[0].Mesh.UVs
	aMinU, aMinV, aMaxU, aMaxV := muvpkQuadUVBounds(uvs, 0)
	bMinU, bMinV, bMaxU, bMaxV := muvpkQuadUVBounds(uvs, 1)

	// Check strictly inside [0, 1]^2.
	for i, uv := range uvs {
		if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
			t.Fatalf("uv[%d] = %v outside [0,1]^2", i, uv)
		}
	}

	// Compute separating gap along U and V axes; at least one axis must have gap >= Margin.
	gapU := math.Max(bMinU-aMaxU, aMinU-bMaxU)
	gapV := math.Max(bMinV-aMaxV, aMinV-bMaxV)
	sepGap := math.Max(gapU, gapV)
	if sepGap < opts.Margin-1e-5 {
		t.Fatalf("islands overlap or gap too small: A=[%.4f..%.4f, %.4f..%.4f] B=[%.4f..%.4f, %.4f..%.4f] gap=%.5f want>=%.5f",
			aMinU, aMaxU, aMinV, aMaxV, bMinU, bMaxU, bMinV, bMaxV, sepGap, opts.Margin)
	}
}

func TestMeshUVPackNormalizeScale(t *testing.T) {
	// 2m x 2m quad (area 4) and 1m x 1m quad (area 1), both starting with [0,1]^2 UVs.
	builtNorm := muvpkBuildQuadsScene([]muvpkQuadSpec{
		{x0: 0, y0: 0, z: 0, w: 2, h: 2, u0: 0, v0: 0, uw: 1, vh: 1},
		{x0: 3, y0: 0, z: 0, w: 1, h: 1, u0: 0, v0: 0, uw: 1, vh: 1},
	}, false)

	opts := DefaultMeshUVPackOptions()
	opts.NormalizeScale = true
	opts.Margin = 0.01

	rep, err := PackMeshUVBuilt(builtNorm, opts)
	if err != nil {
		t.Fatalf("PackMeshUVBuilt(NormalizeScale=true): %v", err)
	}
	if rep.IslandCount != 2 || !rep.NormalizeScale {
		t.Fatalf("unexpected report: %+v", rep)
	}

	uvs := builtNorm.Drawables[0].Parts[0].Mesh.UVs
	areaBig := muvpkQuadUVArea(uvs, 0)
	areaSmall := muvpkQuadUVArea(uvs, 1)
	ratio := areaBig / areaSmall
	if math.Abs(ratio-4.0) > 0.05 {
		t.Fatalf("normalized UV area ratio big/small = %.4f (big=%.5f small=%.5f), want ~4.0", ratio, areaBig, areaSmall)
	}

	// With NormalizeScale=false, both islands keep their original equal [0,1] UV area -> ratio ~1.0.
	builtRaw := muvpkBuildQuadsScene([]muvpkQuadSpec{
		{x0: 0, y0: 0, z: 0, w: 2, h: 2, u0: 0, v0: 0, uw: 1, vh: 1},
		{x0: 3, y0: 0, z: 0, w: 1, h: 1, u0: 0, v0: 0, uw: 1, vh: 1},
	}, false)
	opts.NormalizeScale = false
	if _, err := PackMeshUVBuilt(builtRaw, opts); err != nil {
		t.Fatalf("PackMeshUVBuilt(NormalizeScale=false): %v", err)
	}
	rawUVs := builtRaw.Drawables[0].Parts[0].Mesh.UVs
	rawRatio := muvpkQuadUVArea(rawUVs, 0) / muvpkQuadUVArea(rawUVs, 1)
	if math.Abs(rawRatio-1.0) > 0.02 {
		t.Fatalf("unnormalized UV area ratio = %.4f, want ~1.0", rawRatio)
	}
}

func TestMeshUVPackChannel1CopyFromUV0(t *testing.T) {
	built := muvpkBuildQuadsScene([]muvpkQuadSpec{
		{x0: 0, y0: 0, z: 0, w: 1, h: 1, u0: 0, v0: 0, uw: 2, vh: 2},
		{x0: 2, y0: 0, z: 0, w: 1, h: 1, u0: 0, v0: 0, uw: 2, vh: 2},
	}, false)

	origUV0 := append([]math3d.Vec2(nil), built.Drawables[0].Parts[0].Mesh.UVs...)

	// Without CopyFromUV0, channel 1 is missing -> error.
	optsNoCopy := DefaultMeshUVPackOptions()
	optsNoCopy.UVChannel = 1
	optsNoCopy.CopyFromUV0 = false
	if _, err := PackMeshUVBuilt(built, optsNoCopy); err == nil {
		t.Fatalf("expected error packing missing UV1 with CopyFromUV0=false")
	}

	// With CopyFromUV0=true, UV0 is untouched and UV1 is packed cleanly.
	optsCopy := DefaultMeshUVPackOptions()
	optsCopy.UVChannel = 1
	optsCopy.CopyFromUV0 = true
	optsCopy.Margin = 0.02

	rep, err := PackMeshUVBuilt(built, optsCopy)
	if err != nil {
		t.Fatalf("PackMeshUVBuilt(UV1, CopyFromUV0): %v", err)
	}
	if rep.UVChannel != 1 || rep.IslandCount != 2 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	m := &built.Drawables[0].Parts[0].Mesh
	if len(m.UV2s) != len(origUV0) {
		t.Fatalf("UV2s len = %d, want %d", len(m.UV2s), len(origUV0))
	}
	for i := range origUV0 {
		if m.UVs[i] != origUV0[i] {
			t.Fatalf("UV0[%d] modified: got %v, want %v", i, m.UVs[i], origUV0[i])
		}
		if m.UV2s[i].X < 0 || m.UV2s[i].X > 1 || m.UV2s[i].Y < 0 || m.UV2s[i].Y > 1 {
			t.Fatalf("UV2[%d] = %v outside [0,1]^2", i, m.UV2s[i])
		}
	}

	aMinU, aMinV, aMaxU, aMaxV := muvpkQuadUVBounds(m.UV2s, 0)
	bMinU, bMinV, bMaxU, bMaxV := muvpkQuadUVBounds(m.UV2s, 1)
	sepGap := math.Max(math.Max(bMinU-aMaxU, aMinU-bMaxU), math.Max(bMinV-aMaxV, aMinV-bMaxV))
	if sepGap < optsCopy.Margin-1e-5 {
		t.Fatalf("UV1 islands gap %.5f < margin %.5f", sepGap, optsCopy.Margin)
	}
}

func TestMeshUVPackAllowRotateAndTangents(t *testing.T) {
	// One horizontal 4x1 strip and one vertical 1x4 strip: with rotation they pack
	// side-by-side into ~4x2 (much higher coverage than without rotation, which needs 5x4).
	specs := []muvpkQuadSpec{
		{x0: 0, y0: 0, z: 0, w: 4, h: 1, u0: 0, v0: 0, uw: 4, vh: 1},
		{x0: 0, y0: 2, z: 0, w: 1, h: 4, u0: 0, v0: 0, uw: 1, vh: 4},
	}

	builtRot := muvpkBuildQuadsScene(specs, true)
	optsRot := DefaultMeshUVPackOptions()
	optsRot.AllowRotate = true
	optsRot.Margin = 0.01

	repRot, err := PackMeshUVBuilt(builtRot, optsRot)
	if err != nil {
		t.Fatalf("PackMeshUVBuilt(AllowRotate=true): %v", err)
	}

	builtNoRot := muvpkBuildQuadsScene(specs, true)
	optsNoRot := DefaultMeshUVPackOptions()
	optsNoRot.AllowRotate = false
	optsNoRot.Margin = 0.01

	repNoRot, err := PackMeshUVBuilt(builtNoRot, optsNoRot)
	if err != nil {
		t.Fatalf("PackMeshUVBuilt(AllowRotate=false): %v", err)
	}

	if repNoRot.RotatedIslands != 0 {
		t.Fatalf("AllowRotate=false still rotated %d islands", repNoRot.RotatedIslands)
	}
	if repRot.RotatedIslands == 0 {
		t.Fatalf("AllowRotate=true rotated 0 islands for orthogonal 4x1 + 1x4 strips")
	}
	if repRot.Coverage <= repNoRot.Coverage {
		t.Fatalf("expected AllowRotate=true coverage (%.4f) > AllowRotate=false coverage (%.4f)", repRot.Coverage, repNoRot.Coverage)
	}

	// Verify tangents were refreshed and remain unit-length and orthogonal to normals.
	m := &builtRot.Drawables[0].Parts[0].Mesh
	if len(m.Tangents) != len(m.Positions) {
		t.Fatalf("Tangents len = %d, want %d", len(m.Tangents), len(m.Positions))
	}
	for i, tan := range m.Tangents {
		n := m.Normals[i]
		dot := float64(tan.X*n.X + tan.Y*n.Y + tan.Z*n.Z)
		if math.Abs(dot) > 1e-4 {
			t.Fatalf("tangent[%d] not orthogonal to normal: dot=%v", i, dot)
		}
		length := math.Sqrt(float64(tan.X*tan.X + tan.Y*tan.Y + tan.Z*tan.Z))
		if math.Abs(length-1.0) > 1e-4 {
			t.Fatalf("tangent[%d] length = %v, want 1", i, length)
		}
	}
}

func TestMeshUVPackGLBDeterminismAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	built := muvpkBuildQuadsScene([]muvpkQuadSpec{
		{x0: 0, y0: 0, z: 0, w: 2, h: 1, u0: 0, v0: 0, uw: 1, vh: 1},
		{x0: 3, y0: 0, z: 0, w: 1, h: 2, u0: 0, v0: 0, uw: 1, vh: 1},
		{x0: 6, y0: 0, z: 0, w: 1, h: 1, u0: 0, v0: 0, uw: 1, vh: 1},
	}, false)

	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	opts := DefaultMeshUVPackOptions()
	opts.Margin = 0.015

	rep1, err := PackMeshUVGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("PackMeshUVGLB #1: %v", err)
	}
	rep2, err := PackMeshUVGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("PackMeshUVGLB #2: %v", err)
	}

	if rep1.IslandCount != 3 || rep1.Triangles != 6 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.Coverage != rep2.Coverage || rep1.RotatedIslands != rep2.RotatedIslands ||
		rep1.UVMin != rep2.UVMin || rep1.UVMax != rep2.UVMax {
		t.Fatalf("non-deterministic reports:\nrep1=%+v\nrep2=%+v", rep1, rep2)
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
		t.Fatalf("GLB outputs are not byte-identical (%d vs %d bytes)", len(b1), len(b2))
	}

	gdoc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(gdoc.Meshes) == 0 || len(gdoc.Meshes[0].Primitives) == 0 {
		t.Fatalf("round-trip GLB has no primitives")
	}
	tc0 := gdoc.Meshes[0].Primitives[0].TexCoords0
	if len(tc0) != 12 {
		t.Fatalf("round-trip TexCoords0 len = %d, want 12", len(tc0))
	}
	for i, uv := range tc0 {
		if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
			t.Fatalf("round-trip uv[%d] = %v outside [0,1]^2", i, uv)
		}
	}
}

func TestMeshUVPackInvalidOptions(t *testing.T) {
	built := muvpkBuildQuadsScene([]muvpkQuadSpec{
		{x0: 0, y0: 0, z: 0, w: 1, h: 1, u0: 0, v0: 0, uw: 1, vh: 1},
	}, false)

	if _, err := PackMeshUVBuilt(nil, DefaultMeshUVPackOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	badOpts := []MeshUVPackOptions{
		{UVChannel: -1, Margin: 0.01},
		{UVChannel: 2, Margin: 0.01},
		{UVChannel: 0, Margin: -0.01},
		{UVChannel: 0, Margin: 0.25},
		{UVChannel: 0, Margin: 0.5},
		{UVChannel: 0, Margin: math.NaN()},
		{UVChannel: 0, Margin: math.Inf(1)},
	}
	for _, opts := range badOpts {
		if _, err := PackMeshUVBuilt(built, opts); err == nil {
			t.Fatalf("expected error for opts %+v", opts)
		}
	}

	if _, err := PackMeshUVGLB("", "out.glb", DefaultMeshUVPackOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := PackMeshUVGLB("in.glb", "", DefaultMeshUVPackOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
