package scene

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/ktx2"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// bakeBoxPair bakes a 1 m box drawn with highMat onto an unwrapped low-poly copy of the same box at 64 texels and returns the result and the low-poly part.
func bakeBoxPair(t *testing.T, highMat scenemodel.Material, opts BakeMapsOptions, stripHighUV bool) (BakeMapsResult, *scenemodel.Part) {
	t.Helper()
	high := makeBoxBuilt("high", 0.5, 0.5, 0.5, highMat)
	if stripHighUV {
		high.Drawables[0].Parts[0].Mesh.UVs = nil
	}
	low := makeBoxBuilt("low", 0.5, 0.5, 0.5, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
	if _, err := ApplyMeshModifiers(low, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: 64, UnwrapAtlasMax: 128}); err != nil {
		t.Fatalf("unwrap: %v", err)
	}
	opts.Size = 64
	opts.AOSamples = 2
	res, err := BakeMaps(high, low, opts)
	if err != nil {
		t.Fatalf("BakeMaps: %v", err)
	}
	return res, &low.Drawables[0].Parts[0]
}

func solidImage(c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// splitImage is red on its left half and blue on its right half.
func splitImage() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if x < 8 {
				img.SetNRGBA(x, y, color.NRGBA{R: 230, G: 30, B: 30, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 30, G: 40, B: 230, A: 255})
			}
		}
	}
	return img
}

// redAndBlue reports whether img has a clearly red and a clearly blue pixel.
func redAndBlue(img *image.NRGBA) (red, blue bool) {
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
		if r > 150 && g < 90 && b < 90 {
			red = true
		}
		if b > 150 && r < 90 && g < 100 {
			blue = true
		}
	}
	return red, blue
}

func hasCode(ds []diag.Diagnostic, code, substr string) bool {
	for _, d := range ds {
		if d.Code == code && strings.Contains(d.Message, substr) {
			return true
		}
	}
	return false
}

// TestBakeMapsHighPolyNormalMap checks that a tilted high-poly normal map reaches the baked tangent-space normal map instead of the flat geometric normal.
func TestBakeMapsHighPolyNormalMap(t *testing.T) {
	// Tangent-space (0.7, 0, 0.7): tilted 45 degrees along the tangent.
	mat := scenemodel.Material{
		BaseColor:     math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:     0.5,
		NormalTexture: &scenemodel.Texture{Name: "tilt", Image: solidImage(color.NRGBA{R: 217, G: 128, B: 217, A: 255})},
		NormalScale:   1,
	}
	res, _ := bakeBoxPair(t, mat, BakeMapsOptions{Maps: BakeMapSet{Normal: true}}, false)
	img := res.Images["normal"]
	tilted := 0
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+2] < 235 {
			tilted++
		}
	}
	if frac := float64(tilted) / float64(len(img.Pix)/4); frac < 0.3 {
		t.Fatalf("only %.1f%% of normal texels carry the high-poly normal map's tilt", frac*100)
	}
}

// TestBakeMapsEmissive checks that emission (factor and texture) bakes into an emissive map that the low-poly material uses, with emission brighter than 1 carried by the factor.
func TestBakeMapsEmissive(t *testing.T) {
	mat := scenemodel.Material{
		BaseColor:       math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:       0.5,
		Emissive:        math3d.Vec3{X: 2, Y: 2, Z: 2},
		EmissiveTexture: &scenemodel.Texture{Name: "split", Image: splitImage()},
	}
	res, low := bakeBoxPair(t, mat, BakeMapsOptions{Maps: DefaultBakeMaps, AutoMaps: true}, false)
	em := res.Images["emissive"]
	if em == nil {
		t.Fatalf("default maps with AutoMaps baked no emissive map: %v", res.Maps)
	}
	if red, blue := redAndBlue(em); !red || !blue {
		t.Fatalf("emissive map lost the emissive texture (red=%v blue=%v)", red, blue)
	}
	if low.Material.EmissiveTexture == nil || low.Material.EmissiveTexture.Image != em {
		t.Fatal("low-poly material does not use the baked emissive map")
	}
	// The texture's brightest channel is sRGB 230 (linear 0.79), times the factor 2.
	if f := low.Material.Emissive.X; f < 1.5 || f > 1.65 {
		t.Fatalf("emissive factor %v, want the peak emission 1.58", f)
	}

	res, _ = bakeBoxPair(t, mat, BakeMapsOptions{Maps: DefaultBakeMaps}, false)
	if res.Images["emissive"] != nil || !hasCode(res.Diagnostics, diag.CodeBakeInputIgnored, "emissive") {
		t.Fatalf("an explicit map set without emissive must report the dropped emission, got %+v", res.Diagnostics)
	}
}

