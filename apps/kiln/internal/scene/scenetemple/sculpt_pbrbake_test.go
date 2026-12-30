package scenetemple

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"reflect"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetoyshop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func compilePBRSculpt(t *testing.T, yml string) *sceneclothedit2.SculptField {
	t.Helper()
	doc, diags := sceneparams.ParseSculpt("test.sculpt.yaml", []byte(yml))
	if len(diags) > 0 {
		t.Fatalf("ParseSculpt: %v", diags)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatalf("CompileSculpt: %v", err)
	}
	return f
}

func prepSculptForBake(t *testing.T, f *sceneclothedit2.SculptField, size int) (*sceneclothedit1.Scene, math3d.Mat4) {
	t.Helper()
	var sc *sceneclothedit1.Scene
	var err error
	if f.HasShells() {
		sc, _, err = scenefloristry.BuildSculptShellScene("test", f, scenesculpt.SculptSurfaceOptions{Smooth: 1, TargetTriangles: 600})
		if err != nil {
			t.Fatalf("BuildSculptShellScene: %v", err)
		}
	} else {
		mesh, _, err := f.Polygonize()
		if err != nil {
			t.Fatalf("Polygonize: %v", err)
		}
		sc = sceneclothedit2.WrapSculptAsScene("test", []scenemodel.Part{{Mesh: mesh, Material: f.BaseMaterial()}})
	}
	rep, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{
		TargetTriangles: 600,
		UnwrapUV:        true,
		UnwrapAtlasSize: size,
		UnwrapAtlasMax:  size,
	})
	if err != nil {
		t.Fatalf("ApplyMeshModifiers: %v", err)
	}
	if _, err := sceneclinic.PaintSculpt(sc, f, rep.Transform, true); err != nil {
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
	res1, err := BakeSculptPBR(sc1, f, xf1, scenesculpt.SculptPBRBakeOptions{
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
	res2, err := BakeSculptPBR(sc2, f, xf2, scenesculpt.SculptPBRBakeOptions{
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
	resMod, err := BakeSculptPBR(scMod, fMod, xfMod, scenesculpt.SculptPBRBakeOptions{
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
	resPlain, err := BakeSculptPBR(scPlain, fPlain, xfPlain, scenesculpt.SculptPBRBakeOptions{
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
	resP, err := BakeSculptPBR(scP, fPlain, xfP, scenesculpt.SculptPBRBakeOptions{Size: 128, BakeAO: true, BakeORM: true})
	if err != nil {
		t.Fatal(err)
	}
	scD, xfD := prepSculptForBake(t, fDetail, 128)
	resD, err := BakeSculptPBR(scD, fDetail, xfD, scenesculpt.SculptPBRBakeOptions{Size: 128, BakeAO: true, BakeORM: true})
	if err != nil {
		t.Fatal(err)
	}
	if resD.AO.MinAO >= resP.AO.MinAO-0.05 {
		t.Errorf("normal-layer detail did not deepen AO crevices: detail MinAO=%.4f, plain MinAO=%.4f", resD.AO.MinAO, resP.AO.MinAO)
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

// TestBakeSculptPBRSharesBakes checks that one bake of every map gives the maps and reports the separate bakes give, on a mirrored sculpt with a separate shell and normal-only detail, with and without a material that darkens by occlusion.
func TestBakeSculptPBRSharesBakes(t *testing.T) {
	const yml = `version: 1
resolution: 40
smoothness: 0.02
mirror: x
colorBlend: 0.01
curvatureRoughness: 0.2
detail: [{type: fbm, amplitude: 0.003, scale: 0.05, layer: normal}]
materials:
  - {name: cloth, color: "#335577", roughness: 0.9%s}
groups:
  - {name: coat, surface: separate, k: 0, detail: [{type: voronoi, amplitude: 0.002, scale: 0.04, layer: normal}]}
primitives:
  - {shape: sphere, radius: 0.2, color: "#aa5533"}
  - {shape: capsule, a: [0.1, 0, 0], b: [0.3, 0.2, 0], radius: 0.06, color: "#ffee88"}
  - {shape: ellipsoid, group: coat, material: cloth, pos: [0, -0.05, 0], radii: [0.23, 0.19, 0.22]}
`
	const size = 128
	for _, darken := range []string{"", ", aoDarken: 0.5"} {
		f := compilePBRSculpt(t, fmt.Sprintf(yml, darken))
		one, xf := prepSculptForBake(t, f, size)
		all, err := BakeSculptPBR(one, f, xf, scenesculpt.SculptPBRBakeOptions{Size: size, BakeAO: true, BakeORM: true, ModulateBaseColor: true, BakeNormals: true})
		if err != nil {
			t.Fatal(err)
		}
		sep, _ := prepSculptForBake(t, f, size)
		var colors scenesculpt.SculptColorTexture
		if darken == "" {
			if colors, err = scenetoyshop.BakeSculptColors(sep, f, xf, size); err != nil {
				t.Fatal(err)
			}
		}
		pbr, err := BakeSculptPBR(sep, f, xf, scenesculpt.SculptPBRBakeOptions{Size: size, BakeAO: true, BakeORM: true, ModulateBaseColor: darken != ""})
		if err != nil {
			t.Fatal(err)
		}
		if darken != "" {
			colors = *pbr.ColorTexture
		}
		nm, err := scenepagoda.BakeSculptNormals(sep, f, xf, size)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(all.AO, pbr.AO) || !reflect.DeepEqual(all.ORM, pbr.ORM) || *all.ColorTexture != colors || !reflect.DeepEqual(*all.Normal, nm) {
			t.Errorf("darken %q: one bake reports %+v, %+v, %+v, %+v, separate ones %+v, %+v, %+v, %+v", darken, all.AO, all.ORM, all.ColorTexture, all.Normal, pbr.AO, pbr.ORM, colors, nm)
		}
		a, b := one.Built.Drawables[0].Parts, sep.Built.Drawables[0].Parts
		for i := range a {
			if !reflect.DeepEqual(a[i].Mesh, b[i].Mesh) || a[i].VertexColors != nil || b[i].VertexColors != nil {
				t.Errorf("darken %q: part %d's meshes differ", darken, i)
			}
			ma, mb := &a[i].Material, &b[i].Material
			if !reflect.DeepEqual(ma, mb) {
				t.Errorf("darken %q: part %d's materials or maps differ", darken, i)
			}
			if ma.NormalTexture == nil || ma.BaseColorTexture == nil || ma.MetallicRoughnessTexture == nil || ma.OcclusionTexture == nil {
				t.Errorf("darken %q: part %d lacks a map", darken, i)
			}
		}
	}
}

// cancelAfter is a context cancelled once Err has been asked left times.
type cancelAfter struct {
	context.Context
	left, asked atomic.Int64
}

func (c *cancelAfter) Err() error {
	c.asked.Add(1)
	if c.left.Add(-1) < 0 {
		return context.Canceled
	}
	return nil
}

// TestBakeSculptPBRCancel checks that a bake of every map cancelled part way stops with the context's error, soon after, and sets no map.
func TestBakeSculptPBRCancel(t *testing.T) {
	const size = 128
	f := compilePBRSculpt(t, `version: 1
resolution: 32
primitives:
  - {shape: sphere, radius: 0.2, color: "#aa5533"}
`)
	for _, left := range []int64{0, 1, 3, size / 2, size} {
		sc, xf := prepSculptForBake(t, f, size)
		ctx := &cancelAfter{Context: context.Background()}
		ctx.left.Store(left)
		_, err := BakeSculptPBRCtx(ctx, sc, f, xf, scenesculpt.SculptPBRBakeOptions{Size: size, BakeAO: true, BakeORM: true, ModulateBaseColor: true, BakeNormals: true})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("cancelled at check %d: err = %v", left, err)
		}
		// Each worker may ask once inside its row and once before the next, and the caller once more at the end.
		if late := ctx.asked.Load() - left; late > int64(2*runtime.GOMAXPROCS(0)+2) {
			t.Errorf("cancelled at check %d: %d more checks followed", left, late)
		}
		for i, p := range sc.Built.Drawables[0].Parts {
			if m := p.Material; m.NormalTexture != nil || m.BaseColorTexture != nil || m.MetallicRoughnessTexture != nil || m.OcclusionTexture != nil {
				t.Errorf("cancelled at check %d: part %d has a map", left, i)
			}
		}
	}
}
