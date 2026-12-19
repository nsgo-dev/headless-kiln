package scenemesh

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// faceShadowTestScene is a head facing +Z made of a face quad on a texture of its own, w by w, and a cheek triangle on an atlas, both named face, and a hair triangle sharing the face's texture.
func faceShadowTestScene(w int) (*scenemodel.Built, *scenemodel.Texture, *scenemodel.Texture) {
	pat := func(n int, seed uint8) *scenemodel.Texture {
		img := image.NewNRGBA(image.Rect(0, 0, n, n))
		for y := range n {
			for x := range n {
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(x) + seed, G: uint8(y), B: uint8(x ^ y), A: 255})
			}
		}
		return &scenemodel.Texture{Name: "tex", Image: img, Sampler: render3d.SamplerLinearClamp()}
	}
	faceTex, atlas := pat(w, 0), pat(64, 100)
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("head")
	_ = root.AddChild(n)
	face := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -0.05, Y: 1.45, Z: 0.09}, {X: 0.05, Y: 1.45, Z: 0.09}, {X: 0.05, Y: 1.55, Z: 0.09}, {X: -0.05, Y: 1.55, Z: 0.09}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: 0.1, Y: 0.9}, {X: 0.9, Y: 0.9}, {X: 0.9, Y: 0.1}, {X: 0.1, Y: 0.1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	cheek := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0.05, Y: 1.45, Z: 0.09}, {X: 0.09, Y: 1.45, Z: 0.03}, {X: 0.05, Y: 1.55, Z: 0.09}},
		Normals:   []math3d.Vec3{{X: 0.7, Z: 0.7}, {X: 0.7, Z: 0.7}, {X: 0.7, Z: 0.7}},
		UVs:       []math3d.Vec2{{X: 0.5, Y: 0.5}, {X: 0.6, Y: 0.5}, {X: 0.5, Y: 0.6}},
		Indices:   []uint32{0, 1, 2},
	}
	hair := render3d.Mesh{
		Positions: []math3d.Vec3{{Y: 1.6}, {X: 0.1, Y: 1.6}, {Y: 1.7}},
		UVs:       []math3d.Vec2{{X: 0.95, Y: 0.95}, {X: 0.99, Y: 0.95}, {X: 0.95, Y: 0.99}},
		Indices:   []uint32{0, 1, 2},
	}
	d := &scenemodel.Drawable{Node: n, Object: "head", Parts: []scenemodel.Part{
		{Mesh: face, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "face-1", BaseColorTexture: faceTex}},
		{Mesh: cheek, MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "face-0", BaseColorTexture: atlas}},
		{Mesh: hair, MeshID: 3, MaterialID: 3, Material: scenemodel.Material{Name: "hair-1", BaseColorTexture: faceTex}},
	}}
	return &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}, Objects: map[string]*scene3d.Node{"head": n}}, faceTex, atlas
}

func TestToonFaceShadowLaysTheFaceOutForTheMirroredMap(t *testing.T) {
	const w = 64
	b, faceTex, atlas := faceShadowTestScene(w)
	parts := b.Drawables[0].Parts
	// Each vertex's colour as its part draws it before the move.
	texelAt := func(tex *scenemodel.Texture, uv math3d.Vec2) color.NRGBA {
		img := tex.Image.(*image.NRGBA)
		bd := img.Bounds()
		return img.NRGBAAt(int(uv.X*float32(bd.Dx())), int(uv.Y*float32(bd.Dy())))
	}
	var was [][]color.NRGBA
	for _, p := range parts {
		var cs []color.NRGBA
		for _, uv := range p.Mesh.UVs {
			cs = append(cs, texelAt(p.Material.BaseColorTexture, uv))
		}
		was = append(was, cs)
	}
	head := scenefbx.ToonHeadShape{Center: math3d.Vec3{Y: 1.5}, Radii: math3d.Vec3{X: 0.1, Y: 0.12, Z: 0.1}, Facing: math3d.Vec3{Z: 1}}
	fs, ok := InternalToonFaceShadow(b, map[string]bool{"face-0": true, "face-1": true}, head, -0.3)
	if !ok {
		t.Fatal("no face shadow")
	}
	if fs.Node != scenefbx.ToonFaceShadowNode || fs.Forward != [3]float32{0, 0, 1} || fs.Right != [3]float32{-1, 0, 0} {
		t.Errorf("face shadow = %+v", fs)
	}
	tex := parts[0].Material.BaseColorTexture
	if tex == faceTex || parts[1].Material.BaseColorTexture != tex || parts[2].Material.BaseColorTexture != tex {
		t.Fatal("the face's parts and the hair on its texture do not share the new face texture")
	}
	bd := tex.Image.Bounds()
	if bd.Dx() != 2*w || bd.Dy() <= w {
		t.Errorf("face texture %v, want %d wide holding the face texture and the cheek's chart", bd, 2*w)
	}
	for pi, p := range parts {
		for v, uv := range p.Mesh.UVs {
			if uv.X >= 0.5 {
				t.Errorf("part %d vertex %d at u %v, want the left half", pi, v, uv.X)
			}
			if got := texelAt(tex, uv); got != was[pi][v] {
				t.Errorf("part %d vertex %d colour %v, was %v", pi, v, got, was[pi][v])
			}
		}
	}
	if atlas.Image.Bounds().Dx() != 64 {
		t.Error("the atlas changed")
	}
	// The map: each face texel holds its threshold for a light on the right, its mirror the one for a light on the left.
	occ := parts[0].Material.OcclusionTexture
	if occ == nil || parts[1].Material.OcclusionTexture != occ || parts[2].Material.OcclusionTexture != nil || parts[0].Material.OcclusionStrength != 0 {
		t.Fatal("the face parts, and only they, want the map at strength 0")
	}
	mp := occ.Image.(*image.Gray)
	fw, rt := math3d.Vec3{Z: 1}, math3d.Vec3{X: -1}
	for pi := range 2 {
		p := parts[pi]
		for v, uv := range p.Mesh.UVs {
			x, y := int(uv.X*float32(bd.Dx())), int(uv.Y*float32(bd.Dy()))
			onRight, onLeft := head.FaceShadowThresholds(p.Mesh.Positions[v], fw, rt, -0.3)
			if got := mp.GrayAt(x, y).Y; math.Abs(float64(got)-float64(onRight)*255) > 6 {
				t.Errorf("part %d vertex %d threshold on the right %d, want %v", pi, v, got, onRight*255)
			}
			if got := mp.GrayAt(bd.Dx()-1-x, y).Y; math.Abs(float64(got)-float64(onLeft)*255) > 6 {
				t.Errorf("part %d vertex %d threshold on the left %d, want %v", pi, v, got, onLeft*255)
			}
		}
	}
}

func TestToonFaceShadowRefusesAFaceWithoutUVs(t *testing.T) {
	b, _, _ := faceShadowTestScene(16)
	b.Drawables[0].Parts[1].Mesh.UVs = nil
	if _, ok := InternalToonFaceShadow(b, map[string]bool{"face-0": true, "face-1": true}, scenefbx.ToonHeadShape{Facing: math3d.Vec3{Z: 1}, Radii: math3d.Vec3{X: 1, Y: 1, Z: 1}}, 0); ok {
		t.Fatal("laid out a face part without UVs")
	}
	if b.Drawables[0].Parts[0].Material.OcclusionTexture != nil {
		t.Error("changed the face anyway")
	}
}