// TestBakeMapsOpacity checks that base color alpha bakes into an opacity map, the base color map's alpha and the low-poly material's alpha mode.
func TestBakeMapsOpacity(t *testing.T) {
	mat := scenemodel.Material{
		BaseColor:   math3d.Vec4{X: 1, Y: 1, Z: 1, W: 0.25},
		Roughness:   0.5,
		AlphaMode:   render3d.AlphaMask,
		AlphaCutoff: 0.4,
		DoubleSided: true,
	}
	res, low := bakeBoxPair(t, mat, BakeMapsOptions{Maps: DefaultBakeMaps, AutoMaps: true}, false)
	op := res.Images["opacity"]
	if op == nil {
		t.Fatalf("default maps with AutoMaps baked no opacity map: %v", res.Maps)
	}
	bc := res.Images["basecolor"]
	for i := 0; i < len(op.Pix); i += 4 {
		if a := op.Pix[i]; a < 60 || a > 68 {
			t.Fatalf("opacity texel %d = %d, want 64", i/4, a)
		}
		if bc.Pix[i+3] != op.Pix[i] {
			t.Fatalf("base color alpha %d differs from opacity %d at texel %d", bc.Pix[i+3], op.Pix[i], i/4)
		}
	}
	m := low.Material
	if m.AlphaMode != render3d.AlphaMask || m.AlphaCutoff != 0.4 || !m.DoubleSided {
		t.Fatalf("low-poly material alpha mode %v cutoff %v doubleSided %v, want mask 0.4 double-sided", m.AlphaMode, m.AlphaCutoff, m.DoubleSided)
	}

	res, _ = bakeBoxPair(t, mat, BakeMapsOptions{Maps: BakeMapSet{BaseColor: true}}, false)
	if !hasCode(res.Diagnostics, diag.CodeBakeInputIgnored, "opacity") {
		t.Fatalf("an explicit map set without opacity must report the dropped alpha, got %+v", res.Diagnostics)
	}
}

// TestBakeMapsTriplanar checks that a triplanar material, which reads no UVs, bakes its box-projected texture.
func TestBakeMapsTriplanar(t *testing.T) {
	mat := scenemodel.Material{
		BaseColor:        math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:        0.5,
		BaseColorTexture: &scenemodel.Texture{Name: "split", Image: splitImage(), Sampler: render3d.SamplerLinearRepeat()},
		Triplanar:        true,
	}
	res, _ := bakeBoxPair(t, mat, BakeMapsOptions{Maps: BakeMapSet{BaseColor: true}}, true)
	if red, blue := redAndBlue(res.Images["basecolor"]); !red || !blue {
		t.Fatalf("triplanar base color texture did not reach the baked map (red=%v blue=%v)", red, blue)
	}
}

