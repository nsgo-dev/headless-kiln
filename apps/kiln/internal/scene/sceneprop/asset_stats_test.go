package sceneprop

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// quadPart is a side x side metre quad in the XY plane whose UVs span uvSpan of the square, drawn with mat.
func quadPart(side, uvSpan float32, matID uint32, mat scenemodel.Material) scenemodel.Part {
	return scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: []math3d.Vec3{{}, {X: side}, {X: side, Y: side}, {Y: side}},
			UVs:       []math3d.Vec2{{}, {X: uvSpan}, {X: uvSpan, Y: uvSpan}, {Y: uvSpan}},
			Indices:   []uint32{0, 1, 2, 0, 2, 3},
		},
		MaterialID: matID,
		Material:   mat,
	}
}

func flatImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

func assetScene(parts ...[]scenemodel.Part) *sceneclothedit1.Scene {
	layer := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": layer}, Objects: map[string]*scene3d.Node{}}
	for i, ps := range parts {
		id := string(rune('a' + i))
		n := scene3d.NewNode(id)
		_ = layer.AddChild(n)
		b.Objects[id] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: id, Parts: ps})
	}
	return &sceneclothedit1.Scene{Path: "asset.scene.yaml", Built: b}
}

// TestMeasureAsset sizes shared and KTX2 textures with their mip chains and measures each textured part's texel density.
func TestMeasureAsset(t *testing.T) {
	base := &scenemodel.Texture{Name: "base", Image: flatImage(256, 256, color.NRGBA{128, 128, 128, 255})}
	// A KTX2 header holding only its 64x32 size.
	ktx := make([]byte, 28)
	ktx[20], ktx[24] = 64, 32
	normal := &scenemodel.Texture{Name: "normal", KTX2: &scenemodel.KTX2Data{Bytes: ktx}}
	grey := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	s := assetScene(
		[]scenemodel.Part{quadPart(1, 1, 0, scenemodel.Material{BaseColor: grey, BaseColorTexture: base, NormalTexture: normal})},
		[]scenemodel.Part{quadPart(2, 0.5, 1, scenemodel.Material{BaseColor: grey, BaseColorTexture: base}), quadPart(1, 1, 1, scenemodel.Material{BaseColor: grey})},
	)
	st := MeasureAsset(s)
	if st.Triangles != 6 || st.Vertices != 12 || st.Materials != 2 || st.DrawCalls != 3 {
		t.Fatalf("counts = %d tris, %d verts, %d materials, %d draw calls; want 6, 12, 2, 3", st.Triangles, st.Vertices, st.Materials, st.DrawCalls)
	}
	if len(st.Textures) != 2 || st.Textures[0].Name != "base" || st.Textures[1].Width != 64 || st.Textures[1].Height != 32 {
		t.Fatalf("textures = %+v", st.Textures)
	}
	// 256x256 RGBA8 with mips: 4 * (65536 + 16384 + ... + 1) bytes.
	var want int64
	for w := 256; w >= 1; w /= 2 {
		want += int64(w * w * 4)
	}
	if st.Textures[0].Bytes != want {
		t.Errorf("base texture bytes = %d, want %d", st.Textures[0].Bytes, want)
	}
	if st.Textures[0].Slots[0] != "baseColor" || st.Textures[1].Slots[0] != "normal" {
		t.Errorf("slots = %v, %v", st.Textures[0].Slots, st.Textures[1].Slots)
	}
	// 256 texels over 1 m, and 128 texels over 2 m.
	if len(st.TexelDensity) != 2 || math.Abs(st.TexelDensity[0].TexelsPerMetre-256) > 0.01 || math.Abs(st.TexelDensity[1].TexelsPerMetre-64) > 0.01 || st.TexelSpread != 4 {
		t.Fatalf("texel density = %+v, spread %g; want 256 and 64, spread 4", st.TexelDensity, st.TexelSpread)
	}

	ds := CheckBudget(s, BudgetOptions{MaxTextureSize: 128, MaxTexelSpread: 2, MaxDrawCalls: 2, MaxVertices: 8})
	codes := map[string]int{}
	for _, d := range ds {
		codes[d.Code]++
	}
	if codes[diag.CodeBudgetExceeded] != 3 || codes[diag.CodeTexelDensitySpread] != 1 {
		t.Errorf("budget findings = %v", ds)
	}
	if ds := CheckBudget(s, BudgetOptions{MaxTextureMB: 0.01}); len(ds) != 1 {
		t.Errorf("-max-texture-mb 0.01 findings = %v", ds)
	}
}

