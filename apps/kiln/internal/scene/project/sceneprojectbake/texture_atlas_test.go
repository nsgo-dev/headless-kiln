package sceneprojectbake

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeAtlasTestQuad(xOffset float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: xOffset, Y: 0, Z: 0},
			{X: xOffset + 1, Y: 0, Z: 0},
			{X: xOffset + 1, Y: 1, Z: 0},
			{X: xOffset, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func makeSolidNRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	scenelod.FillNRGBA(img, c)
	return img
}

func makeMixedAtlasScene() *scenemodel.Built {
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)

	n1 := scene3d.NewNode("TexturedPanel")
	_ = layer.AddChild(n1)
	n2 := scene3d.NewNode("GoldTrim")
	n2.SetPosition(math3d.Vec3{X: 2, Y: 0, Z: 0})
	_ = layer.AddChild(n2)
	n3 := scene3d.NewNode("MatteRubber")
	n3.SetPosition(math3d.Vec3{X: 4, Y: 0, Z: 0})
	_ = layer.AddChild(n3)

	// Textured material: 256x256 white baseColor texture tinted by linear (0.5, 0.25, 0.125),
	// tilted normal map, and ORM texture (AO=0.5, Roughness=0.5, Metallic=0.5) multiplied by factors.
	baseTexImg := makeSolidNRGBA(256, 256, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	normTexImg := makeSolidNRGBA(256, 256, color.NRGBA{R: 192, G: 128, B: 220, A: 255})
	ormTexImg := makeSolidNRGBA(256, 256, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	matTextured := scenemodel.Material{
		Name:      "PaintedMetal",
		BaseColor: math3d.Vec4{X: 0.5, Y: 0.25, Z: 0.125, W: 1},
		Roughness: 0.8,
		Metallic:  0.6,
		BaseColorTexture: &scenemodel.Texture{
			Name:    "paint_base.png",
			Image:   baseTexImg,
			Mipmaps: true,
			Sampler: scenelod.DefaultRepeatSampler(),
		},
		NormalTexture: &scenemodel.Texture{
			Name:    "paint_norm.png",
			Image:   normTexImg,
			Mipmaps: true,
			Sampler: scenelod.DefaultRepeatSampler(),
		},
		NormalScale: 1,
		MetallicRoughnessTexture: &scenemodel.Texture{
			Name:    "paint_orm.png",
			Image:   ormTexImg,
			Mipmaps: true,
			Sampler: scenelod.DefaultRepeatSampler(),
		},
		OcclusionTexture: &scenemodel.Texture{
			Name:    "paint_orm.png",
			Image:   ormTexImg,
			Mipmaps: true,
			Sampler: scenelod.DefaultRepeatSampler(),
		},
		OcclusionStrength: 1,
	}

	matGold := scenemodel.Material{
		Name:      "Gold",
		BaseColor: math3d.Vec4{X: 1.0, Y: 0.7, Z: 0.1, W: 1},
		Roughness: 0.2,
		Metallic:  1.0,
	}

	matRubber := scenemodel.Material{
		Name:      "Rubber",
		BaseColor: math3d.Vec4{X: 0.05, Y: 0.05, Z: 0.05, W: 1},
		Roughness: 0.95,
		Metallic:  0.0,
	}

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Node: n1, Object: "TexturedPanel", Parts: []scenemodel.Part{{Mesh: makeAtlasTestQuad(0), MeshID: 1, Material: matTextured, MaterialID: 1}}},
			{Node: n2, Object: "GoldTrim", Parts: []scenemodel.Part{{Mesh: makeAtlasTestQuad(0), MeshID: 2, Material: matGold, MaterialID: 2}}},
			{Node: n3, Object: "MatteRubber", Parts: []scenemodel.Part{{Mesh: makeAtlasTestQuad(0), MeshID: 3, Material: matRubber, MaterialID: 3}}},
		},
		Meshes:    3,
		Materials: 3,
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"TexturedPanel": n1, "GoldTrim": n2, "MatteRubber": n3},
	}
	return b
}

