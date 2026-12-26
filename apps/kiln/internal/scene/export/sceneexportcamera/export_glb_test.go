package sceneexportcamera

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// fullGLBTestScene builds one triangle drawable under layer "main" with material m and vertex colors.
func fullGLBTestScene(m scenemodel.Material, colors []math3d.Vec4) *scenemodel.Built {
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	n := scene3d.NewNode("tri")
	_ = layer.AddChild(n)
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{}, {X: 1}, {Y: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	d := &scenemodel.Drawable{Node: n, Object: "tri", Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, Material: m, MaterialID: 1, VertexColors: colors}}}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"tri": n},
	}
}

func solidTexture(name string) *scenemodel.Texture {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			img.Set(x, y, color.NRGBA{R: 200, G: 200, B: 200, A: 255})
		}
	}
	return &scenemodel.Texture{Name: name, Image: img, Mipmaps: true, Sampler: render3d.SamplerOptions{
		MinFilter: gpu.FilterLinear, MagFilter: gpu.FilterLinear, MipmapFilter: gpu.FilterLinear,
		AddressU: gpu.AddressRepeat, AddressV: gpu.AddressRepeat,
	}}
}

func TestEncodeGLBFullMaterialFidelity(t *testing.T) {
	normal, occ := solidTexture("n"), solidTexture("o")
	m := scenemodel.Material{
		BaseColor:         math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:         0.5,
		NormalTexture:     normal,
		NormalScale:       -1,
		OcclusionTexture:  occ,
		OcclusionStrength: 0,
	}
	colors := []math3d.Vec4{{X: 1, W: 1}, {Y: 1, W: 1}, {Z: 1, W: 1}}
	data, err := sceneexportglb.EncodeGLBFull(fullGLBTestScene(m, colors), nil)
	if err != nil {
		t.Fatal(err)
	}
	gdoc, err := gltf.LoadFS(fstest.MapFS{"a.glb": {Data: data}}, "a.glb")
	if err != nil {
		t.Fatal(err)
	}
	gm := gdoc.Materials[0]
	if gm.NormalTexture == nil || gm.NormalTexture.Scale != -1 {
		t.Errorf("normalTexture = %+v, want scale -1", gm.NormalTexture)
	}
	if gm.OcclusionTexture == nil || gm.OcclusionTexture.Strength != 0 {
		t.Errorf("occlusionTexture = %+v, want strength 0", gm.OcclusionTexture)
	}
	// Both maps share one default sampler.
	if len(gdoc.Samplers) != 1 || gdoc.Samplers[0].MinFilter != gltf.FilterLinearMipmapLinear || gdoc.Samplers[0].WrapS != gltf.WrapRepeat {
		t.Errorf("samplers = %+v, want one linear-mipmap repeat sampler", gdoc.Samplers)
	}
	prim := gdoc.Meshes[0].Primitives[0]
	if len(prim.Colors0) != 3 || prim.Colors0[1] != colors[1] {
		t.Errorf("COLOR_0 = %v, want %v", prim.Colors0, colors)
	}
}

func TestEncodeGLBFullRejectsKTX2OnlyMap(t *testing.T) {
	m := scenemodel.Material{
		BaseColor:     math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		NormalTexture: &scenemodel.Texture{Name: "n.ktx2", KTX2: &scenemodel.KTX2Data{}},
	}
	_, err := sceneexportglb.EncodeGLBFull(fullGLBTestScene(m, nil), nil)
	if err == nil || !strings.Contains(err.Error(), "KTX2") {
		t.Fatalf("EncodeGLBFull error = %v, want a KTX2 error", err)
	}
}

func TestEncodeGLBFullUnknownChannelTargetFails(t *testing.T) {
	m := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Unlit: true}
	anim := scenemodel.GLBAnimation{
		Name:     "a",
		Times:    []float32{0, 1},
		Channels: []scenemodel.GLBChannel{{NodeName: "missing", Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{{}, {X: 1}}}},
	}
	if _, err := sceneexportglb.EncodeGLBFull(fullGLBTestScene(m, nil), []scenemodel.GLBAnimation{anim}); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("EncodeGLBFull error = %v, want an unknown-target error", err)
	}
}

