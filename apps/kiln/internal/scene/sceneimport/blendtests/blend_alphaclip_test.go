package blendtests

import (
	"image"
	"image/color"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendAlphaClipMatchesBlender converts the alpha clip fixture (testdata/gen/make_alphaclip_fixtures.py), whose materials clip their alpha with the Math nodes Blender 4.2 and later use in place of the Alpha Clip blend mode, and holds each material's alpha mode, cutoff, alpha factor and emission to Blender's glTF export of it, and the alpha of its base colour texture, the alpha before the clip, to the image Blender writes.
func TestConvertBlendAlphaClipMatchesBlender(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "alphaclip_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("reported %s %s: %s", d.Kind, d.Target, d.Detail)
	}
	wantData, err := os.ReadFile(dir + "alphaclip_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	gotDoc, _ := loadGLBParts(t, glb)
	wantDoc, _ := loadGLBParts(t, wantData)
	gotImages, wantImages := glbImages(t, glb), glbImages(t, wantData)
	got := map[string]gltf.Material{}
	for _, m := range gotDoc.Materials {
		got[m.Name] = m
	}
	if len(wantDoc.Materials) != 12 {
		t.Fatalf("Blender's export has %d materials, want 12", len(wantDoc.Materials))
	}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) <= 1e-6 }
	for _, w := range wantDoc.Materials {
		g, ok := got[w.Name]
		if !ok {
			t.Errorf("no material %s", w.Name)
			continue
		}
		t.Logf("%s: %s %.4g, alpha %.4g; Blender's %s %.4g, alpha %.4g", w.Name, g.AlphaMode, g.AlphaCutoff, g.BaseColorFactor.W, w.AlphaMode, w.AlphaCutoff, w.BaseColorFactor.W)
		if g.AlphaMode != w.AlphaMode || w.AlphaMode == gltf.AlphaMask && !near(g.AlphaCutoff, w.AlphaCutoff) {
			t.Errorf("%s: alpha %s cut at %v, Blender's %s cut at %v", w.Name, g.AlphaMode, g.AlphaCutoff, w.AlphaMode, w.AlphaCutoff)
		}
		if !near(g.BaseColorFactor.W, w.BaseColorFactor.W) || g.EmissiveFactor != w.EmissiveFactor {
			t.Errorf("%s: alpha factor %v and emission %v, Blender's %v and %v", w.Name, g.BaseColorFactor.W, g.EmissiveFactor, w.BaseColorFactor.W, w.EmissiveFactor)
		}
		if (g.BaseColorTexture == nil) != (w.BaseColorTexture == nil) {
			t.Errorf("%s: base colour texture %v, Blender's %v", w.Name, g.BaseColorTexture != nil, w.BaseColorTexture != nil)
			continue
		}
		// Blender writes the image of not_clip's 0.9 - alpha as it is, where kiln bakes the alpha it gives.
		if w.BaseColorTexture == nil || w.Name == "not_clip" {
			continue
		}
		gi, wi := baseColorImage(t, gotDoc, gotImages, w.Name), baseColorImage(t, wantDoc, wantImages, w.Name)
		if gi.Bounds() != wi.Bounds() {
			t.Errorf("%s: base colour %v, Blender's %v", w.Name, gi.Bounds(), wi.Bounds())
			continue
		}
		if x, y, ok := alphaDiffers(gi, wi); ok {
			t.Errorf("%s: alpha at %d,%d is %v, Blender's %v", w.Name, x, y, gi.At(x, y), wi.At(x, y))
		}
	}
}

// alphaDiffers returns the first pixel whose straight alpha differs by more than one between a and b.
func alphaDiffers(a, b image.Image) (int, int, bool) {
	for y := range b.Bounds().Dy() {
		for x := range b.Bounds().Dx() {
			ga, wa := color.NRGBAModel.Convert(a.At(x, y)).(color.NRGBA).A, color.NRGBAModel.Convert(b.At(x, y)).(color.NRGBA).A
			if absDiff(ga, wa) > 1 {
				return x, y, true
			}
		}
	}
	return 0, 0, false
}