func TestMaterialAtlasMixedTexturedAndSolid(t *testing.T) {
	b := makeMixedAtlasScene()
	res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{
		Size:      256,
		Margin:    4,
		JoinParts: true,
	})
	if err != nil {
		t.Fatalf("BuildMaterialAtlas: %v", err)
	}

	rep := res.Report
	if rep.MaterialsBefore != 3 || rep.MaterialsAfter != 1 {
		t.Fatalf("materials = %d -> %d, want 3 -> 1", rep.MaterialsBefore, rep.MaterialsAfter)
	}
	if rep.DrawCallsBefore != 3 || rep.DrawCallsAfter != 1 {
		t.Fatalf("drawCalls = %d -> %d, want 3 -> 1", rep.DrawCallsBefore, rep.DrawCallsAfter)
	}
	if rep.AtlasSize != 256 || rep.Margin != 4 {
		t.Fatalf("atlasSize=%d margin=%d, want 256, 4", rep.AtlasSize, rep.Margin)
	}
	if !rep.HasNormalAtlas || res.Normal == nil {
		t.Fatalf("expected Normal atlas to be generated")
	}
	if !rep.HasORMAtlas || res.ORM == nil {
		t.Fatalf("expected ORM atlas to be generated")
	}
	if len(rep.Tiles) != 3 {
		t.Fatalf("tiles = %d, want 3", len(rep.Tiles))
	}

	// Verify textured tile is strictly larger than solid-color swatches and no tiles overlap.
	var texTile, goldTile, rubberTile scenelod.AtlasTileRect
	for _, tile := range rep.Tiles {
		if tile.X < rep.Margin || tile.Y < rep.Margin || tile.X+tile.Width+rep.Margin > rep.AtlasSize || tile.Y+tile.Height+rep.Margin > rep.AtlasSize {
			t.Errorf("tile %q out of bounds with margin: %+v", tile.Material, tile)
		}
		switch tile.Material {
		case "PaintedMetal":
			texTile = tile
		case "Gold":
			goldTile = tile
		case "Rubber":
			rubberTile = tile
		}
	}
	if !texTile.Textured || goldTile.Textured || rubberTile.Textured {
		t.Errorf("unexpected textured flags: painted=%v gold=%v rubber=%v", texTile.Textured, goldTile.Textured, rubberTile.Textured)
	}
	if texTile.Width*texTile.Height <= goldTile.Width*goldTile.Height*4 {
		t.Errorf("expected textured tile (%dx%d) to be much larger than solid swatch (%dx%d)", texTile.Width, texTile.Height, goldTile.Width, goldTile.Height)
	}

	// Check no padded rects overlap.
	for i := range rep.Tiles {
		a := rep.Tiles[i]
		for j := i + 1; j < len(rep.Tiles); j++ {
			c := rep.Tiles[j]
			ax0, ay0, ax1, ay1 := a.X-rep.Margin, a.Y-rep.Margin, a.X+a.Width+rep.Margin, a.Y+a.Height+rep.Margin
			cx0, cy0, cx1, cy1 := c.X-rep.Margin, c.Y-rep.Margin, c.X+c.Width+rep.Margin, c.Y+c.Height+rep.Margin
			if ax0 < cx1 && ax1 > cx0 && ay0 < cy1 && ay1 > cy0 {
				t.Errorf("padded tiles %q and %q overlap", a.Material, c.Material)
			}
		}
	}

	// Verify composited pixel values at tile centers.
	paintedBase := res.BaseColor.NRGBAAt(texTile.X+texTile.Width/2, texTile.Y+texTile.Height/2)
	wantPaintedR := scenesculpt.LinearToSRGBByte(0.5)
	wantPaintedG := scenesculpt.LinearToSRGBByte(0.25)
	wantPaintedB := scenesculpt.LinearToSRGBByte(0.125)
	if atlasAbsDiffU8(paintedBase.R, wantPaintedR) > 2 || atlasAbsDiffU8(paintedBase.G, wantPaintedG) > 2 || atlasAbsDiffU8(paintedBase.B, wantPaintedB) > 2 {
		t.Errorf("painted baseColor = %+v, want ~(%d,%d,%d,255)", paintedBase, wantPaintedR, wantPaintedG, wantPaintedB)
	}

	// Verify dilation: margin pixel immediately outside goldTile matches goldTile interior.
	goldCenter := res.BaseColor.NRGBAAt(goldTile.X+goldTile.Width/2, goldTile.Y+goldTile.Height/2)
	goldPad := res.BaseColor.NRGBAAt(goldTile.X-rep.Margin, goldTile.Y-rep.Margin)
	if goldPad != goldCenter {
		t.Errorf("gold edge dilation pixel = %+v, want %+v", goldPad, goldCenter)
	}

	// Verify Normal atlas: solid gold gets flat (128,128,255), painted gets perturbed R > 150.
	goldNorm := res.Normal.NRGBAAt(goldTile.X+goldTile.Width/2, goldTile.Y+goldTile.Height/2)
	if goldNorm != (color.NRGBA{R: 128, G: 128, B: 255, A: 255}) {
		t.Errorf("gold normal = %+v, want flat (128,128,255,255)", goldNorm)
	}
	paintedNorm := res.Normal.NRGBAAt(texTile.X+texTile.Width/2, texTile.Y+texTile.Height/2)
	if paintedNorm.R <= 150 {
		t.Errorf("painted normal = %+v, expected perturbed R > 150", paintedNorm)
	}

	// Verify ORM atlas: R=AO, G=Roughness, B=Metallic.
	goldORM := res.ORM.NRGBAAt(goldTile.X+goldTile.Width/2, goldTile.Y+goldTile.Height/2)
	if goldORM.R != 255 || atlasAbsDiffU8(goldORM.G, scenelod.ClampUnit8(0.2)) > 1 || goldORM.B != 255 {
		t.Errorf("gold ORM = %+v, want (255, ~51, 255, 255)", goldORM)
	}
	rubberORM := res.ORM.NRGBAAt(rubberTile.X+rubberTile.Width/2, rubberTile.Y+rubberTile.Height/2)
	if rubberORM.R != 255 || atlasAbsDiffU8(rubberORM.G, scenelod.ClampUnit8(0.95)) > 1 || rubberORM.B != 0 {
		t.Errorf("rubber ORM = %+v, want (255, ~242, 0, 255)", rubberORM)
	}
	paintedORM := res.ORM.NRGBAAt(texTile.X+texTile.Width/2, texTile.Y+texTile.Height/2)
	// Texture was 128/255 (~0.502) multiplied by factors: AO=0.502, Rough=0.8*0.502=0.402, Metal=0.6*0.502=0.301.
	if atlasAbsDiffU8(paintedORM.R, 128) > 2 || atlasAbsDiffU8(paintedORM.G, scenelod.ClampUnit8(0.402)) > 2 || atlasAbsDiffU8(paintedORM.B, scenelod.ClampUnit8(0.301)) > 2 {
		t.Errorf("painted ORM = %+v, want ~(128, 102, 77, 255)", paintedORM)
	}

	// Verify merged drawable has 1 part with all 12 vertices, valid UVs and tangents.
	if len(b.Drawables) != 1 || len(b.Drawables[0].Parts) != 1 {
		t.Fatalf("expected 1 drawable with 1 merged part, got %d drawables", len(b.Drawables))
	}
	merged := b.Drawables[0].Parts[0]
	if len(merged.Mesh.Positions) != 12 || len(merged.Mesh.UVs) != 12 || len(merged.Mesh.Tangents) != 12 {
		t.Fatalf("merged mesh verts=%d uvs=%d tangents=%d, want 12 each", len(merged.Mesh.Positions), len(merged.Mesh.UVs), len(merged.Mesh.Tangents))
	}
	for i, uv := range merged.Mesh.UVs {
		if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
			t.Errorf("vertex %d UV out of [0,1]: %+v", i, uv)
		}
	}
}

