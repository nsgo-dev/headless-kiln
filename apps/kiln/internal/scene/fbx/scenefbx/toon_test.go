package scenefbx

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestToonLookApply(t *testing.T) {
	l := ToonLook{Toon: ToonBands{Bands: 2, Smoothness: 0.9, Threshold: -0.3, ShadowColor: "#ffffff", Rim: 0.2}, Outline: &ToonOutline{Color: "#000000", Width: 1.5}}
	m := scenemodel.Material{Rim: render3d.RimFeature{Amount: 1}}
	l.Apply(&m)
	if m.Shading != scenemodel.MaterialToon || m.Toon.Bands != 2 || m.Toon.Rim != 0.2 {
		t.Fatalf("toon = %+v, shading %v", m.Toon, m.Shading)
	}
	if m.Toon.Smoothness != 0.5 {
		t.Errorf("smoothness 0.9 = %v, want it clamped to 0.5", m.Toon.Smoothness)
	}
	if m.Toon.Threshold == nil || *m.Toon.Threshold != -0.3 {
		t.Errorf("threshold = %v, want -0.3", m.Toon.Threshold)
	}
	if m.Toon.ShadowColor != (math3d.Vec3{X: 1, Y: 1, Z: 1}) {
		t.Errorf("shadow colour = %v, want linear white", m.Toon.ShadowColor)
	}
	if !m.OutlineScreen || m.OutlineWidth != 1.5 || m.OutlineColor != (math3d.Vec4{W: 1}) {
		t.Errorf("outline = %v %v %v", m.OutlineColor, m.OutlineWidth, m.OutlineScreen)
	}
	// A look without an outline takes away the one the material had.
	(ToonLook{Toon: ToonBands{Bands: 3}}).Apply(&m)
	if m.OutlineWidth != 0 || m.OutlineColor.W != 0 {
		t.Errorf("outline kept: %v %v", m.OutlineColor, m.OutlineWidth)
	}
}

func TestToonLookOfAndMToonExtension(t *testing.T) {
	withLook := gltf.Material{Name: "hair", Extras: json.RawMessage(`{"kilnToon":{"toon":{"bands":2,"threshold":0.1}}}`), Extensions: map[string]json.RawMessage{ExtMToon: json.RawMessage(`{}`)}}
	if l, ok := toonLookOf(&withLook); !ok || l.Toon.Bands != 2 || l.Toon.Threshold != 0.1 {
		t.Errorf("toonLookOf = %+v %v", l, ok)
	}
	for _, extras := range []string{``, `[1]`, `{"kilnToon":{"toon":{"bands":0}}}`, `{"other":1}`} {
		if _, ok := toonLookOf(&gltf.Material{Extras: json.RawMessage(extras)}); ok {
			t.Errorf("toonLookOf(%q) found a look", extras)
		}
	}
	doc := &gltf.Document{ExtensionsUsed: []string{ExtMToon}, Materials: []gltf.Material{withLook}}
	if exts := UnhandledModelExtensions(doc); len(exts) != 0 {
		t.Errorf("MToon written from toon looks reported as dropped: %v", exts)
	}
	if !HasToonMaterials(doc) {
		t.Error("HasToonMaterials = false for a model whose one material has a look")
	}
	doc.Materials = append(doc.Materials, gltf.Material{Name: "vroid", Extensions: map[string]json.RawMessage{ExtMToon: json.RawMessage(`{}`)}})
	if exts := UnhandledModelExtensions(doc); len(exts) != 1 || exts[0] != ExtMToon {
		t.Errorf("MToon of another tool not reported: %v", exts)
	}
	if HasToonMaterials(doc) {
		t.Error("HasToonMaterials = true with a material without a look")
	}
}

func TestGlassAndSubsurfaceVolumesAreHandled(t *testing.T) {
	doc := &gltf.Document{ExtensionsUsed: []string{"KHR_materials_diffuse_transmission", "KHR_materials_transmission", extVolume, "KHR_materials_specular", "KHR_materials_dispersion"}, Materials: []gltf.Material{
		{Name: "wax", DiffuseTransmission: &gltf.DiffuseTransmission{Factor: .5}, Volume: &gltf.Volume{ThicknessFactor: .1}},
		{Name: "glass", Transmission: &gltf.Transmission{Factor: 1}, Volume: &gltf.Volume{ThicknessFactor: .3}},
	}}
	if exts := UnhandledModelExtensions(doc); len(exts) != 1 || exts[0] != "KHR_materials_dispersion" {
		t.Errorf("unhandled extensions = %v, want only dispersion", exts)
	}
}

