package authormeshobservatory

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

func mnrmBuildSinglePart(m render3d.Mesh, skin *scenemodel.PartSkin) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	root.AddChild(node)
	part := scenemodel.Part{
		Mesh:       m,
		MeshID:     0,
		MaterialID: 0,
		Material: scenemodel.Material{
			Name:      "mat",
			BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
			Roughness: 0.5,
		},
		Skin: skin,
	}
	var dSkin *scenemodel.Skin
	var bSkins []*scenemodel.Skin
	if skin != nil {
		joint := scene3d.NewNode("joint0")
		root.AddChild(joint)
		dSkin = &scenemodel.Skin{
			Joints:      []*scene3d.Node{joint},
			InverseBind: []math3d.Mat4{math3d.Mat4Identity()},
		}
		bSkins = []*scenemodel.Skin{dSkin}
	}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "mesh",
				Parts:  []scenemodel.Part{part},
				Skin:   dSkin,
			},
		},
		Skins:     bSkins,
		Meshes:    1,
		Materials: 1,
	}
}

func mnrmAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %g, want %g (tol=%g)", label, got, want, tol)
	}
}

func TestMeshNormalizeDropDegenerates(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 2, Y: 0, Z: 0}, // collinear with 0 and 1
		},
		Indices: []uint32{
			0, 1, 2, // valid (area = 0.5)
			0, 1, 1, // repeated index
			0, 1, 3, // collinear (area = 0)
			0, 2, 1, // valid (area = 0.5)
		},
	}
	b := mnrmBuildSinglePart(m, nil)

	rep, err := NormalizeMeshBuilt(b, DefaultMeshNormalizeOptions())
	if err != nil {
		t.Fatalf("NormalizeMeshBuilt: %v", err)
	}
	if rep.PrimitivesProcessed != 1 || rep.TrianglesBefore != 4 || rep.TrianglesAfter != 2 || rep.DegeneratesRemoved != 2 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	gotIdx := b.Drawables[0].Parts[0].Mesh.Indices
	wantIdx := []uint32{0, 1, 2, 0, 2, 1}
	if len(gotIdx) != len(wantIdx) {
		t.Fatalf("indices len = %d, want %d (%v)", len(gotIdx), len(wantIdx), gotIdx)
	}
	for i := range wantIdx {
		if gotIdx[i] != wantIdx[i] {
			t.Fatalf("indices[%d] = %d, want %d", i, gotIdx[i], wantIdx[i])
		}
	}
}

func TestMeshNormalizeFixNormalsAndNaNs(t *testing.T) {
	nan32 := float32(math.NaN())
	inf32 := float32(math.Inf(1))

	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: nan32, Y: inf32, Z: 0}, // isolated vertex with NaN/Inf
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 5},     // non-unit -> (0, 0, 1)
			{X: 0, Y: 0, Z: 0},     // zero -> face normal (0, 0, 1)
			{X: nan32, Y: 1, Z: 0}, // NaN -> face normal (0, 0, 1)
			{X: 0, Y: 1, Z: 0},     // already unit
		},
		Indices: []uint32{0, 1, 2},
	}
	b := mnrmBuildSinglePart(m, nil)

	rep, err := NormalizeMeshBuilt(b, DefaultMeshNormalizeOptions())
	if err != nil {
		t.Fatalf("NormalizeMeshBuilt: %v", err)
	}
	if rep.NaNsFixed != 3 {
		t.Fatalf("NaNsFixed = %d, want 3", rep.NaNsFixed)
	}
	if rep.NormalsFixed != 3 {
		t.Fatalf("NormalsFixed = %d, want 3", rep.NormalsFixed)
	}

	gotPos := b.Drawables[0].Parts[0].Mesh.Positions[3]
	if gotPos != (math3d.Vec3{X: 0, Y: 0, Z: 0}) {
		t.Fatalf("fixed pos[3] = %+v, want (0,0,0)", gotPos)
	}

	norms := b.Drawables[0].Parts[0].Mesh.Normals
	for i := range 3 {
		mnrmAssertNear(t, "normal.X", float64(norms[i].X), 0, 1e-6)
		mnrmAssertNear(t, "normal.Y", float64(norms[i].Y), 0, 1e-6)
		mnrmAssertNear(t, "normal.Z", float64(norms[i].Z), 1, 1e-6)
	}
	mnrmAssertNear(t, "normal[3].Y", float64(norms[3].Y), 1, 1e-6)
}