func TestMaterialAtlasUniformScalarsOmitsORMAndNormal(t *testing.T) {
	root := scene3d.NewNode("root")
	n1 := scene3d.NewNode("Red")
	n2 := scene3d.NewNode("Blue")
	_ = root.AddChild(n1)
	_ = root.AddChild(n2)

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Node: n1, Object: "Red", Parts: []scenemodel.Part{{Mesh: makeAtlasTestQuad(0), MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "Red", BaseColor: math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}, Roughness: 0.4, Metallic: 0.1}}}},
			{Node: n2, Object: "Blue", Parts: []scenemodel.Part{{Mesh: makeAtlasTestQuad(2), MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "Blue", BaseColor: math3d.Vec4{X: 0, Y: 0, Z: 1, W: 1}, Roughness: 0.4, Metallic: 0.1}}}},
		},
		Meshes:    2,
		Materials: 2,
	}

	res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 128, Margin: 2, JoinParts: true})
	if err != nil {
		t.Fatalf("BuildMaterialAtlas: %v", err)
	}
	if res.Report.HasNormalAtlas || res.Normal != nil {
		t.Errorf("expected no normal atlas")
	}
	if res.Report.HasORMAtlas || res.ORM != nil {
		t.Errorf("expected no ORM atlas when scalar roughness and metallic are identical")
	}
	mat := b.Drawables[0].Parts[0].Material
	if math.Abs(float64(mat.Roughness-0.4)) > 1e-5 || math.Abs(float64(mat.Metallic-0.1)) > 1e-5 {
		t.Errorf("combined scalar roughness/metallic = (%.3f, %.3f), want (0.4, 0.1)", mat.Roughness, mat.Metallic)
	}
}

