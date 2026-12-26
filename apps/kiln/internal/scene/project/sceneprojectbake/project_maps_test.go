package sceneprojectbake

import (
	"context"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func flatTexture(c color.NRGBA) *scenemodel.Texture {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for o := 0; o < len(img.Pix); o += 4 {
		img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = c.R, c.G, c.B, c.A
	}
	return &scenemodel.Texture{Name: "solid", Image: img, Sampler: render3d.SamplerLinearClamp()}
}

// TestProjectBakeCarriesMaps paints two boxes whose UVs overlap, so the bake unwraps them, one with a tilted normal map and occlusion growing with u: the new atlases carry the normal map, which points the same way in the part's space through the new tangent frame, and the occlusion, read at each surface point's old UV, while the other box takes a flat normal and white occlusion, and both parts sample the new maps.
func TestProjectBakeCarriesMaps(t *testing.T) {
	a := testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0, 0.6, 0}, [2]float32{0, 0}, 1.0/3)
	b := testBox([3]float32{0.1, 0, -0.5}, [3]float32{0.6, 0.6, 0}, [2]float32{0, 0}, 1.0/3)
	built := testBuilt(a, b)
	pa := &built.Drawables[0].Parts[0]
	pa.Material.NormalTexture = flatTexture(color.NRGBA{R: 204, G: 128, B: 230, A: 255}) // about (0.6, 0, 0.8)
	pa.Material.NormalScale = 0.7
	pa.Material.OcclusionTexture = testTexture(func(u, _ float64) color.NRGBA {
		return color.NRGBA{R: uint8(math.Round(u * 255)), G: 255, B: 255, A: 255}
	})
	pa.Material.OcclusionStrength = 1
	// The direction the map gives in the part's space at its front face's first triangle, through the original tangents.
	old := render3d.Mesh{Positions: a.Positions, Normals: a.Normals, UVs: append([]math3d.Vec2(nil), a.UVs...), Indices: a.Indices}
	if err := scenemesh.GltfTangents(&old); err != nil {
		t.Fatal(err)
	}
	third := [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3}
	ts := [3]float64{204.0/255*2 - 1, 128.0/255*2 - 1, 230.0/255*2 - 1}
	ot, ob, on := sceneproject.TangentFrame(old.Normals, old.Tangents, sceneproject.CornerIdx(old.Indices, 0), third)
	want := scenesculpt.Unit3(scenecore1.Add3(scenecore1.Add3(scenesculpt.Scale3(ot, ts[0]), scenesculpt.Scale3(ob, ts[1])), scenesculpt.Scale3(on, ts[2])))

	front := testView(scenecore4.ViewFront, 200, 200, image.Rect(40, 60, 160, 140), solid(testRed))
	res, err := ProjectBake(context.Background(), built, []sceneproject.ProjectView{front}, sceneproject.ProjectOptions{Size: 256, Register: sceneproject.ProjectRegisterNone, Name: "boxes"})
	if err != nil {
		t.Fatal(err)
	}
	if res.UV != "unwrapped" {
		t.Fatalf("uv %q, want unwrapped", res.UV)
	}
	for _, d := range res.Diagnostics {
		if d.Code == diag.CodeBakeInputIgnored {
			t.Errorf("a map was dropped: %s", d.Message)
		}
	}
	pa, pb := &built.Drawables[0].Parts[0], &built.Drawables[0].Parts[1]
	if pa.Material.NormalTexture == nil || pa.Material.NormalTexture != pb.Material.NormalTexture || pa.Material.OcclusionTexture == nil || pa.Material.OcclusionTexture != pb.Material.OcclusionTexture {
		t.Fatal("the parts do not share the carried normal and occlusion atlases")
	}
	if pa.Material.NormalScale != 0.7 || pb.Material.OcclusionStrength != 1 {
		t.Errorf("normal scale %v, occlusion strength %v", pa.Material.NormalScale, pb.Material.OcclusionStrength)
	}
	nimg := pa.Material.NormalTexture.Image.(*image.NRGBA)
	oimg := pa.Material.OcclusionTexture.Image.(*image.NRGBA)
	centre := func(m *render3d.Mesh, tri int) math3d.Vec2 {
		ci := sceneproject.CornerIdx(m.Indices, tri)
		var uv math3d.Vec2
		for _, v := range ci {
			uv = uv.Add(m.UVs[v].Scale(1.0 / 3))
		}
		return uv
	}
	ma, mb := &pa.Mesh, &pb.Mesh
	if len(ma.Tangents) != len(ma.Positions) || len(mb.Tangents) != len(mb.Positions) {
		t.Fatal("a part has no tangents over its new UVs")
	}
	c := atlasAt(nimg, centre(ma, 0))
	got := [3]float64{float64(c.R)/255*2 - 1, float64(c.G)/255*2 - 1, float64(c.B)/255*2 - 1}
	nt, nb, nn := sceneproject.TangentFrame(ma.Normals, ma.Tangents, sceneproject.CornerIdx(ma.Indices, 0), third)
	dir := scenesculpt.Unit3(scenecore1.Add3(scenecore1.Add3(scenesculpt.Scale3(nt, got[0]), scenesculpt.Scale3(nb, got[1])), scenesculpt.Scale3(nn, got[2])))
	if ang := math.Acos(min(scenecore3.Dot3(dir, want), 1)) * 180 / math.Pi; ang > 4 {
		t.Errorf("the carried normal is %.1f degrees off: %v, want %v", ang, dir, want)
	}
	// The back face's two triangles centre at different old u, so a wrong triangle or corner order reads the wrong occlusion.
	for _, tri := range []int{2, 3} {
		want := float64(centre(&old, tri).X) * 255
		if c := atlasAt(oimg, centre(ma, tri)); math.Abs(float64(c.R)-want) > 3 {
			t.Errorf("triangle %d: the carried occlusion is %d, want %.0f", tri, c.R, want)
		}
	}
	if c := atlasAt(nimg, centre(mb, 2)); !near(c, color.NRGBA{128, 128, 255, 255}, 2) {
		t.Errorf("the box without a normal map has %v, want the flat normal", c)
	}
	if c := atlasAt(oimg, centre(mb, 2)); c.R != 255 {
		t.Errorf("the box without occlusion has %v, want white", c)
	}
}

