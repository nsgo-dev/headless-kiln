package sceneexportcamera

import (
	"image"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestToonLookAppliesOutlineMaskAndFaceShadow(t *testing.T) {
	l := scenefbx.ToonPresets[scenefbx.ToonFace]
	l.Outline = &scenefbx.ToonOutline{Color: "#000000", Width: 0.7}
	l.FaceShadow = &scenefbx.ToonFaceShadow{Forward: [3]float32{0, 0, 1}, Right: [3]float32{-1, 0, 0}, Node: "Head", Smoothness: 0.02}
	var bare scenemodel.Material
	l.Apply(&bare)
	if math.Abs(float64(bare.OutlineWidth-0.7*scenefbx.ToonChinOutline)) > 1e-6 || bare.OutlineWidthSource.VertexChannel != scenemodel.ColorChannelA {
		t.Errorf("outline width %v by %v, want %v by the alpha channel", bare.OutlineWidth, bare.OutlineWidthSource.VertexChannel, 0.7*scenefbx.ToonChinOutline)
	}
	if bare.Toon.FaceShadow.Map != nil {
		t.Error("a material without an occlusion texture got a face shadow")
	}
	m := scenemodel.Material{OcclusionTexture: solidTexture("map")}
	l.Apply(&m)
	fs := m.Toon.FaceShadow
	if fs.Map != m.OcclusionTexture || fs.Node != "Head" || fs.Forward != (math3d.Vec3{Z: 1}) || fs.Right != (math3d.Vec3{X: -1}) || fs.Smoothness != 0.02 {
		t.Errorf("face shadow = %+v", fs)
	}
	// The look read back off the material draws it the same, so the export recognises it.
	if back := scenefbx.ToonLookOfMaterial(m); !scenefbx.DrawsLook(m, back) || back.FaceShadow == nil || back.OutlineMask == nil {
		t.Errorf("look of the material %+v does not draw it", back)
	}
}

func TestTemplateFaceShadowShadesTheSkinAlone(t *testing.T) {
	// The template's layout: the face's front island in [0, 0.5]², the sides' tiles in [0.5, 1] x [0, 0.25] where the island's mirror about U = 0.5 falls, both on the skin texture, and an iris on an atlas of its own.
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for i := range img.Pix {
		img.Pix[i] = uint8(i)
	}
	skinTex := &scenemodel.Texture{Name: "skin", Image: img, Sampler: render3d.SamplerLinearClamp()}
	atlas := solidTexture("atlas")
	front := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -0.06, Y: 1.44, Z: 0.08}, {X: 0.06, Y: 1.44, Z: 0.08}, {X: 0.06, Y: 1.56, Z: 0.08}, {X: -0.06, Y: 1.56, Z: 0.08}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0.5}, {X: 0.5, Y: 0.5}, {X: 0.5, Y: 0}, {X: 0, Y: 0}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	side := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0.08, Y: 1.44, Z: 0.04}, {X: 0.08, Y: 1.44, Z: -0.1}, {X: 0.08, Y: 1.56, Z: -0.1}, {X: 0.08, Y: 1.56, Z: 0.04}, {X: -0.08, Y: 1.44, Z: -0.1}, {X: -0.08, Y: 1.44, Z: 0.04}, {X: -0.08, Y: 1.56, Z: 0.04}, {X: -0.08, Y: 1.56, Z: -0.1}},
		Normals:   []math3d.Vec3{{X: 1}, {X: 1}, {X: 1}, {X: 1}, {X: -1}, {X: -1}, {X: -1}, {X: -1}},
		UVs:       []math3d.Vec2{{X: 0.5, Y: 0.25}, {X: 0.75, Y: 0.25}, {X: 0.75, Y: 0}, {X: 0.5, Y: 0}, {X: 0.75, Y: 0.25}, {X: 1, Y: 0.25}, {X: 1, Y: 0}, {X: 0.75, Y: 0}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7},
	}
	iris := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0.03, Y: 1.5, Z: 0.085}, {X: 0.04, Y: 1.5, Z: 0.085}, {X: 0.03, Y: 1.51, Z: 0.085}},
		UVs:       []math3d.Vec2{{X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.1}, {X: 0.1, Y: 0.2}},
		Indices:   []uint32{0, 1, 2},
	}
	look := scenefbx.ToonPresets[scenefbx.ToonFace]
	look.Outline = &scenefbx.ToonOutline{Color: "#000000", Width: 0.5}
	mat := func(name string, tex *scenemodel.Texture, outline bool) scenemodel.Material {
		m := scenemodel.Material{Name: name, BaseColorTexture: tex}
		l := look
		if !outline {
			l.Outline = nil
		}
		l.Apply(&m)
		return m
	}
	root := scene3d.NewNode("root")
	n := scene3d.NewNode(scenecore1.FacePartsName)
	_ = root.AddChild(n)
	dd := &scenemodel.Drawable{Node: n, Object: "body", Parts: []scenemodel.Part{
		{Mesh: front, MeshID: 1, MaterialID: 1, Material: mat(sceneface.FacePartsSkinFront, skinTex, false)},
		{Mesh: side, MeshID: 2, MaterialID: 2, Material: mat(sceneface.FacePartsSkin, skinTex, true)},
		{Mesh: iris, MeshID: 3, MaterialID: 3, Material: mat(scenecore1.FacePartsName+"Iris", atlas, false)},
	}}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{dd}, Objects: map[string]*scene3d.Node{"body": n}}
	var skin [][3]float64
	for _, p := range append(slices.Clone(front.Positions), side.Positions...) {
		skin = append(skin, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
	}
	sceneface.TemplateFaceShadow(b, dd, skin, 1.44, 1.56, look)

	fm, sm, im := dd.Parts[0].Material, dd.Parts[1].Material, dd.Parts[2].Material
	if fm.Toon.FaceShadow.Map == nil || fm.Toon.FaceShadow.Map != sm.Toon.FaceShadow.Map || fm.OcclusionStrength != 0 {
		t.Fatal("the skin's parts want one face shadow map at strength 0")
	}
	if got := fm.Toon.FaceShadow; got.Node != scenefbx.ToonFaceShadowNode || got.Forward != (math3d.Vec3{Z: 1}) || got.Right != (math3d.Vec3{X: -1}) {
		t.Errorf("face shadow %+v", got)
	}
	if fm.HasOutline() || !sm.HasOutline() {
		t.Error("the skin round the eyes and mouth wants no outline, the rest of the skin its own")
	}
	if im.Toon.FaceShadow.Map != nil || im.OcclusionTexture != nil || im.BaseColorTexture != atlas {
		t.Error("the iris changed")
	}
	tex := fm.BaseColorTexture
	if tex == skinTex || sm.BaseColorTexture != tex || tex.Image.Bounds() != image.Rect(0, 0, 64, 32) {
		t.Fatalf("skin texture %v, want the two skin parts on one twice as wide", tex.Image.Bounds())
	}
	// The front, now in [0, 16) x [0, 16) of the map, is lit by a light on the right at a texel as by one on the left at its mirror across the face, which the map holds at the mirror's own mirror in U; the side tiles no longer lie where the front's mirror is read.
	mp := fm.Toon.FaceShadow.Map.Image.(*image.Gray)
	for _, x := range []int{2, 5, 9} {
		onRight, onLeft := mp.GrayAt(x, 8).Y, mp.GrayAt(64-1-(15-x), 8).Y
		if math.Abs(float64(onRight)-float64(onLeft)) > 6 {
			t.Errorf("texel %d: %d for a light on the right, its mirror %d for one on the left", x, onRight, onLeft)
		}
	}
	for _, uv := range dd.Parts[1].Mesh.UVs {
		if uv.X > 0.5 {
			t.Errorf("side tiles at u %v, want the left half", uv.X)
		}
	}
}
