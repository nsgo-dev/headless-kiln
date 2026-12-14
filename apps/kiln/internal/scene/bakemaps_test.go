package scene

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestParseBakeMaps(t *testing.T) {
	def, err := ParseBakeMaps("")
	if err != nil {
		t.Fatalf("empty spec: %v", err)
	}
	if !def.Normal || !def.AO || !def.ORM || !def.BaseColor || def.Cavity || def.Curvature || def.Thickness || def.BentNormal || def.Position || def.MaterialID || def.Height || def.ObjectNormal || def.WorldNormal || def.Emissive || def.Opacity || def.Combined || def.DiffuseLight || def.Shadow {
		t.Fatalf("unexpected default map set: %+v", def)
	}
	all, err := ParseBakeMaps("all")
	if err != nil {
		t.Fatalf("all spec: %v", err)
	}
	if len(all.Names()) != 18 {
		t.Fatalf("expected 18 maps for all, got %v", all.Names())
	}
	if _, err := ParseBakeMaps("normal,bogus"); err == nil {
		t.Fatal("expected error for unknown map name")
	}
}

// makeBoxBuilt creates a single-box built scene with optional subdivided geometry and material.
func makeBoxBuilt(name string, halfW, halfH, halfD float32, mat scenemodel.Material) *scenemodel.Built {
	m := makeUnitBoxMesh(halfW, halfH, halfD)
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:       m,
				MeshID:     1,
				Material:   mat,
				MaterialID: 1,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func makeUnitBoxMesh(hx, hy, hz float32) render3d.Mesh {
	type face struct {
		n math3d.Vec3
		v [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: hz}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: hz}, {X: -hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: hz}, {X: -hx, Y: -hy, Z: hz}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: hz}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0}}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for k := range 4 {
			m.Positions = append(m.Positions, f.v[k])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[k])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func TestBakeMapsProjectionAndDeterminism(t *testing.T) {
	// High-poly: main box + raised metallic boss on top (+Y) creating crevices, height variation, and material contrast.
	baseMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.2, Z: 0.15, W: 1},
		Roughness: 0.75,
		Metallic:  0.05,
	}
	bossMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.9, Y: 0.85, Z: 0.3, W: 1},
		Roughness: 0.2,
		Metallic:  0.95,
	}

	// Add a raised beveled/tilted boss on top face (+Y) to create sharp normal/height/AO/material detail.
	// Keep the main body un-shrunk so it matches the low-poly box closely like a real high/low pair.
	high := makeBoxBuilt("body", 0.5, 0.5, 0.5, baseMat)
	bossNode := scene3d.NewNode("boss")
	bossNode.SetPosition(math3d.Vec3{Y: 0.52})
	bossNode.SetRotation(math3d.QuatFromEuler(0.15, 0.25, 0.1))
	_ = high.Layers["main"].AddChild(bossNode)
	high.Objects["boss"] = bossNode
	high.Drawables = append(high.Drawables, &scenemodel.Drawable{
		Node:   bossNode,
		Object: "boss",
		Parts: []scenemodel.Part{{
			Mesh:       makeUnitBoxMesh(0.2, 0.04, 0.2),
			MeshID:     2,
			Material:   bossMat,
			MaterialID: 2,
		}},
	})

	// Low-poly: simple unwrapped box matching the outer bounds.
	makeLow := func() *scenemodel.Built {
		low := makeBoxBuilt("low", 0.5, 0.5, 0.5, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
		if _, err := ApplyMeshModifiers(low, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: 128, UnwrapAtlasMax: 256}); err != nil {
			t.Fatalf("unwrap low: %v", err)
		}
		return low
	}

	opts := BakeMapsOptions{
		Size:       128,
		Maps:       AllBakeMaps,
		AA:         2,
		CageOffset: 0.12,
		MaxRayDist: 0.25,
		AOSamples:  16,
		Name:       "box_test",
	}

	low1 := makeLow()
	res1, err := BakeMaps(high, low1, opts)
	if err != nil {
		t.Fatalf("BakeMaps run 1: %v", err)
	}
	if res1.RayHitRate < 0.98 {
		t.Fatalf("expected rayHitRate >= 0.98, got %.4f (misses=%d, covered=%d)", res1.RayHitRate, res1.Misses, res1.Covered)
	}
	if res1.UVCoverage <= 0.1 {
		t.Fatalf("expected non-trivial UV coverage, got %.4f", res1.UVCoverage)
	}

	// Check every requested map was produced with exact dimensions.
	for _, name := range AllBakeMaps.Names() {
		img := res1.Images[name]
		if img == nil {
			t.Fatalf("missing baked image %q", name)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("map %q unexpected size %v", name, img.Bounds())
		}
	}

	// Verify AO has real crevice contrast (not all 255 and not all 0).
	aoImg := res1.Images["ao"]
	minAO, maxAO := uint8(255), uint8(0)
	for i := 0; i < len(aoImg.Pix); i += 4 {
		v := aoImg.Pix[i]
		if v < minAO {
			minAO = v
		}
		if v > maxAO {
			maxAO = v
		}
	}
	if minAO >= 200 || maxAO <= 220 {
		t.Fatalf("expected AO crevice contrast, got min=%d max=%d", minAO, maxAO)
	}

	// Verify Normal map has non-flat detail (pixels deviating from (128, 128, 255)).
	nrmImg := res1.Images["normal"]
	nonFlat := 0
	for i := 0; i < len(nrmImg.Pix); i += 4 {
		if nrmImg.Pix[i] < 120 || nrmImg.Pix[i] > 136 || nrmImg.Pix[i+1] < 120 || nrmImg.Pix[i+1] > 136 {
			nonFlat++
		}
	}
	if nonFlat < 50 {
		t.Fatalf("expected non-trivial tangent-space normal detail, got only %d tilted texels", nonFlat)
	}

	// Verify Height map has both elevated (>135) and baseline (~128) texels.
	hImg := res1.Images["height"]
	maxH := uint8(0)
	for i := 0; i < len(hImg.Pix); i += 4 {
		if hImg.Pix[i] > maxH {
			maxH = hImg.Pix[i]
		}
	}
	if maxH <= 140 {
		t.Fatalf("expected raised boss to elevate height map above 140, got max=%d", maxH)
	}

	// Verify ORM packs both low-metallic body and high-metallic boss.
	ormImg := res1.Images["orm"]
	minM, maxM := uint8(255), uint8(0)
	for i := 0; i < len(ormImg.Pix); i += 4 {
		mVal := ormImg.Pix[i+2] // B = metallic
		if mVal < minM {
			minM = mVal
		}
		if mVal > maxM {
			maxM = mVal
		}
	}
	if minM > 40 || maxM < 200 {
		t.Fatalf("expected ORM metallic transfer contrast, got min=%d max=%d", minM, maxM)
	}

	// Verify material bindings on low1: shared ORM texture for OcclusionTexture & MetallicRoughnessTexture.
	pMat := low1.Drawables[0].Parts[0].Material
	if pMat.NormalTexture == nil || pMat.BaseColorTexture == nil || pMat.MetallicRoughnessTexture == nil || pMat.OcclusionTexture == nil {
		t.Fatal("expected NormalTexture, BaseColorTexture, MetallicRoughnessTexture, and OcclusionTexture to be bound")
	}
	if pMat.MetallicRoughnessTexture != pMat.OcclusionTexture {
		t.Fatal("expected OcclusionTexture and MetallicRoughnessTexture to share the packed ORM texture")
	}

	// Determinism: run a second time and compare every map byte-for-byte.
	low2 := makeLow()
	res2, err := BakeMaps(high, low2, opts)
	if err != nil {
		t.Fatalf("BakeMaps run 2: %v", err)
	}
	for _, name := range AllBakeMaps.Names() {
		if !bytes.Equal(res1.Images[name].Pix, res2.Images[name].Pix) {
			t.Fatalf("non-deterministic output for map %q", name)
		}
	}
}

