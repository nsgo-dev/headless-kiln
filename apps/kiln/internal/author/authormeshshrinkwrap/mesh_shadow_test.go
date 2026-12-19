package authormeshshrinkwrap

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
	"github.com/nsgo-dev/nsgo/core"
)

// mshdwHardEdgedMultiSubmeshCube builds a 2x2x2 cube split across 2 submeshes
// (24 hard-edged vertices, 12 triangles) with UVs, UV2s, tangents, and vertex colors.
func mshdwHardEdgedMultiSubmeshCube() *scenemodel.Built {
	type faceSpec struct {
		verts  [4]math3d.Vec3
		normal math3d.Vec3
	}
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []faceSpec{
		{ // +Z
			verts:  [4]math3d.Vec3{v3(-1, -1, 1), v3(1, -1, 1), v3(1, 1, 1), v3(-1, 1, 1)},
			normal: v3(0, 0, 1),
		},
		{ // -Z
			verts:  [4]math3d.Vec3{v3(1, -1, -1), v3(-1, -1, -1), v3(-1, 1, -1), v3(1, 1, -1)},
			normal: v3(0, 0, -1),
		},
		{ // +X
			verts:  [4]math3d.Vec3{v3(1, -1, 1), v3(1, -1, -1), v3(1, 1, -1), v3(1, 1, 1)},
			normal: v3(1, 0, 0),
		},
		{ // -X
			verts:  [4]math3d.Vec3{v3(-1, -1, -1), v3(-1, -1, 1), v3(-1, 1, 1), v3(-1, 1, -1)},
			normal: v3(-1, 0, 0),
		},
		{ // +Y
			verts:  [4]math3d.Vec3{v3(-1, 1, 1), v3(1, 1, 1), v3(1, 1, -1), v3(-1, 1, -1)},
			normal: v3(0, 1, 0),
		},
		{ // -Y
			verts:  [4]math3d.Vec3{v3(-1, -1, -1), v3(1, -1, -1), v3(1, -1, 1), v3(-1, -1, 1)},
			normal: v3(0, -1, 0),
		},
	}

	buildPart := func(subset []faceSpec, matName string, matID uint32) scenemodel.Part {
		var pos, nrm []math3d.Vec3
		var uvs, uv2s []math3d.Vec2
		var tangs []math3d.Vec4
		var cols []core.Color
		var idx []uint32
		for _, f := range subset {
			base := uint32(len(pos))
			for k := range 4 {
				pos = append(pos, f.verts[k])
				nrm = append(nrm, f.normal)
				uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
				uv2s = append(uv2s, math3d.Vec2{X: 0.5, Y: 0.5})
				tangs = append(tangs, math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1})
				cols = append(cols, 0xffffffff)
			}
			idx = append(idx, base, base+1, base+2, base, base+2, base+3)
		}
		return scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: pos,
				Normals:   nrm,
				UVs:       uvs,
				UV2s:      uv2s,
				Tangents:  tangs,
				Colors:    cols,
				Indices:   idx,
			},
			MeshID:     matID,
			MaterialID: matID,
			Material:   scenemodel.Material{Name: matName, Roughness: 0.4, Metallic: 0.8},
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cube",
			Parts: []scenemodel.Part{
				buildPart(faces[:3], "mat_a", 0),
				buildPart(faces[3:], "mat_b", 1),
			},
		}},
		Meshes:    2,
		Materials: 2,
	}
}