func TestMeshNormalizeFixTangents(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 1, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		Tangents: []math3d.Vec4{
			{X: 2, Y: 0, Z: 2, W: 0.25},  // non-unit, non-orthogonal, bad w -> (1,0,0,+1)
			{X: 0, Y: 3, Z: -1, W: -5.0}, // non-unit, non-orthogonal, bad w -> (0,1,0,-1)
			{X: 0, Y: 0, Z: 1, W: 0},     // parallel to normal -> fallback orthogonal, w=+1
			{X: 1, Y: 0, Z: 0, W: 1},     // already orthonormal
		},
		Indices: []uint32{0, 1, 2, 1, 3, 2},
	}
	b := mnrmBuildSinglePart(m, nil)

	rep, err := NormalizeMeshBuilt(b, DefaultMeshNormalizeOptions())
	if err != nil {
		t.Fatalf("NormalizeMeshBuilt: %v", err)
	}
	if rep.TangentsFixed != 3 {
		t.Fatalf("TangentsFixed = %d, want 3", rep.TangentsFixed)
	}

	tans := b.Drawables[0].Parts[0].Mesh.Tangents
	// Vertex 0: (1, 0, 0, +1)
	mnrmAssertNear(t, "t[0].X", float64(tans[0].X), 1, 1e-6)
	mnrmAssertNear(t, "t[0].Y", float64(tans[0].Y), 0, 1e-6)
	mnrmAssertNear(t, "t[0].Z", float64(tans[0].Z), 0, 1e-6)
	mnrmAssertNear(t, "t[0].W", float64(tans[0].W), 1, 1e-6)

	// Vertex 1: (0, 1, 0, -1)
	mnrmAssertNear(t, "t[1].X", float64(tans[1].X), 0, 1e-6)
	mnrmAssertNear(t, "t[1].Y", float64(tans[1].Y), 1, 1e-6)
	mnrmAssertNear(t, "t[1].Z", float64(tans[1].Z), 0, 1e-6)
	mnrmAssertNear(t, "t[1].W", float64(tans[1].W), -1, 1e-6)

	// Vertex 2: unit length, orthogonal to (0,0,1), w=+1
	t2 := [3]float64{float64(tans[2].X), float64(tans[2].Y), float64(tans[2].Z)}
	mnrmAssertNear(t, "len(t[2])", mnrmLen3(t2), 1, 1e-6)
	mnrmAssertNear(t, "dot(n, t[2])", t2[2], 0, 1e-6)
	mnrmAssertNear(t, "t[2].W", float64(tans[2].W), 1, 1e-6)
}

func TestMeshNormalizeWeights(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 1, Y: 1, Z: 0},
		},
		Indices: []uint32{0, 1, 2, 1, 3, 2},
	}
	skin := &scenemodel.PartSkin{
		Joints: [][4]uint16{{0, 0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 0}},
		Weights: []math3d.Vec4{
			{X: 2, Y: 2, Z: 0, W: 0},        // sum=4 -> (0.5, 0.5, 0, 0)
			{X: 0, Y: 0, Z: 0, W: 0},        // sum=0 -> fallback (1, 0, 0, 0)
			{X: -0.5, Y: 0.5, Z: 0.5, W: 0}, // negative clamped -> (0, 0.5, 0.5, 0)
			{X: 0.25, Y: 0.75, Z: 0, W: 0},  // already normalized
		},
	}
	b := mnrmBuildSinglePart(m, skin)

	rep, err := NormalizeMeshBuilt(b, DefaultMeshNormalizeOptions())
	if err != nil {
		t.Fatalf("NormalizeMeshBuilt: %v", err)
	}
	if rep.WeightsNormalized != 3 {
		t.Fatalf("WeightsNormalized = %d, want 3", rep.WeightsNormalized)
	}

	ws := b.Drawables[0].Parts[0].Skin.Weights
	mnrmAssertNear(t, "w[0].X", float64(ws[0].X), 0.5, 1e-6)
	mnrmAssertNear(t, "w[0].Y", float64(ws[0].Y), 0.5, 1e-6)
	mnrmAssertNear(t, "w[1].X", float64(ws[1].X), 1.0, 1e-6)
	mnrmAssertNear(t, "w[1].Y", float64(ws[1].Y), 0.0, 1e-6)
	mnrmAssertNear(t, "w[2].X", float64(ws[2].X), 0.0, 1e-6)
	mnrmAssertNear(t, "w[2].Y", float64(ws[2].Y), 0.5, 1e-6)
	mnrmAssertNear(t, "w[2].Z", float64(ws[2].Z), 0.5, 1e-6)
	for i, w := range ws {
		sum := float64(w.X + w.Y + w.Z + w.W)
		mnrmAssertNear(t, "weight sum", sum, 1.0, 1e-5)
		if w.X < 0 || w.Y < 0 || w.Z < 0 || w.W < 0 {
			t.Fatalf("negative weight at %d: %+v", i, w)
		}
	}
}