// TestBakeMapsKTX2 checks that a KTX2 base color texture is decoded from its base level, and that one that cannot be decoded is reported instead of baking white.
func TestBakeMapsKTX2(t *testing.T) {
	data, err := ktx2.Encode(solidImage(color.NRGBA{R: 200, G: 20, B: 20, A: 255}), ktx2.Options{Format: ktx2.FormatRGBA8, SRGB: true})
	if err != nil {
		t.Fatal(err)
	}
	mat := scenemodel.Material{
		BaseColor:        math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:        0.5,
		BaseColorTexture: &scenemodel.Texture{Name: "red.ktx2", KTX2: &scenemodel.KTX2Data{Bytes: data}},
	}
	res, _ := bakeBoxPair(t, mat, BakeMapsOptions{Maps: BakeMapSet{BaseColor: true}}, false)
	bc := res.Images["basecolor"]
	if r, g, b := bc.Pix[0], bc.Pix[1], bc.Pix[2]; r < 190 || r > 210 || g > 30 || b > 30 {
		t.Fatalf("KTX2 base color baked as (%d, %d, %d), want (200, 20, 20)", r, g, b)
	}
	if len(res.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", res.Diagnostics)
	}

	mat.BaseColorTexture = &scenemodel.Texture{Name: "broken.ktx2", KTX2: &scenemodel.KTX2Data{Bytes: []byte("not a ktx2 file")}}
	res, _ = bakeBoxPair(t, mat, BakeMapsOptions{Maps: BakeMapSet{BaseColor: true}}, false)
	if !hasCode(res.Diagnostics, diag.CodeBakeInputIgnored, "broken.ktx2") {
		t.Fatalf("an undecodable KTX2 texture must be reported, got %+v", res.Diagnostics)
	}
}

// TestBakeMapsReportsUnsupportedMaterialInputs checks that a material input no baked map carries is reported once per object.
func TestBakeMapsReportsUnsupportedMaterialInputs(t *testing.T) {
	mat := scenemodel.Material{
		BaseColor:    math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:    0.5,
		Clearcoat:    1,
		Transmission: 0.5,
		AlphaMode:    render3d.AlphaBlend,
		Blend:        scenemodel.MaterialBlendAdd,
		CullFront:    true,
	}
	res, _ := bakeBoxPair(t, mat, BakeMapsOptions{Maps: BakeMapSet{BaseColor: true}}, false)
	for _, what := range []string{"clearcoat", "transmission", "add blending", "front-face culling"} {
		if !hasCode(res.Diagnostics, diag.CodeBakeInputIgnored, what) {
			t.Errorf("no %s diagnostic in %+v", what, res.Diagnostics)
		}
	}
}

// TestBakeTexSampler checks that a high-poly texture is read through its sampler's address modes and magnification filter, as the renderer reads it, instead of always repeating and blending.
func TestBakeTexSampler(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{B: 255, A: 255})
	sample := func(s render3d.SamplerOptions, u float64) [4]float64 {
		bt, err := newBakeTex(&scenemodel.Texture{Image: img, Sampler: s})
		if err != nil {
			t.Fatal(err)
		}
		return bt.sampleBilinear(u, 0.5, false)
	}
	linear := func(mode gpu.AddressMode) render3d.SamplerOptions {
		return render3d.SamplerOptions{MinFilter: gpu.FilterLinear, MagFilter: gpu.FilterLinear, AddressU: mode, AddressV: mode}
	}
	for _, tc := range []struct {
		name string
		s    render3d.SamplerOptions
		u    float64
		red  float64
	}{
		// Past the right edge: repeating blends back towards the red first texel, clamping holds the blue last one, and mirroring reads the blue one again.
		{"repeat", linear(gpu.AddressRepeat), 1.0, 0.5},
		{"clamp", linear(gpu.AddressClampToEdge), 1.2, 0},
		{"mirror", linear(gpu.AddressMirrorRepeat), 1.2, 0},
		{"mirror back", linear(gpu.AddressMirrorRepeat), 1.75, 1},
		// Nearest reads one texel whole where linear would blend both.
		{"nearest", render3d.SamplerOptions{MagFilter: gpu.FilterNearest, AddressU: gpu.AddressRepeat, AddressV: gpu.AddressRepeat}, 0.45, 1},
		{"linear", linear(gpu.AddressRepeat), 0.5, 0.5},
	} {
		if got := sample(tc.s, tc.u); math.Abs(got[0]-tc.red) > 1e-9 {
			t.Errorf("%s at u=%g: red %g, want %g", tc.name, tc.u, got[0], tc.red)
		}
	}
}