func TestToonFaceNormal(t *testing.T) {
	h := ToonHeadShape{Center: math3d.Vec3{Y: 1}, Radii: math3d.Vec3{X: 0.1, Y: 0.12, Z: 0.1}, Facing: math3d.Vec3{Z: 1}, ChinY: 0.9, NeckY: 0.86}
	// The side of a nose at the front of the face faces sideways; turned fully, it faces the front as a ball would there.
	p := math3d.Vec3{Y: 1, Z: 0.1}
	side := math3d.Vec3{X: 1}
	if n := h.FaceNormal(p, side, 1); n.Dot(math3d.Vec3{Z: 1}) < 0.999 {
		t.Errorf("fully turned normal = %v, want +Z", n)
	}
	if n := h.FaceNormal(p, side, 0); n != side {
		t.Errorf("share 0 changed the normal to %v", n)
	}
	half := h.FaceNormal(p, side, 0.5)
	if half.Dot(side) < 0.6 || half.Dot(math3d.Vec3{Z: 1}) < 0.6 {
		t.Errorf("half turned normal = %v, want between +X and +Z", half)
	}
	// Under the chin, at the neck, the mesh keeps its own normal.
	if n := h.FaceNormal(math3d.Vec3{Y: 0.86, Z: 0.05}, side, 1); n.Dot(side) < 0.999 {
		t.Errorf("normal at the neck = %v, want it kept", n)
	}
}

func TestPaintToonTriangle(t *testing.T) {
	tex := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := range tex.Pix {
		tex.Pix[i] = 100
	}
	p := scenemodel.Part{Mesh: render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{X: 0.25, Y: 0.25}, {X: 0.75, Y: 0.25}, {X: 0.25, Y: 0.75}},
		Indices:   []uint32{0, 1, 2},
	}}
	d := &scenemodel.Drawable{Parts: []scenemodel.Part{p}}
	s := &ToonSrc{D: d, Tex: tex, Wpos: p.Mesh.Positions, Wnrm: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}}}
	dst := image.NewNRGBA(tex.Rect)
	copy(dst.Pix, tex.Pix)
	n := paintToonTriangle(s, &ToonTri{V: [3]uint32{0, 1, 2}}, dst, func(_, _ math3d.Vec3, c [3]float32) ([3]float32, bool) {
		return [3]float32{1, 0, 0}, true
	})
	if n == 0 {
		t.Fatal("painted no texel")
	}
	if got := dst.NRGBAAt(3, 3); got != (color.NRGBA{R: 255, A: 100}) {
		t.Errorf("texel inside the triangle = %v, want red", got)
	}
	// Texels well past the hypotenuse, more than the texel of widening, stay as they were.
	if got := dst.NRGBAAt(6, 6); got != (color.NRGBA{R: 100, G: 100, B: 100, A: 100}) {
		t.Errorf("texel outside the triangle = %v", got)
	}
}

func TestToonSubPartKeepsSkinAndTurnsNormals(t *testing.T) {
	p := scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}, {X: 1, Y: 1}},
			Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
			UVs:       []math3d.Vec2{{}, {X: 1}, {Y: 1}, {X: 1, Y: 1}},
			Indices:   []uint32{0, 1, 2, 1, 3, 2},
		},
		VertexColors: []math3d.Vec4{{X: 1}, {Y: 1}, {Z: 1}, {W: 1}},
		Skin:         &scenemodel.PartSkin{Joints: [][4]uint16{{0}, {1}, {2}, {3}}, Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 1}, {X: 1}}},
		Material:     scenemodel.Material{Roughness: 0.4},
	}
	turned := make([]math3d.Vec3, 4)
	turned[3] = math3d.Vec3{X: 1}
	sub, ok := ToonSubPart(&p, []int{0, 1}, 1, turned, true, nil)
	if !ok {
		t.Fatal("no part for triangle 1")
	}
	if len(sub.Mesh.Positions) != 3 || len(sub.Mesh.Indices) != 3 || sub.Mesh.Positions[1] != (math3d.Vec3{X: 1, Y: 1}) {
		t.Errorf("mesh = %+v", sub.Mesh)
	}
	if sub.Skin == nil || sub.Skin.Joints[1] != [4]uint16{3} || len(sub.VertexColors) != 3 || sub.VertexColors[1].W != 1 {
		t.Errorf("skin %+v, colours %v did not follow the vertices", sub.Skin, sub.VertexColors)
	}
	if sub.Mesh.Normals[1] != (math3d.Vec3{X: 1}) || sub.Mesh.Normals[0] != (math3d.Vec3{Z: 1}) {
		t.Errorf("normals = %v, want vertex 3 turned and the rest kept", sub.Mesh.Normals)
	}
	if sub.Material.Roughness != 0.4 {
		t.Error("material not kept")
	}
	if _, ok := ToonSubPart(&p, []int{0, 0}, 1, nil, false, nil); ok {
		t.Error("made a part with no triangles")
	}
}

func TestOutlineColorKeepsHue(t *testing.T) {
	skin := OutlineColor([3]float32{0.95, 0.8, 0.72})
	hair := OutlineColor([3]float32{0.6, 0.7, 0.8})
	for _, c := range []struct{ name, got string }{{"skin", skin}, {"hair", hair}} {
		var r, g, b int
		if _, err := fmt.Sscanf(c.got, "#%02x%02x%02x", &r, &g, &b); err != nil {
			t.Fatalf("%s outline %q: %v", c.name, c.got, err)
		}
		if max(r, g, b) > 127 {
			t.Errorf("%s outline %s is not dark", c.name, c.got)
		}
		if c.name == "skin" && !(r > g && g > b) {
			t.Errorf("skin outline %s lost the skin's warm hue", c.got)
		}
		if c.name == "hair" && !(b > r) {
			t.Errorf("hair outline %s lost the hair's blue", c.got)
		}
	}
}