// TestProjectBakeTriplanarDropped reports the triplanar maps an unwrap cannot carry.
func TestProjectBakeTriplanarDropped(t *testing.T) {
	built := testBuilt(testSphere([3]float32{0, 0.5, 0}, 0.5, 12, 24))
	p := &built.Drawables[0].Parts[0]
	p.Material.Triplanar = true
	p.Material.NormalTexture = flatTexture(color.NRGBA{128, 128, 255, 255})
	front := testView(scenecore4.ViewFront, 120, 120, image.Rect(20, 20, 100, 100), solid(testRed))
	res, err := ProjectBake(context.Background(), built, []sceneproject.ProjectView{front}, sceneproject.ProjectOptions{Size: 128, Register: sceneproject.ProjectRegisterNone})
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagCode(res.Diagnostics, diag.CodeBakeInputIgnored) || p.Material.NormalTexture != nil {
		t.Errorf("diagnostics %v, normal map %v", res.Diagnostics, p.Material.NormalTexture)
	}
}

func hasDiagCode(ds []diag.Diagnostic, code string) bool {
	for _, d := range ds {
		if d.Code == code {
			return true
		}
	}
	return false
}

// TestProjectBakeWarnings warns when most of the surface is unseen and when a view's subject does not match the model's silhouette, and refuses -uv keep over a model without usable UVs.
func TestProjectBakeWarnings(t *testing.T) {
	sphere := func() *scenemodel.Built { return testBuilt(testSphere([3]float32{0, 0.5, 0}, 0.5, 16, 32)) }
	front := testView(scenecore4.ViewFront, 160, 160, image.Rect(30, 30, 130, 130), solid(testRed))
	res, err := ProjectBake(context.Background(), sphere(), []sceneproject.ProjectView{front}, sceneproject.ProjectOptions{Size: 128, Register: sceneproject.ProjectRegisterNone})
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagCode(res.Diagnostics, diag.CodeProjectUnseen) || hasDiagCode(res.Diagnostics, diag.CodeProjectRegistration) {
		t.Errorf("one front view: %v", res.Diagnostics)
	}
	bar := testView(scenecore4.ViewFront, 160, 160, image.Rect(75, 0, 85, 160), solid(testRed))
	res, err = ProjectBake(context.Background(), sphere(), []sceneproject.ProjectView{bar}, sceneproject.ProjectOptions{Size: 128, Register: sceneproject.ProjectRegisterNone})
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagCode(res.Diagnostics, diag.CodeProjectRegistration) {
		t.Errorf("a bar for a ball: %v", res.Diagnostics)
	}
	_, err = ProjectBake(context.Background(), sphere(), []sceneproject.ProjectView{front}, sceneproject.ProjectOptions{Size: 128, UV: sceneproject.ProjectUVKeep, Register: sceneproject.ProjectRegisterNone})
	if err == nil || !strings.Contains(err.Error(), "cannot paint over the model's UVs") {
		t.Errorf("-uv keep without UVs: %v", err)
	}
}