// TestPBRRanges warns on a coal-black base colour and on half-metal surfaces, by factor and by texture, and passes plausible ones.
func TestPBRRanges(t *testing.T) {
	grey := math3d.Vec4{X: 0.2, Y: 0.2, Z: 0.2, W: 1}
	mr := &scenemodel.Texture{Name: "orm", Image: flatImage(8, 8, color.NRGBA{255, 128, 128, 255})}
	black := &scenemodel.Texture{Name: "black", Image: flatImage(8, 8, color.NRGBA{5, 5, 5, 255})}
	s := assetScene(
		[]scenemodel.Part{quadPart(1, 1, 0, scenemodel.Material{BaseColor: grey, Metallic: 1})},
		[]scenemodel.Part{quadPart(1, 1, 1, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: black})},
		[]scenemodel.Part{quadPart(1, 1, 2, scenemodel.Material{BaseColor: grey, Metallic: 0.5})},
		[]scenemodel.Part{quadPart(1, 1, 3, scenemodel.Material{BaseColor: grey, Metallic: 1, MetallicRoughnessTexture: mr})},
		[]scenemodel.Part{quadPart(1, 1, 4, scenemodel.Material{BaseColor: math3d.Vec4{W: 1}, Emissive: math3d.Vec3{X: 1}})},
	)
	got := map[string][]string{}
	for _, d := range CheckBudget(s, BudgetOptions{PBRRanges: true}) {
		if d.Severity != diag.Warning {
			t.Errorf("%s is not a warning", d)
		}
		got[d.Object] = append(got[d.Object], d.Code)
	}
	want := map[string][]string{"b": {diag.CodePBRAlbedoRange}, "c": {diag.CodePBRMetallicRange}, "d": {diag.CodePBRMetallicRange}}
	if len(got) != len(want) {
		t.Fatalf("findings by object = %v, want %v", got, want)
	}
	for id, codes := range want {
		if len(got[id]) != 1 || got[id][0] != codes[0] {
			t.Errorf("object %s findings = %v, want %v", id, got[id], codes)
		}
	}
}

// TestPBRDuplicateEmissive warns when an emissive texture duplicates the base colour texture with a non-zero emissive factor, and stays silent for distinct emissive masks or zeroed emissive factors.
func TestPBRDuplicateEmissive(t *testing.T) {
	albedo := &scenemodel.Texture{Name: "albedo", Image: flatImage(8, 8, color.NRGBA{180, 170, 160, 255})}
	albedoCopy := &scenemodel.Texture{Name: "albedoCopy", Image: flatImage(8, 8, color.NRGBA{180, 170, 160, 255})}
	mask := &scenemodel.Texture{Name: "mask", Image: flatImage(8, 8, color.NRGBA{0, 220, 255, 255})}
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	s := assetScene(
		// a: duplicate pointer + factor 0.68 -> warn
		[]scenemodel.Part{quadPart(1, 1, 0, scenemodel.Material{BaseColor: white, BaseColorTexture: albedo, EmissiveTexture: albedo, Emissive: math3d.Vec3{X: 0.68, Y: 0.68, Z: 0.68}})},
		// b: distinct pointer with identical pixels + factor 0.5 -> warn
		[]scenemodel.Part{quadPart(1, 1, 1, scenemodel.Material{BaseColor: white, BaseColorTexture: albedo, EmissiveTexture: albedoCopy, Emissive: math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}})},
		// c: distinct emissive mask -> ok
		[]scenemodel.Part{quadPart(1, 1, 2, scenemodel.Material{BaseColor: white, BaseColorTexture: albedo, EmissiveTexture: mask, Emissive: math3d.Vec3{X: 1, Y: 1, Z: 1}})},
		// d: duplicate texture but zero emissive factor -> ok
		[]scenemodel.Part{quadPart(1, 1, 3, scenemodel.Material{BaseColor: white, BaseColorTexture: albedo, EmissiveTexture: albedo, Emissive: math3d.Vec3{}})},
	)
	got := map[string][]string{}
	for _, d := range CheckBudget(s, BudgetOptions{PBRRanges: true}) {
		if d.Severity != diag.Warning {
			t.Errorf("%s is not a warning", d)
		}
		got[d.Object] = append(got[d.Object], d.Code)
	}
	want := map[string][]string{"a": {diag.CodePBRDuplicateEmissive}, "b": {diag.CodePBRDuplicateEmissive}}
	if len(got) != len(want) {
		t.Fatalf("findings by object = %v, want %v", got, want)
	}
	for id, codes := range want {
		if len(got[id]) != 1 || got[id][0] != codes[0] {
			t.Errorf("object %s findings = %v, want %v", id, got[id], codes)
		}
	}
}

