package scene

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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

// TestPaintedFaceShapes finds the painted eyes and mouth where the texture puts them, and adds VRM's expressions: blink closes lids, a decal folded away to nothing at rest, over both eyes and moves nothing of the head, the visemes open the mouth decal, and lookLeft moves the irises toward the character's left, +X.
func TestPaintedFaceShapes(t *testing.T) {
	b := paintedHeadBuilt(t)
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
	decal := &b.Drawables[1].Parts[0]
	// At rest every lid row lies on the eye's edge: the decal draws nothing.
	area := 0.0
	ps := decal.Mesh.Positions
	for i := 0; i+2 < len(decal.Mesh.Indices); i += 3 {
		a, bb, c := ps[decal.Mesh.Indices[i]], ps[decal.Mesh.Indices[i+1]], ps[decal.Mesh.Indices[i+2]]
		area += float64(bb.Sub(a).Cross(c.Sub(a)).Len()) / 2
	}
	if area > 1e-9 {
		t.Errorf("the decal covers %.3g m² at rest", area)
	}
	byName := map[string]AddedShape{}
	for _, r := range reps {
		byName[r.Name] = r
	}
	lid := (lidCols + 1) * (lidRows + 1)
	if got := byName["blink"].Vertices; got != 4*lid-4*(lidCols+1) {
		t.Errorf("blink moves %d vertices, want every lid vertex off the fixed edges, %d", got, 4*lid-4*(lidCols+1))
	}
	if got := byName["aa"].Vertices; got == 0 {
		t.Error("aa opens nothing")
	}
	names := b.Drawables[0].MorphTargetNames()
	if len(names) != len(VRMShapeNames) {
		t.Fatalf("the head has targets %v", names)
	}
	weights := make([]float32, len(names))
	weights[b.Drawables[0].MorphTargetIndex("lookLeft")] = 1
	if err := b.Drawables[0].SetMorphWeights(weights); err != nil {
		t.Fatal(err)
	}
	posed, _ := b.Drawables[0].PosedMesh(0)
	base := b.Drawables[0].Parts[0].Mesh.Positions
	right := 0
	for v := range base {
		if d := posed.Positions[v].Sub(base[v]); d.X > 1e-4 {
			right++
		} else if d.X < -1e-4 {
			t.Fatalf("lookLeft moves vertex %d toward -X", v)
		}
	}
	if right == 0 {
		t.Error("lookLeft moves no iris")
	}

	// The decal draws from a base colour texture, which MToon reads, not from vertex colours, which it ignores, and the VRM gives it no outline.
	if decal.Material.BaseColorTexture == nil || len(decal.Mesh.UVs) != len(ps) || len(decal.VertexColors) != 0 {
		t.Errorf("decal texture %v, %d UVs for %d vertices, %d vertex colours", decal.Material.BaseColorTexture != nil, len(decal.Mesh.UVs), len(ps), len(decal.VertexColors))
	}
	glb, err := EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := glbParts(glb)
	if err != nil {
		t.Fatal(err)
	}
	// As from a loaded .glb, whose materials kiln vrm may not find by name.
	if _, err := addMToon(doc, nil, DefaultMToonLook); err != nil {
		t.Fatal(err)
	}
	var mats []struct {
		Name string `json:"name"`
		PBR  struct {
			BaseColorTexture *struct{} `json:"baseColorTexture"`
		} `json:"pbrMetallicRoughness"`
		Extensions struct {
			MToon struct {
				Mode string `json:"outlineWidthMode"`
			} `json:"VRMC_materials_mtoon"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal(doc["materials"], &mats); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range mats {
		if m.Name == "FaceDecals" {
			found = true
			if m.PBR.BaseColorTexture == nil || m.Extensions.MToon.Mode != "none" {
				t.Errorf("FaceDecals material: texture %v, outline %q", m.PBR.BaseColorTexture != nil, m.Extensions.MToon.Mode)
			}
		} else if m.Extensions.MToon.Mode != "worldCoordinates" {
			t.Errorf("material %s outline %q", m.Name, m.Extensions.MToon.Mode)
		}
	}
	if !found {
		t.Error("no FaceDecals material in the file")
	}
}

// TestPaintedFaceDecalDepth places the closed lids and the open mouth on the face's surface: no vertex stands more than a few millimetres off the face in front of it, as a lid's corner under hair or a mouth opened below the neck joint once did.
func TestPaintedFaceDecalDepth(t *testing.T) {
	f, err := findPaintedFace(paintedHeadBuilt(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, st := range map[string]decalState{
		"blink": {lids: [2]lidState{{1, 0.3, -0.25}, {1, 0.3, -0.25}}},
		"aa":    {mouth: mouthState{0.35, 0.65, 1.0, 0}},
	} {
		worst := 0.0
		for _, p := range f.decalWorld(st) {
			at, ok := f.r.at(p[0], p[1])
			if !ok || !f.surface[at] {
				continue
			}
			worst = max(worst, p[2]-f.r.depth[at])
		}
		if worst > f.lift+f.tol {
			t.Errorf("%s: a decal vertex stands %.4f m in front of the face, lift %.4f", name, worst, f.lift)
		}
	}
}

// TestPaintedFaceNeedsSkin refuses a head with no skin-coloured front, such as an untextured grey model.
func TestPaintedFaceNeedsSkin(t *testing.T) {
	b := paintedHeadBuilt(t)
	b.Drawables[0].Parts[0].Material.BaseColorTexture = nil
	b.Drawables[0].Parts[0].Material.BaseColor = math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
	if _, _, err := AddFaceShapes(b, []string{"vrm"}); err == nil {
		t.Error("a grey head gave a painted face")
	}
}
