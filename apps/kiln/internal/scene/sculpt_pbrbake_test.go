package scene

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func compilePBRSculpt(t *testing.T, yml string) *SculptField {
	t.Helper()
	doc, diags := ParseSculpt("test.sculpt.yaml", []byte(yml))
	if len(diags) > 0 {
		t.Fatalf("ParseSculpt: %v", diags)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatalf("CompileSculpt: %v", err)
	}
	return f
}

func prepSculptForBake(t *testing.T, f *SculptField, size int) (*Scene, math3d.Mat4) {
	t.Helper()
	var sc *Scene
	var err error
	if f.HasShells() {
		sc, _, err = BuildSculptShellScene("test", f, SculptSurfaceOptions{Smooth: 1, TargetTriangles: 600})
		if err != nil {
			t.Fatalf("BuildSculptShellScene: %v", err)
		}
	} else {
		mesh, _, err := f.Polygonize()
		if err != nil {
			t.Fatalf("Polygonize: %v", err)
		}
		sc = WrapSculptAsScene("test", []scenemodel.Part{{Mesh: mesh, Material: f.BaseMaterial()}})
	}
	rep, err := ApplyMeshModifiers(sc.Built, MeshProcessOptions{
		TargetTriangles: 600,
		UnwrapUV:        true,
		UnwrapAtlasSize: size,
		UnwrapAtlasMax:  size,
	})
	if err != nil {
		t.Fatalf("ApplyMeshModifiers: %v", err)
	}
	if _, err := PaintSculpt(sc, f, rep.Transform, true); err != nil {
		t.Fatalf("PaintSculpt: %v", err)
	}
	return sc, rep.Transform
}

