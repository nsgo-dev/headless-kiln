package authorsolidify

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func swatMakeTrianglePart(offsetX float32, meshID, matID uint32, mat scenemodel.Material) scenemodel.Part {
	return scenemodel.Part{
		MeshID:     meshID,
		MaterialID: matID,
		Material:   mat,
		Mesh: render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: offsetX, Y: 0, Z: 0},
				{X: offsetX + 1, Y: 0, Z: 0},
				{X: offsetX + 0.5, Y: 1, Z: 0},
			},
			Normals: []math3d.Vec3{
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
			},
			UVs: []math3d.Vec2{
				{X: 0, Y: 0},
				{X: 1, Y: 0},
				{X: 0.5, Y: 1},
			},
			Indices: []uint32{0, 1, 2},
		},
	}
}

func swatBuildFourMaterialScene() (*scenemodel.Built, []scenemodel.Material) {
	mats := []scenemodel.Material{
		{
			Name:      "matte_red_wood",
			BaseColor: math3d.Vec4{X: 0.6, Y: 0.1, Z: 0.05, W: 1},
			Metallic:  0.0,
			Roughness: 0.85,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		{
			Name:      "shiny_gold_metal",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.72, Z: 0.15, W: 1},
			Metallic:  1.0,
			Roughness: 0.15,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		{
			Name:      "glowing_cyan_crystal",
			BaseColor: math3d.Vec4{X: 0.05, Y: 0.85, Z: 0.95, W: 1},
			Metallic:  0.1,
			Roughness: 0.2,
			Emissive:  math3d.Vec3{X: 0.0, Y: 0.8, Z: 1.0},
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		{
			Name:      "rough_stone",
			BaseColor: math3d.Vec4{X: 0.35, Y: 0.35, Z: 0.38, W: 1},
			Metallic:  0.0,
			Roughness: 0.95,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
	}

	parts := make([]scenemodel.Part, len(mats))
	for i, m := range mats {
		parts[i] = swatMakeTrianglePart(float32(i)*2.0, uint32(i+1), uint32(i+1), m)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	node.SetParent(root, false)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "prop",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(mats),
	}
	return built, mats
}

func swatDecodeDocImage(t *testing.T, doc *gltf.Document, ref *gltf.TextureRef) *image.NRGBA {
	t.Helper()
	if ref == nil {
		t.Fatal("expected non-nil TextureRef")
	}
	if ref.TextureIndex < 0 || ref.TextureIndex >= len(doc.Textures) {
		t.Fatalf("texture index %d out of range [0, %d)", ref.TextureIndex, len(doc.Textures))
	}
	imgIdx := doc.Textures[ref.TextureIndex].Source
	if imgIdx < 0 || imgIdx >= len(doc.Images) {
		t.Fatalf("image index %d out of range [0, %d)", imgIdx, len(doc.Images))
	}
	decoded, err := doc.DecodeImage(imgIdx)
	if err != nil {
		t.Fatalf("decode embedded PNG (image %d): %v", imgIdx, err)
	}
	b := decoded.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.SetNRGBA(x, y, color.NRGBAModel.Convert(decoded.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}
	return out
}

func TestSwatchMultiMaterialCollapseAndTextures(t *testing.T) {
	built, mats := swatBuildFourMaterialScene()
	inGLB, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB input: %v", err)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "four_mats.glb")
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatalf("write input GLB: %v", err)
	}

	outGLB, palettePNG, rep, err := BakePBRSwatchGLBFile(inPath, DefaultPBRSwatchOptions())
	if err != nil {
		t.Fatalf("BakePBRSwatchGLBFile: %v", err)
	}

	if rep.MaterialsBefore != 4 || rep.MaterialsAfter != 1 {
		t.Fatalf("materials = %d -> %d, want 4 -> 1", rep.MaterialsBefore, rep.MaterialsAfter)
	}
	if rep.PrimitivesBefore != 4 || rep.PrimitivesAfter != 1 {
		t.Fatalf("primitives = %d -> %d, want 4 -> 1", rep.PrimitivesBefore, rep.PrimitivesAfter)
	}
	if rep.SwatchCount != 4 {
		t.Fatalf("swatchCount = %d, want 4", rep.SwatchCount)
	}
	if rep.TextureWidth != 16 || rep.TextureHeight != 16 {
		t.Fatalf("texture = %dx%d, want 16x16", rep.TextureWidth, rep.TextureHeight)
	}
	if !rep.HasMetallicRoughnessMap {
		t.Fatal("expected HasMetallicRoughnessMap = true")
	}
	if !rep.HasEmissiveMap {
		t.Fatal("expected HasEmissiveMap = true")
	}
	if rep.Vertices != 12 || rep.Triangles != 4 {
		t.Fatalf("geometry = %d verts / %d tris, want 12 / 4", rep.Vertices, rep.Triangles)
	}

	// Verify standalone palettePNG decodes cleanly.
	palImg, err := png.Decode(bytes.NewReader(palettePNG))
	if err != nil {
		t.Fatalf("decode palettePNG: %v", err)
	}
	if palImg.Bounds().Dx() != 16 || palImg.Bounds().Dy() != 16 {
		t.Fatalf("palettePNG size = %dx%d, want 16x16", palImg.Bounds().Dx(), palImg.Bounds().Dy())
	}

	// Load output GLB via gltf.Load and verify 1 material, 1 primitive, and all 3 textures.
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Materials) != 1 {
		t.Fatalf("loaded materials = %d, want 1", len(doc.Materials))
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("loaded meshes/prims = %d/%d, want 1/1", len(doc.Meshes), len(doc.Meshes[0].Primitives))
	}

	mat := doc.Materials[0]
	if mat.BaseColorTexture == nil {
		t.Fatal("expected embedded baseColorTexture")
	}
	if mat.MetallicRoughnessTexture == nil {
		t.Fatal("expected embedded metallicRoughnessTexture")
	}
	if mat.EmissiveTexture == nil {
		t.Fatal("expected embedded emissiveTexture")
	}

	baseImg := swatDecodeDocImage(t, doc, mat.BaseColorTexture)
	mrImg := swatDecodeDocImage(t, doc, mat.MetallicRoughnessTexture)
	emImg := swatDecodeDocImage(t, doc, mat.EmissiveTexture)

	prim := doc.Meshes[0].Primitives[0]
	uvAccIdx, ok := prim.Attributes["TEXCOORD_0"]
	if !ok {
		t.Fatal("merged primitive missing TEXCOORD_0")
	}
	uvs, err := doc.ReadVec2(uvAccIdx)
	if err != nil {
		t.Fatalf("ReadVec2 TEXCOORD_0: %v", err)
	}
	if len(uvs) != 12 {
		t.Fatalf("TEXCOORD_0 count = %d, want 12", len(uvs))
	}

	// Verify every vertex's TEXCOORD_0 samples the exact expected swatch cell in all 3 textures.
	for mi, srcMat := range mats {
		wantBase := color.NRGBA{
			R: swatLinearToSRGB(float64(srcMat.BaseColor.X)),
			G: swatLinearToSRGB(float64(srcMat.BaseColor.Y)),
			B: swatLinearToSRGB(float64(srcMat.BaseColor.Z)),
			A: swatLinearToByte(float64(srcMat.BaseColor.W)),
		}
		wantMR := color.NRGBA{
			R: 255,
			G: swatLinearToByte(float64(srcMat.Roughness)),
			B: swatLinearToByte(float64(srcMat.Metallic)),
			A: 255,
		}
		wantEm := color.NRGBA{
			R: swatLinearToSRGB(float64(srcMat.Emissive.X)),
			G: swatLinearToSRGB(float64(srcMat.Emissive.Y)),
			B: swatLinearToSRGB(float64(srcMat.Emissive.Z)),
			A: 255,
		}

		for vOff := range 3 {
			uv := uvs[mi*3+vOff]
			px := int(math.Floor(float64(uv.X) * float64(rep.TextureWidth)))
			py := int(math.Floor(float64(uv.Y) * float64(rep.TextureHeight)))

			gotBase := baseImg.NRGBAAt(px, py)
			if gotBase != wantBase {
				t.Errorf("mat %d vert %d uv=(%.4f,%.4f) px=(%d,%d): baseColor=%v, want %v",
					mi, vOff, uv.X, uv.Y, px, py, gotBase, wantBase)
			}
			gotMR := mrImg.NRGBAAt(px, py)
			if gotMR != wantMR {
				t.Errorf("mat %d vert %d uv=(%.4f,%.4f) px=(%d,%d): metallicRoughness=%v, want %v",
					mi, vOff, uv.X, uv.Y, px, py, gotMR, wantMR)
			}
			gotEm := emImg.NRGBAAt(px, py)
			if gotEm != wantEm {
				t.Errorf("mat %d vert %d uv=(%.4f,%.4f) px=(%d,%d): emissive=%v, want %v",
					mi, vOff, uv.X, uv.Y, px, py, gotEm, wantEm)
			}
		}
	}
}

func TestSwatchPreservesAlphaBlendAndPackPBROff(t *testing.T) {
	opaque1 := scenemodel.Material{
		Name:      "wood",
		BaseColor: math3d.Vec4{X: 0.4, Y: 0.2, Z: 0.1, W: 1},
		Roughness: 0.8,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}
	opaque2 := scenemodel.Material{
		Name:      "leaf",
		BaseColor: math3d.Vec4{X: 0.1, Y: 0.5, Z: 0.1, W: 1},
		Roughness: 0.7,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}
	glass := scenemodel.Material{
		Name:      "glass",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.9, Z: 1.0, W: 0.35},
		Roughness: 0.1,
		IOR:       1.5,
		AlphaMode: render3d.AlphaBlend,
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("lantern")
	node.SetParent(root, false)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lantern": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lantern",
			Parts: []scenemodel.Part{
				swatMakeTrianglePart(0, 1, 1, opaque1),
				swatMakeTrianglePart(2, 2, 2, opaque2),
				swatMakeTrianglePart(4, 3, 3, glass),
			},
		}},
		Meshes:    3,
		Materials: 3,
	}

	opts := PBRSwatchOptions{CellSize: 4, PackPBR: false}
	baked, _, rep, err := BakePBRSwatchBuilt(built, opts)
	if err != nil {
		t.Fatalf("BakePBRSwatchBuilt: %v", err)
	}
	if rep.MaterialsBefore != 3 || rep.MaterialsAfter != 2 {
		t.Fatalf("materials = %d -> %d, want 3 -> 2", rep.MaterialsBefore, rep.MaterialsAfter)
	}
	if rep.PrimitivesBefore != 3 || rep.PrimitivesAfter != 2 {
		t.Fatalf("primitives = %d -> %d, want 3 -> 2", rep.PrimitivesBefore, rep.PrimitivesAfter)
	}
	if rep.HasMetallicRoughnessMap {
		t.Fatal("expected HasMetallicRoughnessMap = false when PackPBR is false")
	}
	if rep.HasEmissiveMap {
		t.Fatal("expected HasEmissiveMap = false when no source material is emissive")
	}
	if rep.TextureWidth != 8 || rep.TextureHeight != 8 {
		t.Fatalf("texture = %dx%d, want 8x8", rep.TextureWidth, rep.TextureHeight)
	}

	outGLB, _, err := sceneexportglb.ExportGLB(baked, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Materials) != 2 {
		t.Fatalf("loaded materials = %d, want 2", len(doc.Materials))
	}
	if doc.Materials[0].MetallicRoughnessTexture != nil {
		t.Fatal("expected nil metallicRoughnessTexture when PackPBR is false")
	}
	if doc.Materials[0].EmissiveTexture != nil {
		t.Fatal("expected nil emissiveTexture when no emissive source")
	}
	if doc.Materials[1].AlphaMode != gltf.AlphaBlend {
		t.Fatalf("second material alphaMode = %v, want BLEND", doc.Materials[1].AlphaMode)
	}
}