// TestBudgetMerge overrides a preset's limits with the ones set and adds the rules required.
func TestBudgetMerge(t *testing.T) {
	p := BudgetOptions{Profile: "mobile", MaxTriangles: 15000, MaxVertices: 30000, MaxInfluences: 4, MaxFileMB: 5, RequireUV: true}
	m := p.Merge(BudgetOptions{MaxTriangles: 9000, MaxTextureMB: 1.5, MaxVRAMMB: 8, RequireGrounded: true})
	if m.MaxTriangles != 9000 || m.MaxTextureMB != 1.5 || m.MaxVRAMMB != 8 || m.MaxFileMB != 5 || m.MaxInfluences != 4 || m.MaxVertices != p.MaxVertices || m.Profile != "mobile" || !m.RequireGrounded || !m.RequireUV {
		t.Errorf("merged = %+v", m)
	}
	if !(BudgetOptions{MaxTextureMB: math.NaN()}).Invalid() || !(BudgetOptions{MaxVRAMMB: -1}).Invalid() || (BudgetOptions{MaxTexelSpread: 2}).Invalid() {
		t.Error("Invalid misjudges NaN, a negative or a positive limit")
	}
	if !(BudgetOptions{Profile: "web"}).Active() || !(BudgetOptions{MaxInfluences: 4}).GLBLimits() || (BudgetOptions{MaxTriangles: 4}).GLBLimits() {
		t.Error("Active or GLBLimits misjudges a profile or a .glb limit")
	}
}

// TestNoDegenerateNonFiniteVertex fails a model for a vertex that is not finite even when no triangle uses it.
func TestNoDegenerateNonFiniteVertex(t *testing.T) {
	part := quadPart(1, 1, 0, scenemodel.Material{})
	s := assetScene([]scenemodel.Part{part})
	if ds := CheckBudget(s, BudgetOptions{NoDegenerate: true}); len(ds) != 0 {
		t.Errorf("a quad: %v", ds)
	}
	mesh := &s.Built.Drawables[0].Parts[0].Mesh
	mesh.Positions = append(mesh.Positions, math3d.Vec3{Y: float32(math.NaN())})
	ds := CheckBudget(s, BudgetOptions{NoDegenerate: true})
	if len(ds) != 1 || ds[0].Severity != diag.Error || ds[0].Code != diag.CodeAssetTopology || !strings.Contains(ds[0].Message, "1 of 5 vertices are not finite") {
		t.Errorf("a quad with a loose vertex that is not a number: %v", ds)
	}
}

// TestDegenerateFindings reports what NoDegenerate fails at the severity asked for, and nothing on a sound model.
func TestDegenerateFindings(t *testing.T) {
	s := assetScene([]scenemodel.Part{quadPart(1, 1, 0, scenemodel.Material{})})
	if ds := DegenerateFindings(s, diag.Warning); len(ds) != 0 {
		t.Errorf("a quad: %v", ds)
	}
	mesh := &s.Built.Drawables[0].Parts[0].Mesh
	mesh.Indices = append(mesh.Indices, 0, 0, 1)
	ds, gate := DegenerateFindings(s, diag.Warning), CheckBudget(s, BudgetOptions{NoDegenerate: true})
	if len(ds) != 1 || len(gate) != 1 || ds[0].Severity != diag.Warning || gate[0].Severity != diag.Error || ds[0].Message != gate[0].Message || !strings.Contains(ds[0].Message, "1 of 3 triangles have no area") {
		t.Errorf("a quad with a flat triangle: %v, gate %v", ds, gate)
	}
	if ds := DegenerateFindings(nil, diag.Warning); ds != nil {
		t.Errorf("no scene: %v", ds)
	}
}
