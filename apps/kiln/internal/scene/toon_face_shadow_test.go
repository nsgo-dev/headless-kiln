package scene

import (
	"image"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestToonLookAppliesOutlineMaskAndFaceShadow(t *testing.T) {
	l := toonPresets[toonFace]
	l.Outline = &ToonOutline{Color: "#000000", Width: 0.7}
	l.FaceShadow = &ToonFaceShadow{Forward: [3]float32{0, 0, 1}, Right: [3]float32{-1, 0, 0}, Node: "Head", Smoothness: 0.02}
	var bare scenemodel.Material
	l.apply(&bare)
	if math.Abs(float64(bare.OutlineWidth-0.7*toonChinOutline)) > 1e-6 || bare.OutlineWidthSource.VertexChannel != scenemodel.ColorChannelA {
		t.Errorf("outline width %v by %v, want %v by the alpha channel", bare.OutlineWidth, bare.OutlineWidthSource.VertexChannel, 0.7*toonChinOutline)
	}
	if bare.Toon.FaceShadow.Map != nil {
		t.Error("a material without an occlusion texture got a face shadow")
	}
	m := scenemodel.Material{OcclusionTexture: solidTexture("map")}
	l.apply(&m)
	fs := m.Toon.FaceShadow
	if fs.Map != m.OcclusionTexture || fs.Node != "Head" || fs.Forward != (math3d.Vec3{Z: 1}) || fs.Right != (math3d.Vec3{X: -1}) || fs.Smoothness != 0.02 {
		t.Errorf("face shadow = %+v", fs)
	}
	// The look read back off the material draws it the same, so the export recognises it.
	if back := toonLookOfMaterial(m); !drawsLook(m, back) || back.FaceShadow == nil || back.OutlineMask == nil {
		t.Errorf("look of the material %+v does not draw it", back)
	}
}

func TestFaceShadowThresholds(t *testing.T) {
	h := toonHeadShape{center: math3d.Vec3{Y: 1.5}, radii: math3d.Vec3{X: 0.1, Y: 0.12, Z: 0.1}, facing: math3d.Vec3{Z: 1}}
	fw, rt := math3d.Vec3{Z: 1}, math3d.Vec3{X: -1}
	// Straight ahead of the head, shaded against N·L 0, a point falls into shadow as the light passes the side, from either side.
	r, l := h.faceShadowThresholds(math3d.Vec3{Y: 1.5, Z: 0.1}, fw, rt, 0)
	if math.Abs(float64(r-0.5)) > 1e-3 || math.Abs(float64(l-0.5)) > 1e-3 {
		t.Errorf("front thresholds %v %v, want 0.5", r, l)
	}
	// The head's right cheek stays lit longer under a light on the right than under one on the left, and the left cheek mirrors it.
	rr, rl := h.faceShadowThresholds(math3d.Vec3{X: -0.07, Y: 1.5, Z: 0.07}, fw, rt, -0.3)
	lr, ll := h.faceShadowThresholds(math3d.Vec3{X: 0.07, Y: 1.5, Z: 0.07}, fw, rt, -0.3)
	if rr <= rl || math.Abs(float64(rr-ll)) > 1e-5 || math.Abs(float64(rl-lr)) > 1e-5 {
		t.Errorf("right cheek %v %v, left cheek %v %v: want the right lit longer by a light on the right, and the sides mirrored", rr, rl, lr, ll)
	}
	// A nose standing out of the ellipsoid shades as the face around it: its threshold follows its place across the face, not its own normal.
	nr, _ := h.faceShadowThresholds(math3d.Vec3{Y: 1.5, Z: 0.13}, fw, rt, -0.3)
	fr, _ := h.faceShadowThresholds(math3d.Vec3{Y: 1.5, Z: 0.1}, fw, rt, -0.3)
	if math.Abs(float64(nr-fr)) > 1e-5 {
		t.Errorf("nose threshold %v, face %v", nr, fr)
	}
}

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
	head := toonHeadShape{center: math3d.Vec3{Y: 1.5}, radii: math3d.Vec3{X: 0.1, Y: 0.12, Z: 0.1}, facing: math3d.Vec3{Z: 1}}
	fs, ok := toonFaceShadow(b, map[string]bool{"face-0": true, "face-1": true}, head, -0.3)
	if !ok {
		t.Fatal("no face shadow")
	}
	if fs.Node != toonFaceShadowNode || fs.Forward != [3]float32{0, 0, 1} || fs.Right != [3]float32{-1, 0, 0} {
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
			onRight, onLeft := head.faceShadowThresholds(p.Mesh.Positions[v], fw, rt, -0.3)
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
	if _, ok := toonFaceShadow(b, map[string]bool{"face-0": true, "face-1": true}, toonHeadShape{facing: math3d.Vec3{Z: 1}, radii: math3d.Vec3{X: 1, Y: 1, Z: 1}}, 0); ok {
		t.Fatal("laid out a face part without UVs")
	}
	if b.Drawables[0].Parts[0].Material.OcclusionTexture != nil {
		t.Error("changed the face anyway")
	}
}

func TestFaceShadowFromFaceFollowsTheFace(t *testing.T) {
	// A face quad whose map holds 200 on its left half's texels and 40 at their mirrors, and a decal quad lying on it.
	face := faceShadowSurface{
		world: [][3]float64{{-1, 0, 0}, {1, 0, 0}, {1, 1, 0}, {-1, 1, 0}},
		uvs:   []math3d.Vec2{{X: 0.05, Y: 0.9}, {X: 0.45, Y: 0.9}, {X: 0.45, Y: 0.1}, {X: 0.05, Y: 0.1}},
		idx:   []uint32{0, 1, 2, 0, 2, 3},
	}
	fm := image.NewGray(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			fm.Pix[y*32+x] = map[bool]uint8{true: 200, false: 40}[x < 16]
		}
	}
	pos := [][3]float64{{-0.5, 0.2, 0.01}, {0.5, 0.2, 0.01}, {0.5, 0.8, 0.01}, {-0.5, 0.8, 0.01}}
	uvs := []math3d.Vec2{{X: 0.1, Y: 0.8}, {X: 0.4, Y: 0.8}, {X: 0.4, Y: 0.2}, {X: 0.1, Y: 0.2}}
	mp := faceShadowFromFace(16, 16, []uint32{0, 1, 2, 0, 2, 3}, uvs, pos, []faceShadowSurface{face}, fm)
	if r, l := mp.GrayAt(4, 8).Y, mp.GrayAt(11, 8).Y; r != 200 || l != 40 {
		t.Errorf("decal thresholds %d on the right and %d on the left, want the face's 200 and 40", r, l)
	}
}