func TestNeedsFullGLBExportUnlit(t *testing.T) {
	plain := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	if sceneexportglb.NeedsFullGLBExport(fullGLBTestScene(plain, nil)) {
		t.Error("a plain material needs the full exporter")
	}
	plain.Unlit = true
	if !sceneexportglb.NeedsFullGLBExport(fullGLBTestScene(plain, nil)) {
		t.Error("an unlit material does not select the full exporter, so KHR_materials_unlit would be dropped")
	}
}

// TestEncodeGLBFullRefusesMismatchedPartSkin checks that a part skin without one influence per vertex is an error rather than a skinned node whose primitive lacks JOINTS_0/WEIGHTS_0, which glTF forbids.
func TestEncodeGLBFullRefusesMismatchedPartSkin(t *testing.T) {
	b := fullGLBTestScene(scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}, nil)
	d := b.Drawables[0]
	joint := scene3d.NewNode("j")
	_ = b.Layers["main"].AddChild(joint)
	d.Skin = &scenemodel.Skin{Name: "s", Joints: []*scene3d.Node{joint}, InverseBind: []math3d.Mat4{math3d.Mat4Identity()}}
	d.Parts[0].Skin = &scenemodel.PartSkin{Joints: [][4]uint16{{}, {}}, Weights: []math3d.Vec4{{X: 1}, {X: 1}}}
	if _, err := sceneexportglb.EncodeGLBFull(b, nil); err == nil || !strings.Contains(err.Error(), "2 joint and 2 weight entries for 3 vertices") {
		t.Fatalf("EncodeGLBFull with a 2-entry skin on 3 vertices: err = %v, want a length mismatch error", err)
	}
	d.Parts[0].Skin = &scenemodel.PartSkin{Joints: [][4]uint16{{}, {}, {}}, Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 1}}}
	if _, err := sceneexportglb.EncodeGLBFull(b, nil); err != nil {
		t.Fatalf("EncodeGLBFull with a matching skin: %v", err)
	}
}

// TestEncodeGLBFullKeepsTransmission checks that a transmission factor and map select the full exporter and come back through KHR_materials_transmission, where upstream's geometry-only exporter drops them without a report.
func TestEncodeGLBFullKeepsTransmission(t *testing.T) {
	for _, c := range []struct {
		name   string
		factor float32
		tex    *scenemodel.Texture
	}{
		{"map", 0.8, solidTexture("tr")},
		{"map without factor", 0, solidTexture("tr")},
		{"factor", 0.5, nil},
	} {
		m := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Transmission: c.factor, TransmissionTexture: c.tex}
		b := fullGLBTestScene(m, nil)
		if !sceneexportglb.NeedsFullGLBExport(b) {
			t.Fatalf("%s: transmission does not select the full exporter", c.name)
		}
		data, err := sceneexportglb.EncodeGLBFull(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		gdoc, err := gltf.LoadFS(fstest.MapFS{"a.glb": {Data: data}}, "a.glb")
		if err != nil {
			t.Fatal(err)
		}
		tr := gdoc.Materials[0].Transmission
		if tr == nil || tr.Factor != c.factor || (tr.Texture != nil) != (c.tex != nil) {
			t.Errorf("%s: transmission = %+v, want factor %v with map %v", c.name, tr, c.factor, c.tex != nil)
		}
	}
}

// TestMeshFormatDropsBaseColourMap checks that STL reports a base colour map as dropped, since it writes no materials, and OBJ does not, since its .mtl names the map.
func TestMeshFormatDropsBaseColourMap(t *testing.T) {
	b := fullGLBTestScene(scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: solidTexture("albedo")}, nil)
	drops := sceneexportmesh.MeshFormatDrops(b, "stl", "")
	if len(drops) != 1 || !strings.Contains(drops[0].What, "base colour") {
		t.Fatalf("MeshFormatDrops(stl) = %+v, want the base colour map", drops)
	}
	if drops := sceneexportmesh.MeshFormatDrops(b, "obj", ""); len(drops) != 0 {
		t.Fatalf("MeshFormatDrops(obj) = %+v, want none", drops)
	}
}