// TestProjectBakeFlatten paints a cube from a front view of red shaded by noise: -flatten leaves the front face's texels closer to one colour, and half strength lands between.
func TestProjectBakeFlatten(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	noise := make([]int, 200*200)
	for i := range noise {
		noise[i] = rng.IntN(41) - 20
	}
	shaded := func(x, y int) color.NRGBA {
		v := noise[y*200+x]
		return color.NRGBA{uint8(200 + v), uint8(60 + v), uint8(60 + v), 255}
	}
	spread := func(flatten float64) float64 {
		b := testBuilt(testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, [2]float32{0, 0}, 1.0/3))
		front := testView(scenecore4.ViewFront, 200, 200, image.Rect(50, 50, 150, 150), shaded)
		res, err := ProjectBake(context.Background(), b, []sceneproject.ProjectView{front}, sceneproject.ProjectOptions{Size: 256, UV: sceneproject.ProjectUVKeep, Register: sceneproject.ProjectRegisterNone, Flatten: flatten})
		if err != nil {
			t.Fatal(err)
		}
		var sum, sq float64
		n := 0
		for s := float32(0.2); s <= 0.8; s += 0.05 {
			for tt := float32(0.2); tt <= 0.8; tt += 0.05 {
				g := float64(atlasAt(res.BaseColor, testBoxUV([2]float32{0, 0}, 1.0/3, 0, s, tt)).G)
				sum += g
				sq += g * g
				n++
			}
		}
		m := sum / float64(n)
		return math.Sqrt(sq/float64(n) - m*m)
	}
	raw, half, flat := spread(0), spread(0.5), spread(1)
	if !(flat < raw*0.6) {
		t.Errorf("-flatten spread %.2f, without %.2f", flat, raw)
	}
	if !(half > flat && half < raw) {
		t.Errorf("-flatten=0.5 spread %.2f, not between %.2f and %.2f", half, flat, raw)
	}
}

// eachTexture calls visit with every texture field of the struct v, those of the structs in it included.
func eachTexture(path string, v reflect.Value, visit func(path string, v reflect.Value)) {
	for i := range v.NumField() {
		f, name := v.Field(i), path+v.Type().Field(i).Name
		if f.Type() == reflect.TypeFor[*scenemodel.Texture]() {
			visit(name, f)
		} else if f.Kind() == reflect.Struct {
			eachTexture(name+".", f, visit)
		}
	}
}

// droppedMaps returns the maps ds names as dropped.
func droppedMaps(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		if _, list, ok := strings.Cut(d.Message, "dropped: "); ok && d.Code == diag.CodeBakeInputIgnored {
			out = append(out, strings.Split(list, ", ")...)
		}
	}
	slices.Sort(out)
	return out
}