func TestBakeMapsTextureTransfer(t *testing.T) {
	// High-poly box with a 2-tone BaseColorTexture (left red, right blue).
	texImg := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if x < 8 {
				texImg.SetNRGBA(x, y, color.NRGBA{R: 230, G: 30, B: 30, A: 255})
			} else {
				texImg.SetNRGBA(x, y, color.NRGBA{R: 30, G: 40, B: 230, A: 255})
			}
		}
	}
	highMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		BaseColorTexture: &scenemodel.Texture{
			Name:  "split",
			Image: texImg,
		},
		Roughness: 0.4,
		Metallic:  0.1,
	}
	high := makeBoxBuilt("tex_high", 0.5, 0.5, 0.5, highMat)
	low := makeBoxBuilt("tex_low", 0.5, 0.5, 0.5, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
	if _, err := ApplyMeshModifiers(low, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: 64, UnwrapAtlasMax: 128}); err != nil {
		t.Fatalf("unwrap: %v", err)
	}

	res, err := BakeMaps(high, low, BakeMapsOptions{
		Size: 64,
		Maps: BakeMapSet{BaseColor: true},
		AA:   1,
	})
	if err != nil {
		t.Fatalf("BakeMaps: %v", err)
	}
	bc := res.Images["basecolor"]
	hasRed, hasBlue := false, false
	for i := 0; i < len(bc.Pix); i += 4 {
		r, g, b := bc.Pix[i], bc.Pix[i+1], bc.Pix[i+2]
		if r > 180 && g < 80 && b < 80 {
			hasRed = true
		}
		if b > 180 && r < 80 && g < 90 {
			hasBlue = true
		}
	}
	if !hasRed || !hasBlue {
		t.Fatalf("expected both red and blue regions transferred from high-poly BaseColorTexture (hasRed=%v hasBlue=%v)", hasRed, hasBlue)
	}
}

// TestIsValidBakeSize checks that baked maps take every power-of-two side kiln texture takes, 4096 included.
func TestIsValidBakeSize(t *testing.T) {
	for n, want := range map[int]bool{32: false, 64: true, 2048: true, 4096: true, 8192: false, 1000: false} {
		if got := IsValidBakeSize(n); got != want {
			t.Errorf("IsValidBakeSize(%d) = %v, want %v", n, got, want)
		}
	}
}
