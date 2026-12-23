package blendtests

import (
	"image/color"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendImageFormatsMatchBlender converts the image format fixture (testdata/gen/make_formats_fixtures.py), whose materials draw TGA (raw and run-length encoded), DDS and PSD images found beside the .blend, and holds each base colour texture to the PNG Blender's glTF exporter writes of the pixels Blender reads, colour and alpha within one step: upright as Blender shows them, and the PSD's merged composite opaque, as Blender reads it.
func TestConvertBlendImageFormatsMatchBlender(t *testing.T) {
	const dir = "../testdata/formats/"
	data, err := os.ReadFile(dir + "formats_b52.blend")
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
	wantData, err := os.ReadFile(dir + "formats_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	gotDoc, _ := loadGLBParts(t, glb)
	wantDoc, _ := loadGLBParts(t, wantData)
	gotImages, wantImages := glbImages(t, glb), glbImages(t, wantData)
	for _, name := range []string{"ramp_raw_tga", "ramp_rle_tga", "dds_ramp_dds", "psd_ramp_psd"} {
		gi, wi := baseColorImage(t, gotDoc, gotImages, name), baseColorImage(t, wantDoc, wantImages, name)
		if gi == nil || wi == nil || gi.Bounds() != wi.Bounds() {
			t.Errorf("%s: base colour %v, Blender's %v", name, gi, wi)
			continue
		}
	pixels:
		for y := range wi.Bounds().Dy() {
			for x := range wi.Bounds().Dx() {
				gc, wc := color.NRGBAModel.Convert(gi.At(x, y)).(color.NRGBA), color.NRGBAModel.Convert(wi.At(x, y)).(color.NRGBA)
				if max(absDiff(gc.R, wc.R), absDiff(gc.G, wc.G), absDiff(gc.B, wc.B), absDiff(gc.A, wc.A)) > 1 {
					t.Errorf("%s: pixel %d,%d %v, Blender's %v", name, x, y, gc, wc)
					break pixels
				}
			}
		}
	}
}