// TestProjectBakeDropsMapsOfOldUVs unwraps a box whose material has every map there is, one of them on the second UV set, which the unwrap replaces too: the new atlas carries the maps it can, and the others leave the material, each named in the diagnostics. It walks the textures a material has, so a slot NSGo Game adds is not forgotten.
func TestProjectBakeDropsMapsOfOldUVs(t *testing.T) {
	carried := []string{"BaseColorTexture", "MetallicRoughnessTexture", "RoughnessTexture", "NormalTexture", "OcclusionTexture", "EmissiveTexture"}
	// These are looked up by the light or the view, not at the surface's UVs.
	kept := []string{"Toon.Ramp", "Toon.MatcapTexture"}
	dropped := map[string]string{
		"ClearcoatTexture": "clear coat", "ClearcoatRoughnessTexture": "clear coat roughness", "ClearcoatNormalTexture": "clear coat normal",
		"TransmissionTexture": "transmission", "ThicknessTexture": "thickness", "SheenColorTexture": "sheen colour", "SheenRoughnessTexture": "sheen roughness",
		"SubsurfaceTexture": "subsurface", "SubsurfaceColorTexture": "subsurface colour", "SpecularTexture": "specular", "SpecularColorTexture": "specular colour",
		"IridescenceTexture": "iridescence", "IridescenceThicknessTexture": "iridescence thickness", "AnisotropyTexture": "anisotropy", "AnisotropyFlowMap": "anisotropy flow",
		"AlphaMap": "alpha", "BumpMap": "bump", "HeightTexture": "height", "DisplacementMap": "displacement", "DisplacementTexture": "displacement",
		"DetailAlbedoTexture": "detail", "DetailNormalTexture": "detail", "DetailMaskTexture": "detail mask", "TintMaskTexture": "tint mask",
		"OutlineWidthSource.Texture": "outline width", "Toon.ShadeMultiplyTexture": "toon shade", "Toon.ShadingShiftTexture": "toon shading shift",
		"Toon.RimMultiplyTexture": "toon rim", "Toon.FaceShadow.Map": "toon face shadow", "Toon.UVAnimationMaskTexture": "toon UV animation mask",
	}
	built := testBuilt(testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, [2]float32{0, 0}, 1.0/3))
	p := &built.Drawables[0].Parts[0]
	p.Mesh.UV2s = slices.Clone(p.Mesh.UVs)
	p.Material.LobeUVs = &scenemodel.MaterialLobeUVs{Clearcoat: render3d.TextureUV{UVSet: 1}}
	old := map[string]*scenemodel.Texture{}
	eachTexture("", reflect.ValueOf(&p.Material).Elem(), func(path string, v reflect.Value) {
		old[path] = flatTexture(color.NRGBA{128, 128, 255, 255})
		v.Set(reflect.ValueOf(old[path]))
	})
	front := testView(scenecore4.ViewFront, 120, 120, image.Rect(20, 20, 100, 100), solid(testRed))
	res, err := ProjectBake(context.Background(), built, []sceneproject.ProjectView{front}, sceneproject.ProjectOptions{Size: 128, UV: sceneproject.ProjectUVUnwrap, Register: sceneproject.ProjectRegisterNone})
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	eachTexture("", reflect.ValueOf(&built.Drawables[0].Parts[0].Material).Elem(), func(path string, v reflect.Value) {
		now := v.Interface().(*scenemodel.Texture)
		if stays := slices.Contains(kept, path); (now == old[path]) != stays {
			t.Errorf("%s: the material still has the map: %v, want %v", path, !stays, stays)
		}
		name, lost := dropped[path]
		if lost && !slices.Contains(want, name) {
			want = append(want, name)
		}
		if !lost && !slices.Contains(kept, path) && !slices.Contains(carried, path) {
			t.Errorf("%s: this test does not say what an unwrap does with it", path)
		}
	})
	slices.Sort(want)
	if got := droppedMaps(res.Diagnostics); !slices.Equal(got, want) {
		t.Errorf("the diagnostics name %q as dropped, want %q", got, want)
	}
}

// TestProjectBakeFaceTextureDropsMapsOfOldUVs paints over a character's own UVs with a face texture, which unwraps the face alone: the face loses its clear coat map, which is named, and the rest keeps it.
func TestProjectBakeFaceTextureDropsMapsOfOldUVs(t *testing.T) {
	view, _, _ := faceStripesView()
	b := testCharacter()
	bake := func(uv sceneproject.ProjectUV, face bool) sceneproject.ProjectResult {
		res, err := ProjectBake(context.Background(), b, []sceneproject.ProjectView{view}, sceneproject.ProjectOptions{Size: 256, UV: uv, Register: sceneproject.ProjectRegisterNone, FaceTexture: face})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	bake(sceneproject.ProjectUVUnwrap, false)
	coat := flatTexture(color.NRGBA{200, 0, 0, 255})
	for _, pp := range sceneproject.CollectProjectParts(b) {
		pp.P.Material.Clearcoat, pp.P.Material.ClearcoatTexture = 1, coat
	}
	res := bake(sceneproject.ProjectUVKeep, true)
	faces := 0
	for _, pp := range sceneproject.CollectProjectParts(b) {
		face := pp.P.Material.BaseColorTexture.Image == res.FaceColor
		if face {
			faces++
		}
		if has := pp.P.Material.ClearcoatTexture != nil; has == face {
			t.Errorf("part %s: samples the face texture %v, has the clear coat map %v", pp.P.Material.Name, face, has)
		}
	}
	if faces == 0 {
		t.Fatal("no face texture")
	}
	if got := droppedMaps(res.Diagnostics); !slices.Equal(got, []string{"clear coat"}) {
		t.Errorf("the diagnostics name %q as dropped, want the clear coat", got)
	}
}