func TestTemplateHeadShapeIsRoundAboutTheSkull(t *testing.T) {
	// A head 0.16 wide and 0.2 deep about (0.01, 1.5, -0.02), with a crown above the top and a neck below the chin that stay out of the measure.
	var skin [][3]float64
	for k := range 36 {
		a := 2 * math.Pi * float64(k) / 36
		for _, y := range []float64{1.42, 1.5, 1.58} {
			skin = append(skin, [3]float64{0.01 + 0.08*math.Sin(a), y, -0.02 + 0.1*math.Cos(a)})
		}
	}
	skin = append(skin, [3]float64{0.3, 1.7, 0}, [3]float64{-0.3, 1.3, 0})
	h, ok := templateHeadShape(skin, 1.4, 1.6, math3d.Vec3{Z: 1})
	if !ok {
		t.Fatal("no head")
	}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }
	if !near(h.center.X, 0.01) || !near(h.center.Y, 1.5) || !near(h.center.Z, -0.02) || !near(h.radii.X, 0.08) || !near(h.radii.Z, 0.08) || !near(h.radii.Y, 0.1) || h.facing != (math3d.Vec3{Z: 1}) {
		t.Errorf("head %+v", h)
	}
	if _, ok := templateHeadShape(skin, 1.8, 1.9, math3d.Vec3{Z: 1}); ok {
		t.Error("measured a head with no skin between the chin and the top")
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
	look := toonPresets[toonFace]
	look.Outline = &ToonOutline{Color: "#000000", Width: 0.5}
	mat := func(name string, tex *scenemodel.Texture, outline bool) scenemodel.Material {
		m := scenemodel.Material{Name: name, BaseColorTexture: tex}
		l := look
		if !outline {
			l.Outline = nil
		}
		l.apply(&m)
		return m
	}
	root := scene3d.NewNode("root")
	n := scene3d.NewNode(facePartsName)
	_ = root.AddChild(n)
	dd := &scenemodel.Drawable{Node: n, Object: "body", Parts: []scenemodel.Part{
		{Mesh: front, MeshID: 1, MaterialID: 1, Material: mat(facePartsSkinFront, skinTex, false)},
		{Mesh: side, MeshID: 2, MaterialID: 2, Material: mat(facePartsSkin, skinTex, true)},
		{Mesh: iris, MeshID: 3, MaterialID: 3, Material: mat(facePartsName+"Iris", atlas, false)},
	}}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{dd}, Objects: map[string]*scene3d.Node{"body": n}}
	var skin [][3]float64
	for _, p := range append(slices.Clone(front.Positions), side.Positions...) {
		skin = append(skin, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
	}
	templateFaceShadow(b, dd, skin, 1.44, 1.56, look)

	fm, sm, im := dd.Parts[0].Material, dd.Parts[1].Material, dd.Parts[2].Material
	if fm.Toon.FaceShadow.Map == nil || fm.Toon.FaceShadow.Map != sm.Toon.FaceShadow.Map || fm.OcclusionStrength != 0 {
		t.Fatal("the skin's parts want one face shadow map at strength 0")
	}
	if got := fm.Toon.FaceShadow; got.Node != toonFaceShadowNode || got.Forward != (math3d.Vec3{Z: 1}) || got.Right != (math3d.Vec3{X: -1}) {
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
