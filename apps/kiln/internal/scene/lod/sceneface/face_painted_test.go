package sceneface

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/toon/scenetoonmaterial"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// paintedHeadBuilt is a head as a generator paints one: a sphere of radius 0.1 m about (0, 1.5, 0) whose base colour texture, projected from the front, is skin with two eyes, dark lashes over a blue iris, at u = 0.32 and 0.68, v = 0.45, and a thin mouth line at v = 0.72; a skin's Neck and Head joints stand under it.
func paintedHeadBuilt(t *testing.T) *scenemodel.Built {
	t.Helper()
	const size = 256
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			u, v := (float64(x)+0.5)/size, (float64(y)+0.5)/size
			c := color.RGBA{244, 212, 199, 255}
			for _, eu := range []float64{0.32, 0.68} {
				du, dv := (u-eu)/0.08, (v-0.45)/0.06
				if du*du+dv*dv <= 1 {
					c = color.RGBA{60, 80, 150, 255}
					if dv < -0.4 {
						c = color.RGBA{40, 30, 35, 255}
					}
				}
			}
			if math.Abs(v-0.72) < 0.006 && math.Abs(u-0.5) < 0.07 {
				c = color.RGBA{170, 90, 95, 255}
			}
			img.Set(x, y, c)
		}
	}
	var mesh render3d.Mesh
	const rings, segs = 64, 96
	for r := 0; r <= rings; r++ {
		th := math.Pi * float64(r) / rings
		for s := 0; s <= segs; s++ {
			ph := 2 * math.Pi * float64(s) / segs
			p := math3d.Vec3{X: float32(0.1 * math.Sin(th) * math.Sin(ph)), Y: float32(1.5 + 0.1*math.Cos(th)), Z: float32(0.1 * math.Sin(th) * math.Cos(ph))}
			mesh.Positions = append(mesh.Positions, p)
			mesh.Normals = append(mesh.Normals, p.Sub(math3d.Vec3{Y: 1.5}).Norm())
			mesh.UVs = append(mesh.UVs, math3d.Vec2{X: (p.X + 0.1) / 0.2, Y: (1.6 - p.Y) / 0.2})
		}
	}
	for r := range rings {
		for s := range segs {
			a := uint32(r*(segs+1) + s)
			b, c, d := a+1, a+uint32(segs+1), a+uint32(segs+2)
			mesh.Indices = append(mesh.Indices, a, c, b, b, c, d)
		}
	}
	root := scene3d.NewNode("head")
	neck, head := scene3d.NewNode("Neck"), scene3d.NewNode("Head")
	neck.SetPosition(math3d.Vec3{Y: 1.4})
	head.SetPosition(math3d.Vec3{Y: 0.05})
	if err := root.AddChild(neck); err != nil {
		t.Fatal(err)
	}
	if err := neck.AddChild(head); err != nil {
		t.Fatal(err)
	}
	geo := scene3d.NewNode("geo")
	if err := root.AddChild(geo); err != nil {
		t.Fatal(err)
	}
	return &scenemodel.Built{
		Objects: map[string]*scene3d.Node{"head": root},
		Skins:   []*scenemodel.Skin{{Name: "head", Joints: []*scene3d.Node{neck, head}}},
		Drawables: []*scenemodel.Drawable{{Node: geo, Object: "head", Parts: []scenemodel.Part{{
			Mesh: mesh, MeshID: 1, MaterialID: 1,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.8, BaseColorTexture: &scenemodel.Texture{Image: img}},
		}}}},
		Meshes: 1, Materials: 1,
	}
}

