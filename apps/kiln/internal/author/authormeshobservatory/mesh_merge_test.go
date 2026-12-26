package authormeshobservatory

import (
	"bytes"
	"image"
	"image/color"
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

// mmergeTestUnitCube builds a 24-vertex, 12-triangle 1m cube centered at the origin ([-0.5, 0.5]^3).
func mmergeTestUnitCube(name string, mat scenemodel.Material, pos math3d.Vec3, scale math3d.Vec3) *scenemodel.Built {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	const h = float32(0.5)
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}}},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	indices := make([]uint32, 0, 36)
	quadUVs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, quadUVs[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	n := scene3d.NewNode(name)
	n.SetParent(root, false)
	if pos != (math3d.Vec3{}) {
		n.SetPosition(pos)
	}
	if scale != (math3d.Vec3{}) {
		n.SetScale(scale)
	}

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: name,
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   mat,
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func mmergeSolidTex(r, g, b, a uint8) *scenemodel.Texture {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	c := color.NRGBA{R: r, G: g, B: b, A: a}
	for y := range 4 {
		for x := range 4 {
			img.SetNRGBA(x, y, c)
		}
	}
	return &scenemodel.Texture{
		Name:    "solid",
		Image:   img,
		Sampler: render3d.SamplerLinearRepeat(),
		Mipmaps: true,
	}
}

func TestMeshMergeIdenticalMaterials(t *testing.T) {
	matA := scenemodel.Material{
		Name:      "steel_a",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.72, Z: 0.75, W: 1},
		Metallic:  0.85,
		Roughness: 0.3,
	}
	matB := matA
	matB.Name = "steel_b"

	cubeA := mmergeTestUnitCube("cube_a", matA, math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	cubeB := mmergeTestUnitCube("cube_b", matB, math3d.Vec3{X: 2, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 1, Z: 1})

	merged, rep, err := MergeBuiltMeshes([]*scenemodel.Built{cubeA, cubeB}, DefaultMeshMergeOptions())
	if err != nil {
		t.Fatalf("MergeBuiltMeshes: %v", err)
	}
	if rep.Inputs != 2 {
		t.Fatalf("Inputs = %d, want 2", rep.Inputs)
	}
	if rep.MaterialsBefore != 2 || rep.MaterialsAfter != 1 {
		t.Fatalf("materials = %d -> %d, want 2 -> 1", rep.MaterialsBefore, rep.MaterialsAfter)
	}
	if rep.PrimitivesBefore != 2 || rep.PrimitivesAfter != 1 {
		t.Fatalf("primitives = %d -> %d, want 2 -> 1", rep.PrimitivesBefore, rep.PrimitivesAfter)
	}
	if rep.TrianglesTotal != 24 {
		t.Fatalf("TrianglesTotal = %d, want 24", rep.TrianglesTotal)
	}
	if rep.VerticesTotal != 48 {
		t.Fatalf("VerticesTotal = %d, want 48", rep.VerticesTotal)
	}
	if len(merged.Drawables) != 1 || len(merged.Drawables[0].Parts) != 1 {
		t.Fatalf("merged drawables/parts = %d/%d, want 1/1", len(merged.Drawables), len(merged.Drawables[0].Parts))
	}
	if rep.Bounds == nil {
		t.Fatal("Bounds is nil")
	}
	// cubeA spans [-0.5, 0.5], cubeB spans [1.5, 2.5] -> combined X is [-0.5, 2.5] (width 3.0).
	if math.Abs(rep.Bounds.Size[0]-3.0) > 1e-4 {
		t.Fatalf("Bounds.Size.X = %v, want 3.0", rep.Bounds.Size[0])
	}
}

func TestMeshMergeDistinctMaterials(t *testing.T) {
	matRed := scenemodel.Material{
		Name:      "red",
		BaseColor: math3d.Vec4{X: 0.9, Y: 0.1, Z: 0.1, W: 1},
		Roughness: 0.5,
	}
	matBlue := scenemodel.Material{
		Name:      "blue",
		BaseColor: math3d.Vec4{X: 0.1, Y: 0.2, Z: 0.9, W: 1},
		Roughness: 0.5,
	}

	cubeA := mmergeTestUnitCube("cube_a", matRed, math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	cubeB := mmergeTestUnitCube("cube_b", matBlue, math3d.Vec3{X: 2, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 1, Z: 1})

	_, rep, err := MergeBuiltMeshes([]*scenemodel.Built{cubeA, cubeB}, DefaultMeshMergeOptions())
	if err != nil {
		t.Fatalf("MergeBuiltMeshes: %v", err)
	}
	if rep.MaterialsBefore != 2 || rep.MaterialsAfter != 2 {
		t.Fatalf("materials = %d -> %d, want 2 -> 2", rep.MaterialsBefore, rep.MaterialsAfter)
	}
	if rep.PrimitivesBefore != 2 || rep.PrimitivesAfter != 2 {
		t.Fatalf("primitives = %d -> %d, want 2 -> 2", rep.PrimitivesBefore, rep.PrimitivesAfter)
	}
	if rep.TrianglesTotal != 24 {
		t.Fatalf("TrianglesTotal = %d, want 24", rep.TrianglesTotal)
	}
}

func TestMeshMergeTextureDedup(t *testing.T) {
	matA := scenemodel.Material{
		Name:             "tex_a",
		BaseColor:        math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:        0.5,
		BaseColorTexture: mmergeSolidTex(200, 100, 50, 255),
	}
	matB := scenemodel.Material{
		Name:             "tex_b",
		BaseColor:        math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:        0.5,
		BaseColorTexture: mmergeSolidTex(200, 100, 50, 255), // identical bytes, distinct pointer
	}
	matC := scenemodel.Material{
		Name:             "tex_c",
		BaseColor:        math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:        0.5,
		BaseColorTexture: mmergeSolidTex(50, 100, 200, 255), // different bytes
	}

	cA := mmergeTestUnitCube("a", matA, math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	cB := mmergeTestUnitCube("b", matB, math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	cC := mmergeTestUnitCube("c", matC, math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1})

	_, rep, err := MergeBuiltMeshes([]*scenemodel.Built{cA, cB, cC}, DefaultMeshMergeOptions())
	if err != nil {
		t.Fatalf("MergeBuiltMeshes: %v", err)
	}
	if rep.MaterialsBefore != 3 || rep.MaterialsAfter != 2 {
		t.Fatalf("materials = %d -> %d, want 3 -> 2", rep.MaterialsBefore, rep.MaterialsAfter)
	}
	if rep.PrimitivesBefore != 3 || rep.PrimitivesAfter != 2 {
		t.Fatalf("primitives = %d -> %d, want 3 -> 2", rep.PrimitivesBefore, rep.PrimitivesAfter)
	}
}

// Finishes of one paint that differ only in an extension's setting or map stay materials of their own, and one that spells out an extension's defaults joins the plain paint.
func TestMeshMergeKeepsFinishesApart(t *testing.T) {
	white := math3d.Vec3{X: 1, Y: 1, Z: 1}
	var cubes []*scenemodel.Built
	for _, change := range []func(*scenemodel.Material){
		func(*scenemodel.Material) {},
		func(m *scenemodel.Material) {
			m.Iridescence = scenemodel.MaterialIridescence{Factor: 1, IOR: 1.3, ThicknessMinimum: 100, ThicknessMaximum: 400}
		},
		func(m *scenemodel.Material) { m.ClearcoatTexture = mmergeSolidTex(90, 0, 0, 255) },
		func(m *scenemodel.Material) {
			m.Specular = scenemodel.MaterialSpecular{Enabled: true, Factor: 0.2, Color: white}
		},
		func(m *scenemodel.Material) {
			m.Specular = scenemodel.MaterialSpecular{Enabled: true, Factor: 1, Color: white}
		},
	} {
		m := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.7, Y: 0.1, Z: 0.1, W: 1}, Roughness: 0.4, Clearcoat: 1}
		change(&m)
		cubes = append(cubes, mmergeTestUnitCube("paint", m, math3d.Vec3{}, white))
	}
	_, rep, err := MergeBuiltMeshes(cubes, DefaultMeshMergeOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.MaterialsBefore != 5 || rep.MaterialsAfter != 4 {
		t.Errorf("materials = %d -> %d, want 5 -> 4", rep.MaterialsBefore, rep.MaterialsAfter)
	}
}

func TestMeshMergeLayoutRow(t *testing.T) {
	matA := scenemodel.Material{Name: "a", BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.2, W: 1}, Roughness: 0.5}
	matB := scenemodel.Material{Name: "b", BaseColor: math3d.Vec4{X: 0.2, Y: 0.8, Z: 0.2, W: 1}, Roughness: 0.5}

	cubeA := mmergeTestUnitCube("cube_a", matA, math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	cubeB := mmergeTestUnitCube("cube_b", matB, math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1})

	opts := DefaultMeshMergeOptions()
	opts.Layout = MeshMergeLayoutRow
	opts.Spacing = 1.0
	opts.HasSpacing = true

	merged, rep, err := MergeBuiltMeshes([]*scenemodel.Built{cubeA, cubeB}, opts)
	if err != nil {
		t.Fatalf("MergeBuiltMeshes(row): %v", err)
	}
	if rep.Bounds == nil {
		t.Fatal("Bounds is nil")
	}
	if math.Abs(rep.Bounds.Size[0]-3.0) > 1e-4 {
		t.Fatalf("row totalWidth = %v, want 3.0", rep.Bounds.Size[0])
	}
	if math.Abs(rep.Bounds.Min[1]) > 1e-4 || math.Abs(rep.Bounds.Max[1]-1.0) > 1e-4 {
		t.Fatalf("row Y bounds = [%v, %v], want [0, 1]", rep.Bounds.Min[1], rep.Bounds.Max[1])
	}

	// Verify the two parts are non-overlapping with an exact 1.0m gap along X.
	parts := merged.Drawables[0].Parts
	if len(parts) != 2 {
		t.Fatalf("parts = %d, want 2", len(parts))
	}
	b0 := parts[0].Mesh.Bounds()
	b1 := parts[1].Mesh.Bounds()
	gap := float64(b1.Min.X - b0.Max.X)
	if math.Abs(gap-1.0) > 1e-4 {
		t.Fatalf("X gap between cubes = %v, want 1.0 (b0.Max.X=%v, b1.Min.X=%v)", gap, b0.Max.X, b1.Min.X)
	}
}

func TestMeshMergeLayoutGrid(t *testing.T) {
	inputs := make([]*scenemodel.Built, 4)
	for i := range 4 {
		mat := scenemodel.Material{
			Name:      "m",
			BaseColor: math3d.Vec4{X: float32(i+1) * 0.2, Y: 0.5, Z: 0.5, W: 1},
			Roughness: 0.5,
		}
		inputs[i] = mmergeTestUnitCube("c", mat, math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	}

	opts := DefaultMeshMergeOptions()
	opts.Layout = MeshMergeLayoutGrid
	opts.Spacing = 0.5
	opts.HasSpacing = true

	merged, rep, err := MergeBuiltMeshes(inputs, opts)
	if err != nil {
		t.Fatalf("MergeBuiltMeshes(grid): %v", err)
	}
	if rep.Bounds == nil {
		t.Fatal("Bounds is nil")
	}
	// 2x2 grid of 1m cubes with 0.5m spacing -> 2.5m x 2.5m footprint, grounded at y=0.
	if math.Abs(rep.Bounds.Size[0]-2.5) > 1e-4 || math.Abs(rep.Bounds.Size[2]-2.5) > 1e-4 {
		t.Fatalf("grid XZ size = (%v, %v), want (2.5, 2.5)", rep.Bounds.Size[0], rep.Bounds.Size[2])
	}
	if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("grid minY = %v, want 0", rep.Bounds.Min[1])
	}

	parts := merged.Drawables[0].Parts
	if len(parts) != 4 {
		t.Fatalf("parts = %d, want 4", len(parts))
	}
	// Verify pairwise non-overlap on XZ.
	for i := range parts {
		bi := parts[i].Mesh.Bounds()
		for j := i + 1; j < len(parts); j++ {
			bj := parts[j].Mesh.Bounds()
			overlapX := bi.Min.X < bj.Max.X-1e-4 && bj.Min.X < bi.Max.X-1e-4
			overlapZ := bi.Min.Z < bj.Max.Z-1e-4 && bj.Min.Z < bi.Max.Z-1e-4
			if overlapX && overlapZ {
				t.Fatalf("grid cubes %d and %d overlap on XZ: %v vs %v", i, j, bi, bj)
			}
		}
	}
}

func TestMeshMergeGroundAndCenter(t *testing.T) {
	mat := scenemodel.Material{Name: "m", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.5}
	cubeA := mmergeTestUnitCube("a", mat, math3d.Vec3{X: 4, Y: 3, Z: 6}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	cubeB := mmergeTestUnitCube("b", mat, math3d.Vec3{X: 6, Y: 3, Z: 6}, math3d.Vec3{X: 1, Y: 1, Z: 1})

	opts := DefaultMeshMergeOptions()
	opts.Ground = true
	opts.Center = true

	_, rep, err := MergeBuiltMeshes([]*scenemodel.Built{cubeA, cubeB}, opts)
	if err != nil {
		t.Fatalf("MergeBuiltMeshes(ground+center): %v", err)
	}
	if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("minY = %v, want 0", rep.Bounds.Min[1])
	}
	if math.Abs(rep.Bounds.Center[0]) > 1e-4 || math.Abs(rep.Bounds.Center[2]) > 1e-4 {
		t.Fatalf("center XZ = (%v, %v), want (0, 0)", rep.Bounds.Center[0], rep.Bounds.Center[2])
	}
}

func TestMeshMergeRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	mat := scenemodel.Material{
		Name:      "shared_mat",
		BaseColor: math3d.Vec4{X: 0.6, Y: 0.4, Z: 0.2, W: 1},
		Metallic:  0.2,
		Roughness: 0.7,
	}
	cubeA := mmergeTestUnitCube("cube_a", mat, math3d.Vec3{X: -1, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	cubeB := mmergeTestUnitCube("cube_b", mat, math3d.Vec3{X: 1, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 1, Z: 1})

	pathA := filepath.Join(dir, "a.glb")
	pathB := filepath.Join(dir, "b.glb")
	rawA, _, err := sceneexportglb.ExportGLB(cubeA, nil)
	if err != nil {
		t.Fatalf("ExportGLB(a): %v", err)
	}
	rawB, _, err := sceneexportglb.ExportGLB(cubeB, nil)
	if err != nil {
		t.Fatalf("ExportGLB(b): %v", err)
	}
	if err := os.WriteFile(pathA, rawA, 0o644); err != nil {
		t.Fatalf("write a.glb: %v", err)
	}
	if err := os.WriteFile(pathB, rawB, 0o644); err != nil {
		t.Fatalf("write b.glb: %v", err)
	}

	opts := DefaultMeshMergeOptions()
	glb1, rep1, err := MergeGLBFiles([]string{pathA, pathB}, opts)
	if err != nil {
		t.Fatalf("MergeGLBFiles run 1: %v", err)
	}
	glb2, rep2, err := MergeGLBFiles([]string{pathA, pathB}, opts)
	if err != nil {
		t.Fatalf("MergeGLBFiles run 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
	if rep1.PrimitivesAfter != 1 || rep1.MaterialsAfter != 1 || rep1.TrianglesTotal != 24 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep2.TrianglesTotal != rep1.TrianglesTotal {
		t.Fatalf("report mismatch between runs: %+v vs %+v", rep1, rep2)
	}

	// Verify GLB round-trips cleanly through gltf.Load.
	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load merged GLB: %v", err)
	}
	if len(doc.Materials) != 1 {
		t.Fatalf("loaded glTF materials = %d, want 1", len(doc.Materials))
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("loaded glTF meshes/primitives = %d/%d, want 1/1", len(doc.Meshes), len(doc.Meshes[0].Primitives))
	}
}