// mshdwTestUVSphere builds a UV sphere with rings*segs*2 triangles.
func mshdwTestUVSphere(radius float64, rings, segs int) *scenemodel.Built {
	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			pos = append(pos, math3d.Vec3{
				X: float32(radius * nx),
				Y: float32(radius * ny),
				Z: float32(radius * nz),
			})
			nrm = append(nrm, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := uint32(r)*stride + uint32(s)
			b := a + 1
			c := a + stride
			d := c + 1
			if r > 0 {
				idx = append(idx, a, b, c)
			}
			if r < rings-1 {
				idx = append(idx, b, d, c)
			}
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("sphere")
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sphere": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sphere",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: pos,
					Normals:   nrm,
					UVs:       uvs,
					Indices:   idx,
				},
				MeshID:     0,
				MaterialID: 0,
				Material:   scenemodel.Material{Name: "chrome"},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func mshdwMeshBounds(pos []math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	bMin := pos[0]
	bMax := pos[0]
	for _, p := range pos[1:] {
		if p.X < bMin.X {
			bMin.X = p.X
		}
		if p.Y < bMin.Y {
			bMin.Y = p.Y
		}
		if p.Z < bMin.Z {
			bMin.Z = p.Z
		}
		if p.X > bMax.X {
			bMax.X = p.X
		}
		if p.Y > bMax.Y {
			bMax.Y = p.Y
		}
		if p.Z > bMax.Z {
			bMax.Z = p.Z
		}
	}
	return bMin, bMax
}

func TestMeshShadowHardEdgedCubeWeldsAndStrips(t *testing.T) {
	built := mshdwHardEdgedMultiSubmeshCube()
	opts := DefaultMeshShadowOptions()
	opts.Ratio = 1.0

	rep, err := BuildMeshShadowBuilt(built, opts)
	if err != nil {
		t.Fatalf("BuildMeshShadowBuilt failed: %v", err)
	}
	if rep.InputSubmeshes != 2 || rep.OutputSubmeshes != 1 {
		t.Fatalf("submeshes = %d->%d, want 2->1", rep.InputSubmeshes, rep.OutputSubmeshes)
	}
	if rep.InputVertices != 24 || rep.OutputVertices != 8 {
		t.Fatalf("vertices = %d->%d, want 24->8", rep.InputVertices, rep.OutputVertices)
	}
	if rep.InputTriangles != 12 || rep.OutputTriangles != 12 {
		t.Fatalf("triangles = %d->%d, want 12->12", rep.InputTriangles, rep.OutputTriangles)
	}
	if rep.VertexReductionPct <= 60.0 {
		t.Fatalf("VertexReductionPct = %.2f%%, want > 60%%", rep.VertexReductionPct)
	}

	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 1 {
		t.Fatalf("expected 1 drawable and 1 part, got %d drawables", len(built.Drawables))
	}
	part := built.Drawables[0].Parts[0]
	if part.Material.Name != "shadow_proxy" {
		t.Fatalf("material name = %q, want shadow_proxy", part.Material.Name)
	}
	if len(part.Mesh.UVs) != 0 || len(part.Mesh.UV2s) != 0 || len(part.Mesh.Tangents) != 0 || len(part.Mesh.Colors) != 0 {
		t.Fatalf("expected all shading attributes stripped, got uvs=%d uv2s=%d tangents=%d colors=%d",
			len(part.Mesh.UVs), len(part.Mesh.UV2s), len(part.Mesh.Tangents), len(part.Mesh.Colors))
	}
	if len(part.Mesh.Normals) != 8 {
		t.Fatalf("expected 8 smooth normals, got %d", len(part.Mesh.Normals))
	}
}

func TestMeshShadowDecimateSphereAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	outPath := filepath.Join(dir, "sphere-shadow.glb")

	built := mshdwTestUVSphere(1.0, 12, 24)
	inGLB, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export input sphere: %v", err)
	}
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatalf("write input sphere: %v", err)
	}

	opts := DefaultMeshShadowOptions()
	opts.Ratio = 0.3

	rep, err := BuildMeshShadowGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("BuildMeshShadowGLB failed: %v", err)
	}
	if rep.OutputSubmeshes != 1 {
		t.Fatalf("OutputSubmeshes = %d, want 1", rep.OutputSubmeshes)
	}
	if rep.OutputTriangles >= rep.InputTriangles {
		t.Fatalf("expected decimation: OutputTriangles (%d) >= InputTriangles (%d)", rep.OutputTriangles, rep.InputTriangles)
	}
	if rep.TriangleReductionPct <= 50.0 {
		t.Fatalf("expected > 50%% triangle reduction for ratio=0.3, got %.2f%%", rep.TriangleReductionPct)
	}
	if rep.InputBytes <= 0 || rep.OutputBytes <= 0 {
		t.Fatalf("expected positive byte counts, got in=%d out=%d", rep.InputBytes, rep.OutputBytes)
	}

	outData, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(outData, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(g.Meshes) != 1 || len(g.Meshes[0].Primitives) != 1 {
		t.Fatalf("expected 1 mesh and 1 primitive in GLB, got meshes=%d", len(g.Meshes))
	}
	if len(g.Materials) != 1 || g.Materials[0].Name != "shadow_proxy" {
		t.Fatalf("expected 1 shadow_proxy material in GLB, got %d", len(g.Materials))
	}
}