func TestMaterialAtlasDeterminismAndJoinPartsFalse(t *testing.T) {
	b1 := makeMixedAtlasScene()
	b2 := makeMixedAtlasScene()

	r1, err := sceneperf.BuildMaterialAtlas(b1, scenelod.MaterialAtlasOptions{Size: 256, Margin: 4, JoinParts: false})
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	r2, err := sceneperf.BuildMaterialAtlas(b2, scenelod.MaterialAtlasOptions{Size: 256, Margin: 4, JoinParts: false})
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}

	if r1.Report.DrawCallsAfter != 3 || r1.Report.MaterialsAfter != 1 {
		t.Fatalf("JoinParts=false: drawCalls=%d materials=%d, want 3, 1", r1.Report.DrawCallsAfter, r1.Report.MaterialsAfter)
	}
	if !bytes.Equal(r1.BaseColor.Pix, r2.BaseColor.Pix) {
		t.Errorf("basecolor atlas pixels are not deterministic")
	}
	if !bytes.Equal(r1.Normal.Pix, r2.Normal.Pix) {
		t.Errorf("normal atlas pixels are not deterministic")
	}
	if !bytes.Equal(r1.ORM.Pix, r2.ORM.Pix) {
		t.Errorf("ORM atlas pixels are not deterministic")
	}
	for i := range r1.Report.Tiles {
		if r1.Report.Tiles[i] != r2.Report.Tiles[i] {
			t.Errorf("tile %d differs: %+v vs %+v", i, r1.Report.Tiles[i], r2.Report.Tiles[i])
		}
	}
}

func TestTextureAtlasWrapUVAndSynthesizeMissingUVs(t *testing.T) {
	cases := [][2]float64{
		{0.0, 0.0},
		{0.5, 0.5},
		{1.0, 1.0},
		{1.25, 0.25},
		{2.0, 1.0},
		{-0.25, 0.75},
	}
	for _, tc := range cases {
		got := scenelod.WrapUnitUV(tc[0])
		if math.Abs(got-tc[1]) > 1e-9 {
			t.Errorf("wrapUnitUV(%v) = %v, want %v", tc[0], got, tc[1])
		}
	}

	// Verify parts without UVs get synthesized UVs and join cleanly with UV'd parts.
	root := scene3d.NewNode("root")
	n1 := scene3d.NewNode("WithUV")
	n2 := scene3d.NewNode("NoUV")
	_ = root.AddChild(n1)
	_ = root.AddChild(n2)

	mNoUV := makeAtlasTestQuad(2)
	mNoUV.UVs = nil

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Node: n1, Object: "WithUV", Parts: []scenemodel.Part{{Mesh: makeAtlasTestQuad(0), MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "A", BaseColor: math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}, Roughness: 0.5}}}},
			{Node: n2, Object: "NoUV", Parts: []scenemodel.Part{{Mesh: mNoUV, MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "B", BaseColor: math3d.Vec4{X: 0, Y: 1, Z: 0, W: 1}, Roughness: 0.5}}}},
		},
		Meshes:    2,
		Materials: 2,
	}

	res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 128, Margin: 2, JoinParts: true})
	if err != nil {
		t.Fatalf("BuildMaterialAtlas: %v", err)
	}
	if res.Report.DrawCallsAfter != 1 || res.Report.MaterialsAfter != 1 {
		t.Fatalf("expected 1 draw call and 1 material after synthesizing missing UVs, got draws=%d mats=%d", res.Report.DrawCallsAfter, res.Report.MaterialsAfter)
	}
}

func atlasAbsDiffU8(a, b uint8) int {
	d := int(a) - int(b)
	if d < 0 {
		return -d
	}
	return d
}
