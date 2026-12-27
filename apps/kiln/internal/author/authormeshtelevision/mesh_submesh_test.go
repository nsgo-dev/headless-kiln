package authormeshtelevision

import (
	"bytes"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func msbmTestCube(center math3d.Vec3, half float32) render3d.Mesh {
	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	h := half
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, math3d.Vec3{
				X: f.p[i].X + center.X,
				Y: f.p[i].Y + center.Y,
				Z: f.p[i].Z + center.Z,
			})
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i & 1), Y: float32((i >> 1) & 1)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func msbmTestQuad(center math3d.Vec3, half float32) render3d.Mesh {
	h := half
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: center.X - h, Y: center.Y, Z: center.Z - h},
			{X: center.X + h, Y: center.Y, Z: center.Z - h},
			{X: center.X + h, Y: center.Y, Z: center.Z + h},
			{X: center.X - h, Y: center.Y, Z: center.Z + h},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func msbmTestBuildScene(parts []scenemodel.Part) *scenemodel.Built {
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("asset")
	_ = root.AddChild(node)
	aabb := math3d.AABBEmpty()
	for i := range parts {
		if parts[i].MeshID == 0 {
			parts[i].MeshID = uint32(i + 1)
		}
		if parts[i].MaterialID == 0 {
			parts[i].MaterialID = uint32(i + 1)
		}
		for _, pos := range parts[i].Mesh.Positions {
			aabb = aabb.ExpandPoint(pos)
		}
	}
	node.SetLocalBounds(aabb)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"asset": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "asset",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
}

func msbmTestThreeSubmeshParts() []scenemodel.Part {
	return []scenemodel.Part{
		{
			Mesh: msbmTestCube(math3d.Vec3{X: 0, Y: 0.5, Z: 0}, 0.5),
			Material: scenemodel.Material{
				Name:      "Body",
				BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.75, W: 1},
				Roughness: 0.6,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			Mesh: msbmTestCube(math3d.Vec3{X: 2, Y: 0.5, Z: 0}, 0.4),
			Material: scenemodel.Material{
				Name:      "Glass",
				BaseColor: math3d.Vec4{X: 0.8, Y: 0.9, Z: 1.0, W: 0.4},
				Roughness: 0.1,
				AlphaMode: render3d.AlphaBlend,
			},
		},
		{
			Mesh: msbmTestCube(math3d.Vec3{X: -2, Y: 0.5, Z: 0}, 0.5),
			Material: scenemodel.Material{
				Name:      "Helper_Box",
				BaseColor: math3d.Vec4{X: 0.2, Y: 0.9, Z: 0.2, W: 1},
				Roughness: 0.8,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}
}

// oneMesh runs OneMesh over parts and returns the materials of the primitives in order and the .glb of the result.
func oneMesh(t *testing.T, parts []scenemodel.Part, sortMode string, keep func(*scenemodel.Part) bool) ([]string, []byte) {
	t.Helper()
	out, err := OneMesh(msbmTestBuildScene(parts), "prop", sortMode, keep)
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneexportglb.ExportGLB(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 1 {
		t.Fatalf("%d meshes, want 1", len(doc.Meshes))
	}
	var names []string
	for _, p := range doc.Meshes[0].Primitives {
		names = append(names, doc.Materials[p.Material].Name)
	}
	return names, glb
}

func keepAll(*scenemodel.Part) bool { return true }

func TestOneMeshSortModes(t *testing.T) {
	quad := func(x float32, m scenemodel.Material) scenemodel.Part { // 2 triangles
		return scenemodel.Part{Mesh: msbmTestQuad(math3d.Vec3{X: x}, 1), Material: m}
	}
	mixed := []scenemodel.Part{
		quad(0, scenemodel.Material{Name: "Z_Glass", AlphaMode: render3d.AlphaBlend}),
		quad(2, scenemodel.Material{Name: "SmallOpaque", AlphaMode: render3d.AlphaOpaque}),
		quad(4, scenemodel.Material{Name: "Foliage", AlphaMode: render3d.AlphaMask, AlphaCutoff: 0.5}),
		{Mesh: msbmTestCube(math3d.Vec3{X: 6}, 0.5), Material: scenemodel.Material{Name: "BigOpaque", AlphaMode: render3d.AlphaOpaque}}, // 12 triangles
	}
	for sortMode, want := range map[string][]string{
		"none":       {"Z_Glass", "SmallOpaque", "Foliage", "BigOpaque"},
		"draw-order": {"BigOpaque", "SmallOpaque", "Foliage", "Z_Glass"},
		"tris-desc":  {"BigOpaque", "Z_Glass", "SmallOpaque", "Foliage"},
		"material":   {"BigOpaque", "Foliage", "SmallOpaque", "Z_Glass"},
	} {
		if got, _ := oneMesh(t, mixed, sortMode, keepAll); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", sortMode, got, want)
		}
	}
	if got, _ := oneMesh(t, msbmTestThreeSubmeshParts(), "draw-order", keepAll); !slices.Equal(got, []string{"Body", "Helper_Box", "Glass"}) {
		t.Errorf("draw-order: %v", got)
	}
}

func TestOneMeshKeepAndDeterminism(t *testing.T) {
	keep := func(p *scenemodel.Part) bool { return p.Material.Name != "Glass" }
	got, a := oneMesh(t, msbmTestThreeSubmeshParts(), "none", keep)
	if !slices.Equal(got, []string{"Body", "Helper_Box"}) {
		t.Fatalf("kept %v", got)
	}
	if _, b := oneMesh(t, msbmTestThreeSubmeshParts(), "none", keep); !bytes.Equal(a, b) {
		t.Fatalf("two runs differ (%d and %d bytes)", len(a), len(b))
	}
}

func TestOneMeshErrors(t *testing.T) {
	if _, err := OneMesh(nil, "prop", "none", keepAll); err == nil {
		t.Error("nil scene: no error")
	}
	b := msbmTestBuildScene(msbmTestThreeSubmeshParts())
	if _, err := OneMesh(b, "prop", "random", keepAll); err == nil {
		t.Error("unknown sort mode: no error")
	}
	if _, err := OneMesh(b, "prop", "none", func(*scenemodel.Part) bool { return false }); err == nil {
		t.Error("no part kept: no error")
	}
}