func TestMeshShadowBiasShrinksInward(t *testing.T) {
	base := mshdwHardEdgedMultiSubmeshCube()
	opts0 := DefaultMeshShadowOptions()
	opts0.Ratio = 1.0
	opts0.Bias = 0.0
	if _, err := BuildMeshShadowBuilt(base, opts0); err != nil {
		t.Fatalf("base build failed: %v", err)
	}
	baseMin, baseMax := mshdwMeshBounds(base.Drawables[0].Parts[0].Mesh.Positions)

	biased := mshdwHardEdgedMultiSubmeshCube()
	optsB := DefaultMeshShadowOptions()
	optsB.Ratio = 1.0
	optsB.Bias = 0.05
	rep, err := BuildMeshShadowBuilt(biased, optsB)
	if err != nil {
		t.Fatalf("biased build failed: %v", err)
	}
	if math.Abs(rep.Bias-0.05) > 1e-9 {
		t.Fatalf("rep.Bias = %v, want 0.05", rep.Bias)
	}
	bMin, bMax := mshdwMeshBounds(biased.Drawables[0].Parts[0].Mesh.Positions)

	if !(bMin.X > baseMin.X && bMin.Y > baseMin.Y && bMin.Z > baseMin.Z &&
		bMax.X < baseMax.X && bMax.Y < baseMax.Y && bMax.Z < baseMax.Z) {
		t.Fatalf("expected positive bias to shrink bounds inward: base=[%v..%v] biased=[%v..%v]",
			baseMin, baseMax, bMin, bMax)
	}
}

func TestMeshShadowMinPartTrisDropsTinyDetail(t *testing.T) {
	built := mshdwHardEdgedMultiSubmeshCube()
	// Add a tiny 2-triangle bolt/plate floating next to the cube.
	boltPart := scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 5.0, Y: 0.0, Z: 0.0},
				{X: 5.1, Y: 0.0, Z: 0.0},
				{X: 5.1, Y: 0.1, Z: 0.0},
				{X: 5.0, Y: 0.1, Z: 0.0},
			},
			Indices: []uint32{0, 1, 2, 0, 2, 3},
		},
		MeshID:     2,
		MaterialID: 2,
		Material:   scenemodel.Material{Name: "bolt"},
	}
	built.Drawables[0].Parts = append(built.Drawables[0].Parts, boltPart)
	built.Meshes = 3
	built.Materials = 3

	opts := DefaultMeshShadowOptions()
	opts.Ratio = 1.0
	opts.MinPartTris = 4

	rep, err := BuildMeshShadowBuilt(built, opts)
	if err != nil {
		t.Fatalf("BuildMeshShadowBuilt failed: %v", err)
	}
	if rep.DroppedParts != 1 {
		t.Fatalf("DroppedParts = %d, want 1", rep.DroppedParts)
	}
	if rep.InputTriangles != 14 || rep.OutputTriangles != 12 {
		t.Fatalf("triangles = %d->%d, want 14->12", rep.InputTriangles, rep.OutputTriangles)
	}
	if rep.OutputVertices != 8 {
		t.Fatalf("OutputVertices = %d, want 8", rep.OutputVertices)
	}
}

func TestMeshShadowDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	out1 := filepath.Join(dir, "shadow1.glb")
	out2 := filepath.Join(dir, "shadow2.glb")

	inGLB, _, err := sceneexportglb.ExportGLB(mshdwTestUVSphere(1.0, 10, 20), nil)
	if err != nil {
		t.Fatalf("export input: %v", err)
	}
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	opts := DefaultMeshShadowOptions()
	opts.Ratio = 0.4
	opts.Bias = 0.02

	rep1, err := BuildMeshShadowGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	rep2, err := BuildMeshShadowGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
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
		t.Fatalf("expected byte-identical GLB outputs across runs")
	}
	if rep1.OutputVertices != rep2.OutputVertices || rep1.OutputTriangles != rep2.OutputTriangles {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}
}

func TestMeshShadowInvalidOptions(t *testing.T) {
	if _, err := BuildMeshShadowBuilt(nil, DefaultMeshShadowOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	cases := []struct {
		name   string
		mutate func(*MeshShadowOptions)
	}{
		{"zero ratio", func(o *MeshShadowOptions) { o.Ratio = 0 }},
		{"negative ratio", func(o *MeshShadowOptions) { o.Ratio = -0.2 }},
		{"ratio > 1", func(o *MeshShadowOptions) { o.Ratio = 1.5 }},
		{"nan ratio", func(o *MeshShadowOptions) { o.Ratio = math.NaN() }},
		{"negative target tris", func(o *MeshShadowOptions) { o.TargetTris = -1 }},
		{"min tris < 1", func(o *MeshShadowOptions) { o.MinTris = 0 }},
		{"negative weld", func(o *MeshShadowOptions) { o.WeldEpsilon = -1e-4 }},
		{"bias too high", func(o *MeshShadowOptions) { o.Bias = 0.6 }},
		{"bias too low", func(o *MeshShadowOptions) { o.Bias = -0.6 }},
		{"negative min part tris", func(o *MeshShadowOptions) { o.MinPartTris = -2 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshShadowOptions()
			tc.mutate(&opts)
			if _, err := BuildMeshShadowBuilt(mshdwHardEdgedMultiSubmeshCube(), opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := BuildMeshShadowGLB("", "out.glb", DefaultMeshShadowOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := BuildMeshShadowGLB("in.glb", "", DefaultMeshShadowOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