func TestMeshNormalizeClampUVs(t *testing.T) {
	makeBuilt := func() *scenemodel.Built {
		m := render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0},
				{X: 1, Y: 0, Z: 0},
				{X: 0, Y: 1, Z: 0},
			},
			UVs: []math3d.Vec2{
				{X: -0.25, Y: 1.5},
				{X: 0.5, Y: 0.5},
				{X: 2.0, Y: -1.0},
			},
			Indices: []uint32{0, 1, 2},
		}
		return mnrmBuildSinglePart(m, nil)
	}

	// Default ClampUVs is false: UVs remain untouched.
	bNoClamp := makeBuilt()
	rep0, err := NormalizeMeshBuilt(bNoClamp, DefaultMeshNormalizeOptions())
	if err != nil {
		t.Fatalf("NormalizeMeshBuilt default: %v", err)
	}
	if rep0.UVsClamped != 0 {
		t.Fatalf("UVsClamped = %d, want 0", rep0.UVsClamped)
	}
	if bNoClamp.Drawables[0].Parts[0].Mesh.UVs[0].X != -0.25 {
		t.Fatalf("UV modified when ClampUVs=false")
	}

	// ClampUVs = true: out-of-range UVs are clamped to [0, 1].
	opts := DefaultMeshNormalizeOptions()
	opts.ClampUVs = true
	bClamp := makeBuilt()
	rep1, err := NormalizeMeshBuilt(bClamp, opts)
	if err != nil {
		t.Fatalf("NormalizeMeshBuilt clamp: %v", err)
	}
	if rep1.UVsClamped != 2 {
		t.Fatalf("UVsClamped = %d, want 2", rep1.UVsClamped)
	}
	uvs := bClamp.Drawables[0].Parts[0].Mesh.UVs
	if uvs[0] != (math3d.Vec2{X: 0, Y: 1}) || uvs[1] != (math3d.Vec2{X: 0.5, Y: 0.5}) || uvs[2] != (math3d.Vec2{X: 1, Y: 0}) {
		t.Fatalf("unexpected clamped UVs: %+v", uvs)
	}
}

func TestMeshNormalizeGLBDeterminismAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "dirty.glb")
	outA := filepath.Join(dir, "clean_a.glb")
	outB := filepath.Join(dir, "clean_b.glb")

	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 2, Y: 0, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		Tangents: []math3d.Vec4{
			{X: 2, Y: 0, Z: 1, W: 1},  // non-orthogonal to (0,0,1)
			{X: 0, Y: 2, Z: 1, W: -1}, // non-orthogonal to (0,0,1)
			{X: 1, Y: 0, Z: 0, W: 1},
			{X: 1, Y: 0, Z: 0, W: 1},
		},
		UVs: []math3d.Vec2{
			{X: -0.5, Y: 0},
			{X: 1.5, Y: 0},
			{X: 0, Y: 1},
			{X: 0.5, Y: 0.5},
		},
		Indices: []uint32{
			0, 1, 2, // valid
			0, 1, 1, // degenerate repeated index
			0, 1, 3, // degenerate zero area
		},
	}
	built := mnrmBuildSinglePart(m, nil)
	raw, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, raw, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshNormalizeOptions()
	opts.ClampUVs = true

	repA, err := NormalizeMeshGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("NormalizeMeshGLB A: %v", err)
	}
	repB, err := NormalizeMeshGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("NormalizeMeshGLB B: %v", err)
	}

	if repA.TrianglesBefore != 3 || repA.TrianglesAfter != 1 || repA.DegeneratesRemoved != 2 {
		t.Fatalf("unexpected triangle counts: %+v", repA)
	}
	if repA.TangentsFixed != 2 || repA.UVsClamped != 2 {
		t.Fatalf("unexpected fix counts: %+v", repA)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("NormalizeMeshGLB is not deterministic across runs")
	}
	if repA.DegeneratesRemoved != repB.DegeneratesRemoved || repA.NormalsFixed != repB.NormalsFixed {
		t.Fatalf("reports differ across deterministic runs: %+v vs %+v", repA, repB)
	}

	gdoc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected glb mesh/primitive count")
	}
	prim := gdoc.Meshes[0].Primitives[0]
	if len(prim.Indices) != 3 {
		t.Fatalf("output indices = %d, want 3", len(prim.Indices))
	}
	for i, uv := range prim.TexCoords0 {
		if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
			t.Fatalf("output uv[%d] out of [0,1]: %+v", i, uv)
		}
	}
}

func TestMeshNormalizeInvalidOptions(t *testing.T) {
	if _, err := NormalizeMeshBuilt(nil, DefaultMeshNormalizeOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	b := mnrmBuildSinglePart(render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		Indices:   []uint32{0, 1, 2},
	}, nil)

	for _, badEps := range []float64{-1e-6, math.NaN(), math.Inf(1)} {
		opts := DefaultMeshNormalizeOptions()
		opts.AreaEps = badEps
		if _, err := NormalizeMeshBuilt(b, opts); err == nil {
			t.Fatalf("expected error for AreaEps=%v", badEps)
		}
	}

	if _, err := NormalizeMeshGLB("", "out.glb", DefaultMeshNormalizeOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := NormalizeMeshGLB("in.glb", "", DefaultMeshNormalizeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