// TestPaintedFaceShapes finds the painted eyes and mouth where the texture puts them, and adds VRM's expressions on a decal over the face, which they move alone: at rest it shows the smile and the patches it draws the eyes and brows with, blink closes its lids, the visemes open its mouth, lookLeft moves the irises toward the character's left, +X, and the decal blends, shades as the toon face under it and carries that look into the .glb.
func TestPaintedFaceShapes(t *testing.T) {
	b := paintedHeadBuilt(t)
	scenefbx.ToonLook{Toon: scenefbx.ToonBands{Bands: 2, Smoothness: 0.05, Threshold: 0.5}}.Apply(&b.Drawables[0].Parts[0].Material)
	reps, lm, err := AddFaceShapes(b, []string{"vrm"})
	if err != nil {
		t.Fatal(err)
	}
	pf := lm.Painted
	if pf == nil {
		t.Fatal("no painted face report")
	}
	near := func(what string, got [2]float64, x, y, tol float64) {
		if math.Abs(got[0]-x) > tol || math.Abs(got[1]-y) > tol {
			t.Errorf("%s at %v, want (%.3f, %.3f)", what, got, x, y)
		}
	}
	near("right eye", pf.EyeRight.Center, -0.036, 1.51, 0.006)
	near("left eye", pf.EyeLeft.Center, 0.036, 1.51, 0.006)
	near("mouth", pf.Mouth.Center, 0, 1.456, 0.004)
	if !pf.Mouth.Measured || math.Abs(pf.EyeLeft.HalfWidth-0.016) > 0.005 {
		t.Errorf("painted face %+v", pf)
	}
	if len(reps) != len(VRMShapeNames) {
		t.Fatalf("%d shapes, want %d", len(reps), len(VRMShapeNames))
	}
	if len(b.Drawables) != 2 || b.Drawables[1].Node.Name != "FaceDecals" {
		t.Fatalf("drawables %d, want the head and its FaceDecals", len(b.Drawables))
	}
	if names := b.Drawables[0].MorphTargetNames(); len(names) != 0 {
		t.Errorf("the head has targets %v; the decal alone should move", names)
	}
	decal := &b.Drawables[1].Parts[0]
	ps := decal.Mesh.Positions
	area := 0.0
	for i := 0; i+2 < len(decal.Mesh.Indices); i += 3 {
		a, bb, c := ps[decal.Mesh.Indices[i]], ps[decal.Mesh.Indices[i+1]], ps[decal.Mesh.Indices[i+2]]
		area += float64(bb.Sub(a).Cross(c.Sub(a)).Len()) / 2
	}
	if area < 1e-4 {
		t.Errorf("the decal covers %.3g m² at rest, want its eye, brow and mouth patches", area)
	}
	byName := map[string]scenecore3.AddedShape{}
	for _, r := range reps {
		byName[r.Name] = r
	}
	for _, name := range []string{"blink", "happy", "aa", "angry", "sad", "surprised", "lookUp", "lookDown"} {
		if byName[name].Vertices == 0 {
			t.Errorf("%s moves nothing", name)
		}
	}
	names := b.Drawables[1].MorphTargetNames()
	if len(names) != len(VRMShapeNames) {
		t.Fatalf("the decal has targets %v", names)
	}
	weights := make([]float32, len(names))
	weights[b.Drawables[1].MorphTargetIndex("lookLeft")] = 1
	if err := b.Drawables[1].SetMorphWeights(weights); err != nil {
		t.Fatal(err)
	}
	posed, _ := b.Drawables[1].PosedMesh(0)
	right := 0
	for v := range ps {
		if d := posed.Positions[v].Sub(ps[v]); d.X > 1e-5 {
			right++
		} else if d.X < -1e-5 {
			t.Fatalf("lookLeft moves vertex %d toward -X", v)
		}
	}
	if right == 0 {
		t.Error("lookLeft moves no iris")
	}

	// The decal draws from a base colour texture, which MToon reads, not from vertex colours, which it ignores; the texture is drawn finer than the head's own, at a resolution the face's size sets.
	tex := decal.Material.BaseColorTexture
	if tex == nil || len(decal.Mesh.UVs) != len(ps) || len(decal.VertexColors) != 0 {
		t.Fatalf("decal texture %v, %d UVs for %d vertices, %d vertex colours", tex != nil, len(decal.Mesh.UVs), len(ps), len(decal.VertexColors))
	}
	if h := tex.Image.Bounds().Dy(); h < 256 {
		t.Errorf("decal texture %v, want one drawn at the face's resolution", tex.Image.Bounds())
	}
	if decal.Material.AlphaMode != render3d.AlphaBlend || decal.Material.Shading != scenemodel.MaterialToon || decal.Material.HasOutline() {
		t.Errorf("decal material alpha %v, shading %v, outline %v; want it blended and toon shaded as the face, unoutlined", decal.Material.AlphaMode, decal.Material.Shading, decal.Material.HasOutline())
	}
	glb, err := scenetoonmaterial.EncodeGLBToon(b, nil, func() ([]byte, error) { return sceneexportglb.EncodeGLBFull(b, nil) })
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := scenelod.GlbParts(glb)
	if err != nil {
		t.Fatal(err)
	}
	type material struct {
		Name      string `json:"name"`
		AlphaMode string `json:"alphaMode"`
		PBR       struct {
			BaseColorTexture *struct{} `json:"baseColorTexture"`
		} `json:"pbrMetallicRoughness"`
		Extras struct {
			Toon *scenefbx.ToonLook `json:"kilnToon"`
		} `json:"extras"`
		Extensions struct {
			MToon *struct {
				Mode string `json:"outlineWidthMode"`
			} `json:"VRMC_materials_mtoon"`
		} `json:"extensions"`
	}
	decalMaterial := func(doc map[string]json.RawMessage) *material {
		var mats []material
		if err := json.Unmarshal(doc["materials"], &mats); err != nil {
			t.Fatal(err)
		}
		for i := range mats {
			if mats[i].Name == "FaceDecals" {
				return &mats[i]
			}
		}
		t.Fatal("no FaceDecals material in the file")
		return nil
	}
	// The .glb carries the decal's alpha and toon look as the .vrm does.
	if m := decalMaterial(doc); m.AlphaMode != "BLEND" || m.PBR.BaseColorTexture == nil || m.Extras.Toon == nil || m.Extras.Toon.Part != "face" || m.Extensions.MToon == nil {
		t.Errorf("FaceDecals material in the .glb: alpha %q, texture %v, look %+v, MToon %v", m.AlphaMode, m.PBR.BaseColorTexture != nil, m.Extras.Toon, m.Extensions.MToon != nil)
	}
	// As from a loaded .glb, whose materials kiln vrm may not find by name, the VRM gives the decal no outline.
	if _, err := addMToon(doc, nil, scenelod.DefaultMToonLook); err != nil {
		t.Fatal(err)
	}
	if m := decalMaterial(doc); m.AlphaMode != "BLEND" || m.Extensions.MToon == nil || m.Extensions.MToon.Mode != "none" {
		t.Errorf("FaceDecals material in the .vrm: alpha %q, MToon %+v", m.AlphaMode, m.Extensions.MToon)
	}
}