func TestSwatchDeterminism(t *testing.T) {
	built, _ := swatBuildFourMaterialScene()
	inGLB, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB input: %v", err)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "det.glb")
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatalf("write input GLB: %v", err)
	}

	glb1, png1, _, err := BakePBRSwatchGLBFile(inPath, DefaultPBRSwatchOptions())
	if err != nil {
		t.Fatalf("BakePBRSwatchGLBFile 1: %v", err)
	}
	glb2, png2, _, err := BakePBRSwatchGLBFile(inPath, DefaultPBRSwatchOptions())
	if err != nil {
		t.Fatalf("BakePBRSwatchGLBFile 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatal("BakeSwatchGLBFile GLB output is not byte-deterministic")
	}
	if !bytes.Equal(png1, png2) {
		t.Fatal("BakeSwatchGLBFile palette PNG output is not byte-deterministic")
	}
}

func TestSwatchAveragesTexturesAndReportsThem(t *testing.T) {
	built, _ := swatBuildFourMaterialScene()
	checker := func(a, b color.NRGBA) *scenemodel.Texture {
		img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
		img.SetNRGBA(0, 0, a)
		img.SetNRGBA(1, 0, b)
		return &scenemodel.Texture{Name: "checker", Image: img}
	}
	flat := color.NRGBA{R: 128, G: 128, B: 255, A: 255}
	m := &built.Drawables[0].Parts[0].Material
	m.Name = "crate"
	m.Metallic, m.Roughness = 1, 1
	m.Emissive = math3d.Vec3{X: 1, Y: 1, Z: 1}
	m.MetallicRoughnessTexture = checker(color.NRGBA{G: 255, A: 255}, color.NRGBA{G: 153, A: 255})
	m.EmissiveTexture = checker(color.NRGBA{A: 255}, color.NRGBA{R: 255, A: 255})
	m.NormalTexture = checker(flat, flat)

	entry := swatExtractEntry(*m)
	if entry.metallic != 0 || math.Abs(entry.roughness-0.8) > 1e-6 {
		t.Errorf("metallic %v, roughness %v, want the map's means 0 and 0.8", entry.metallic, entry.roughness)
	}
	if entry.emissive != (math3d.Vec3{X: 0.5}) {
		t.Errorf("emissive %v, want half red", entry.emissive)
	}

	_, _, rep, err := BakePBRSwatchBuilt(built, DefaultPBRSwatchOptions())
	if err != nil {
		t.Fatal(err)
	}
	// The normal map is flat, so nothing of it is lost.
	want := []SwatchFlattened{{Material: "crate", Textures: []string{"metallic-roughness map", "emissive map"}}}
	if !reflect.DeepEqual(rep.Flattened, want) {
		t.Errorf("flattened %+v, want %+v", rep.Flattened, want)
	}
}