// TestBakeSculptAOConvexVsConcave verifies that SDF AO bakes deterministically,
// produces measurably darker occlusion in concave crevices than on exposed convex
// surfaces, and attaches a standalone OcclusionTexture when BakeORM is false.
func TestBakeSculptAOConvexVsConcave(t *testing.T) {
	// Two touching spheres with a sharp crease (k: 0.005) create a deep concave pinch
	// between them while their outer poles remain fully exposed convex surfaces.
	const yml = `version: 1
resolution: 36
smoothness: 0.005
aoRadius: 0.12
aoStrength: 0.85
primitives:
  - shape: sphere
    pos: [-0.14, 0, 0]
    radius: 0.16
  - shape: sphere
    pos: [0.14, 0, 0]
    radius: 0.16
`
	f := compilePBRSculpt(t, yml)
	if !f.HasAOSettings() || f.HasORMSettings() {
		t.Fatalf("HasAOSettings=%v HasORMSettings=%v, want true/false", f.HasAOSettings(), f.HasORMSettings())
	}
	sc1, xf1 := prepSculptForBake(t, f, 128)
	res1, err := BakeSculptPBR(sc1, f, xf1, SculptPBRBakeOptions{
		Size:   128,
		BakeAO: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res1.AO == nil || res1.ORM != nil || res1.ColorTexture != nil {
		t.Fatalf("unexpected bake result: %+v", res1)
	}
	ao := res1.AO
	if ao.Size != 128 || ao.Coverage <= 0.1 || ao.PackedInORM {
		t.Fatalf("unexpected AO report: %+v", ao)
	}
	if math.Abs(ao.Radius-0.12) > 1e-6 || math.Abs(ao.Strength-0.85) > 1e-4 {
		t.Fatalf("AO radius/strength = %v/%v, want 0.12/0.85", ao.Radius, ao.Strength)
	}
	// The concave pinch between the two spheres must be noticeably darker than the exposed poles.
	if ao.MinAO >= 0.70 {
		t.Errorf("MinAO = %.4f, want < 0.70 in the concave crease", ao.MinAO)
	}
	if ao.MeanAO <= ao.MinAO+0.15 {
		t.Errorf("MeanAO = %.4f is not noticeably brighter than MinAO = %.4f", ao.MeanAO, ao.MinAO)
	}
	p1 := &sc1.Built.Drawables[0].Parts[0]
	if p1.Material.OcclusionTexture == nil || p1.Material.MetallicRoughnessTexture != nil {
		t.Fatalf("want standalone OcclusionTexture only, got occ=%v mr=%v", p1.Material.OcclusionTexture != nil, p1.Material.MetallicRoughnessTexture != nil)
	}
	if math.Abs(float64(p1.Material.OcclusionStrength)-0.85) > 1e-4 {
		t.Fatalf("OcclusionStrength = %v, want 0.85", p1.Material.OcclusionStrength)
	}

	// Determinism: a second bake must produce byte-identical pixels and identical stats.
	sc2, xf2 := prepSculptForBake(t, f, 128)
	res2, err := BakeSculptPBR(sc2, f, xf2, SculptPBRBakeOptions{
		Size:   128,
		BakeAO: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if *res1.AO != *res2.AO {
		t.Fatalf("AO reports differ across runs: %+v vs %+v", res1.AO, res2.AO)
	}
	pix1 := nrgbaPix(t, p1.Material.OcclusionTexture.Image)
	pix2 := nrgbaPix(t, sc2.Built.Drawables[0].Parts[0].Material.OcclusionTexture.Image)
	if !bytes.Equal(pix1, pix2) {
		t.Fatal("AO bake is not deterministic: pixels differ between runs")
	}
}

// TestBakeSculptORMMultiMaterialAndCurvature checks packed ORM baking (shared
// OcclusionTexture + MetallicRoughnessTexture), smooth per-texel roughness/metallic
// blending across colorBlend, curvatureRoughness modulation, and aoDarken modulation.
func TestBakeSculptORMMultiMaterialAndCurvature(t *testing.T) {
	makeYAML := func(aoDarken, curvRough float64) string {
		return fmt.Sprintf(`version: 1
resolution: 36
smoothness: 0.01
colorBlend: 0.08
color: '#cc8866'
roughness: 0.85
metallic: 0.0
aoDarken: %v
curvatureRoughness: %v
materials:
  - name: metal
    color: '#99aabb'
    roughness: 0.15
    metallic: 0.95
primitives:
  - shape: sphere
    pos: [-0.12, 0, 0]
    radius: 0.16
  - shape: sphere
    pos: [0.12, 0, 0]
    radius: 0.16
    material: metal
`, aoDarken, curvRough)
	}

	fMod := compilePBRSculpt(t, makeYAML(0.5, 0.35))
	if !fMod.HasAOSettings() || !fMod.HasORMSettings() || !fMod.HasAODarken() {
		t.Fatalf("settings flags: AO=%v ORM=%v AODarken=%v, want all true", fMod.HasAOSettings(), fMod.HasORMSettings(), fMod.HasAODarken())
	}
	scMod, xfMod := prepSculptForBake(t, fMod, 128)
	resMod, err := BakeSculptPBR(scMod, fMod, xfMod, SculptPBRBakeOptions{
		Size:              128,
		BakeAO:            true,
		BakeORM:           true,
		ModulateBaseColor: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resMod.AO == nil || !resMod.AO.PackedInORM || resMod.ORM == nil || !resMod.ORM.HasAO || resMod.ColorTexture == nil {
		t.Fatalf("unexpected ORM+AO+Color result: AO=%+v ORM=%+v Color=%+v", resMod.AO, resMod.ORM, resMod.ColorTexture)
	}
	parts := scMod.Built.Drawables[0].Parts
	if len(parts) != 2 {
		t.Fatalf("expected 2 material parts, got %d", len(parts))
	}
	sharedORM := parts[0].Material.MetallicRoughnessTexture
	if sharedORM == nil {
		t.Fatal("missing MetallicRoughnessTexture")
	}
	for i, p := range parts {
		if p.Material.MetallicRoughnessTexture != sharedORM || p.Material.OcclusionTexture != sharedORM {
			t.Fatalf("part %d does not share the single ORM texture", i)
		}
		if p.Material.Roughness != 1 || p.Material.Metallic != 1 {
			t.Fatalf("part %d roughness/metallic = %v/%v, want 1/1", i, p.Material.Roughness, p.Material.Metallic)
		}
		if p.Material.BaseColorTexture == nil || len(p.VertexColors) != 0 {
			t.Fatalf("part %d should carry modulated BaseColorTexture without vertex colors", i)
		}
	}

	// Verify smooth per-texel metallic blending: intermediate values strictly between 0.1 and 0.85 must exist across the seam.
	ormPix := nrgbaPix(t, sharedORM.Image)
	intermediateMetal := 0
	for i := 0; i < len(ormPix); i += 4 {
		b := ormPix[i+2]
		if b > 25 && b < 220 {
			intermediateMetal++
		}
	}
	if intermediateMetal < 20 {
		t.Errorf("found only %d blended metallic texels across the seam, want smooth per-texel blending", intermediateMetal)
	}

	// Compare against zero modulation to verify both aoDarken and curvatureRoughness measurably change the textures.
	fPlain := compilePBRSculpt(t, makeYAML(0, 0))
	scPlain, xfPlain := prepSculptForBake(t, fPlain, 128)
	resPlain, err := BakeSculptPBR(scPlain, fPlain, xfPlain, SculptPBRBakeOptions{
		Size:              128,
		BakeAO:            true,
		BakeORM:           true,
		ModulateBaseColor: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	plainORM := nrgbaPix(t, scPlain.Built.Drawables[0].Parts[0].Material.MetallicRoughnessTexture.Image)
	roughDiffs := 0
	for i := 0; i < len(ormPix); i += 4 {
		if ormPix[i+1] != plainORM[i+1] {
			roughDiffs++
		}
	}
	if roughDiffs < 50 {
		t.Errorf("curvatureRoughness changed only %d roughness texels", roughDiffs)
	}
	modBase := nrgbaPix(t, parts[0].Material.BaseColorTexture.Image)
	plainBase := nrgbaPix(t, scPlain.Built.Drawables[0].Parts[0].Material.BaseColorTexture.Image)
	darkerBase := 0
	for i := 0; i < len(modBase); i += 4 {
		if modBase[i] < plainBase[i] {
			darkerBase++
		}
	}
	if darkerBase < 50 {
		t.Errorf("aoDarken darkened only %d baseColor texels (plain meanAO=%.3f, mod meanAO=%.3f)", darkerBase, resPlain.AO.MeanAO, resMod.AO.MeanAO)
	}
}

// TestBakeSculptPBRSeparateShellsAndNormalDetail verifies that AO and ORM baking
// respect separate shells and evaluate layer: normal detail layers.
func TestBakeSculptPBRSeparateShellsAndNormalDetail(t *testing.T) {
	body := `version: 1
resolution: 32
groups:
  - name: cap
    surface: separate
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.2
%s
  - shape: sphere
    pos: [0, 0.26, 0]
    radius: 0.1
    group: cap
`
	fPlain := compilePBRSculpt(t, fmt.Sprintf(body, ""))
	fDetail := compilePBRSculpt(t, fmt.Sprintf(body, "    detail:\n      - {type: stripes, layer: normal, amplitude: 0.015, scale: 0.06, dir: [0, 1, 0]}"))

	scP, xfP := prepSculptForBake(t, fPlain, 128)
	resP, err := BakeSculptPBR(scP, fPlain, xfP, SculptPBRBakeOptions{Size: 128, BakeAO: true, BakeORM: true})
	if err != nil {
		t.Fatal(err)
	}
	scD, xfD := prepSculptForBake(t, fDetail, 128)
	resD, err := BakeSculptPBR(scD, fDetail, xfD, SculptPBRBakeOptions{Size: 128, BakeAO: true, BakeORM: true})
	if err != nil {
		t.Fatal(err)
	}
	if resD.AO.MinAO >= resP.AO.MinAO-0.05 {
		t.Errorf("normal-layer detail did not deepen AO crevices: detail MinAO=%.4f, plain MinAO=%.4f", resD.AO.MinAO, resP.AO.MinAO)
	}
}

// TestSculptPBRFieldValidation checks invalid AO/ORM YAML field values fail cleanly with field paths.
func TestSculptPBRFieldValidation(t *testing.T) {
	cases := []struct {
		name  string
		extra string
	}{
		{"negative aoRadius", "aoRadius: -0.1"},
		{"zero aoRadius", "aoRadius: 0"},
		{"aoStrength > 1", "aoStrength: 1.5"},
		{"aoDarken < 0", "aoDarken: -0.2"},
		{"curvatureRoughness > 1", "curvatureRoughness: 1.2"},
		{"material aoDarken > 1", "materials:\n  - name: m\n    aoDarken: 1.1"},
		{"material curvatureRoughness < -1", "materials:\n  - name: m\n    curvatureRoughness: -1.5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			yml := "version: 1\n" + tc.extra + "\nprimitives:\n  - shape: sphere\n    radius: 0.2\n"
			doc, diags := ParseSculpt("bad.sculpt.yaml", []byte(yml))
			if len(diags) > 0 {
				t.Fatalf("unexpected parse diag: %v", diags)
			}
			if _, err := CompileSculpt(doc, 0); err == nil {
				t.Fatalf("expected CompileSculpt error for %s", tc.name)
			}
		})
	}
}

func nrgbaPix(t *testing.T, img image.Image) []byte {
	t.Helper()
	n, ok := img.(*image.NRGBA)
	if !ok {
		t.Fatalf("expected *image.NRGBA, got %T", img)
	}
	return n.Pix
}