// TestPaintedFaceDecalDepth places the closed lids and the open mouth on the face's surface: no vertex stands more than a few millimetres off the face in front of it, as a lid's corner under hair or a mouth opened below the neck joint once did.
func TestPaintedFaceDecalDepth(t *testing.T) {
	f, err := FindPaintedFace(paintedHeadBuilt(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, st := range map[string]decalState{
		"blink": vrmExpressions()["blink"],
		"aa":    vrmExpressions()["aa"],
	} {
		worst := 0.0
		for _, p := range f.newDecal().World(st) {
			at, ok := f.R.At(p[0], p[1])
			if !ok || !f.Surface[at] {
				continue
			}
			worst = max(worst, p[2]-f.R.Depth[at])
		}
		if worst > f.lift+f.tol {
			t.Errorf("%s: a decal vertex stands %.4f m in front of the face, lift %.4f", name, worst, f.lift)
		}
	}
}

// TestPaintedFaceNeedsSkin refuses a head with no skin-coloured front, such as an untextured grey model.
func TestPaintedFaceNeedsSkin(t *testing.T) {
	b := paintedHeadBuilt(t)
	if !HasPaintedFace(b) {
		t.Error("the painted head has no painted face")
	}
	b.Drawables[0].Parts[0].Material.BaseColorTexture = nil
	b.Drawables[0].Parts[0].Material.BaseColor = math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
	if _, _, err := AddFaceShapes(b, []string{"vrm"}); err == nil || HasPaintedFace(b) {
		t.Error("a grey head gave a painted face")
	}
}

// TestPaintedFaceDecalWithARKit has the ARKit and viseme shapes, given with vrm, close the decal's lids and open its mouth as the vrm preset does, beside moving the face: eyeBlinkLeft closes the character's left eye alone, jawOpen and viseme_aa open the mouth, and mouthSmileLeft lifts the left corner more than the right.
func TestPaintedFaceDecalWithARKit(t *testing.T) {
	b := paintedHeadBuilt(t)
	if _, _, err := AddFaceShapes(b, []string{"vrm", "arkit", "visemes"}); err != nil {
		t.Fatal(err)
	}
	dd := b.Drawables[1]
	if dd.Node.Name != "FaceDecals" {
		t.Fatalf("drawable 1 is %q, want FaceDecals", dd.Node.Name)
	}
	if n := len(dd.MorphTargetNames()); n != len(VRMShapeNames)+len(scenecore1.ARKitShapeNames)+len(scenecore1.VisemeShapeNames) {
		t.Fatalf("the decal has %d targets", n)
	}
	rest := dd.Parts[0].Mesh.Positions
	posed := func(w map[string]float32) []math3d.Vec3 {
		t.Helper()
		weights := make([]float32, len(dd.MorphTargetNames()))
		for name, v := range w {
			weights[dd.MorphTargetIndex(name)] = v
		}
		if err := dd.SetMorphWeights(weights); err != nil {
			t.Fatal(err)
		}
		m, _ := dd.PosedMesh(0)
		return m.Positions
	}
	// grown is how much area the shape adds to the decal on each side of X = 0: the lids and the mouth opening lie folded flat at rest and open only as the decal's own shapes move them, not as it rides the face moving under it.
	idx := dd.Parts[0].Mesh.Indices
	area := func(ps []math3d.Vec3) (left, right float64) {
		for i := 0; i+2 < len(idx); i += 3 {
			a, b, c := ps[idx[i]], ps[idx[i+1]], ps[idx[i+2]]
			s := float64(b.Sub(a).Cross(c.Sub(a)).Len()) / 2
			if rest[idx[i]].X > 0 {
				left += s
			} else {
				right += s
			}
		}
		return left, right
	}
	restL, restR := area(rest)
	grown := func(w map[string]float32) (left, right float64) {
		l, r := area(posed(w))
		return l - restL, r - restR
	}
	// The vrm preset's own shapes are the measure.
	vrmL, _ := grown(map[string]float32{"blinkLeft": 1})
	if l, r := grown(map[string]float32{"eyeBlinkLeft": 1}); vrmL <= 0 || l < 0.8*vrmL || r > 0.2*l {
		t.Errorf("eyeBlinkLeft opens %.3g m² of lid on the left, %.3g m² on the right; blinkLeft opens %.3g m²", l, r, vrmL)
	}
	aaL, aaR := grown(map[string]float32{"aa": 1})
	for _, name := range []string{"jawOpen", "viseme_aa"} {
		if l, r := grown(map[string]float32{name: 1}); l+r < 0.5*(aaL+aaR) {
			t.Errorf("%s opens %.3g m² of mouth; aa opens %.3g m²", name, l+r, aaL+aaR)
		}
	}
	smile := posed(map[string]float32{"mouthSmileLeft": 1})
	liftL, liftR := 0.0, 0.0
	for v, p := range smile {
		if dy := float64(p.Y - rest[v].Y); rest[v].Y < 1.47 && rest[v].X > 0.01 {
			liftL = max(liftL, dy)
		} else if rest[v].Y < 1.47 && rest[v].X < -0.01 {
			liftR = max(liftR, dy)
		}
	}
	if liftL <= 1e-4 || liftR > 0.5*liftL {
		t.Errorf("mouthSmileLeft lifts the mouth's left %.4f m and its right %.4f m", liftL, liftR)
	}
}

// TestPaintedFaceLidsLeaveCorners keeps the lids off what lies past an eye's outer corner but its lashes, such as hair painted beside it or the ear, and stops them a little past the corners when no lashes reach further; past the inner corner, toward the nose, they cover the skin, so a closed lid ends there in the skin it is shaded from rather than at the painted eye's edge.
func TestPaintedFaceLidsLeaveCorners(t *testing.T) {
	f, err := FindPaintedFace(paintedHeadBuilt(t))
	if err != nil {
		t.Fatal(err)
	}
	d := f.newDecal()
	sl := luma(f.skinColor)
	for k, ef := range d.frames {
		if ef.lidU1 >= lidReach || -ef.lidU0 >= lidReach {
			t.Errorf("eye %d: lids reach %.2f to %.2f half widths, want them stopped short of %.2f with no lashes past the corners", k, ef.lidU0, ef.lidU1, lidReach)
		}
		for at, in := range d.lidOwn {
			x, y := f.R.World(float64(at%f.R.W), float64(at/f.R.W))
			u := (x - ef.e.Cx) / ef.e.Hw
			if math.Abs(u) <= 1 || math.Abs(u) > lidReach || y >= ef.hi(u) || y <= ef.lo(u) || !d.own[at] {
				continue
			}
			if outer := u*ef.inner < 0; in && outer && !lashLike(f.R.col[at], 0.75*sl) {
				t.Fatalf("eye %d: the lids cover the face at %.2f half widths across, past its outer corner", k, u)
			} else if !in && !outer {
				t.Fatalf("eye %d: the lids leave the skin at %.2f half widths across, past its inner corner", k, u)
			}
		}
	}
}

// TestPaintedFaceDecalShadesAsFace gives the decal the roughness and metalness of the face under each texel, read from the face's metallic-roughness texture and factors, so a patch copied from a slightly metallic face is lit as the face around it is.
func TestPaintedFaceDecalShadesAsFace(t *testing.T) {
	b := paintedHeadBuilt(t)
	mr := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range 16 {
		mr.SetNRGBA(i%4, i/4, color.NRGBA{R: 255, G: 200, B: 40, A: 255})
	}
	m := &b.Drawables[0].Parts[0].Material
	m.MetallicRoughnessTexture, m.Metallic, m.Roughness = &scenemodel.Texture{Image: mr}, 1, 0.5
	if _, _, err := AddFaceShapes(b, []string{"vrm"}); err != nil {
		t.Fatal(err)
	}
	dm := b.Drawables[1].Parts[0].Material
	if dm.MetallicRoughnessTexture == nil || dm.Metallic != 1 || dm.Roughness != 1 {
		t.Fatalf("decal metallic-roughness texture %v, factors %v %v; want the face's under each texel", dm.MetallicRoughnessTexture != nil, dm.Metallic, dm.Roughness)
	}
	img := dm.MetallicRoughnessTexture.Image
	base := dm.BaseColorTexture.Image
	if img.Bounds() != base.Bounds() {
		t.Fatalf("metallic-roughness texture %v, base colour %v; want one layout", img.Bounds(), base.Bounds())
	}
	wantG, wantB := uint8(math.Round(200*0.5)), uint8(40)
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			if _, _, _, a := base.At(x, y).RGBA(); a == 0 {
				continue
			}
			c := img.(*image.NRGBA).NRGBAAt(x, y)
			if absDiff(c.G, wantG) > 1 || absDiff(c.B, wantB) > 1 {
				t.Fatalf("decal texel (%d, %d) roughness %d, metalness %d; the face's are %d and %d", x, y, c.G, c.B, wantG, wantB)
			}
		}
	}
}

func absDiff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

// TestPaintedFaceLidsCoverFlecks closes the lids over a fleck of grey paint in the skin just above an eye, the soft edge of a lash, which they would otherwise leave showing through as a dot when they close.
func TestPaintedFaceLidsCoverFlecks(t *testing.T) {
	b := paintedHeadBuilt(t)
	img := b.Drawables[0].Parts[0].Material.BaseColorTexture.Image.(*image.RGBA)
	// The right eye's top is at v = 0.39 in the texture, Y = 1.522 m; the fleck lies 2 mm above it.
	v, u := 0.38, 0.32
	for dy := range 2 {
		for dx := range 2 {
			img.Set(int(u*256)+dx, int(v*256)+dy, color.RGBA{150, 160, 190, 255})
		}
	}
	f, err := FindPaintedFace(b)
	if err != nil {
		t.Fatal(err)
	}
	d := f.newDecal()
	at, ok := f.R.At(u*0.2-0.1, 1.6-v*0.2-0.001)
	if !ok {
		t.Fatal("the fleck lies off the raster")
	}
	if c := f.R.col[at]; c[2] < c[0] {
		t.Fatalf("raster colour %v at the fleck, want its grey", c)
	}
	if !d.lidOwn[at] {
		t.Error("the lids leave the fleck above the eye showing")
	}
}
