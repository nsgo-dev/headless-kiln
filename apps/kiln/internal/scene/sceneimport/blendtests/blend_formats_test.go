package blendtests

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendImageFormatsMatchBlender converts the image format fixture (testdata/gen/make_formats_fixtures.py), whose materials draw TGA (raw and run-length encoded), DDS, PSD, DPX (8, 10, 12 and 16 bits, luma, RGB and RGBA, packed and filled, in both byte orders), Cineon, IRIS (8 and 16 bits) and AVIF (8, 10 and 12 bits, grey, RGB and RGBA) images found beside the .blend, and holds each base colour texture, colour and alpha within one step, to the colour Blender draws: the TGAs, DDS and PSD to the PNGs Blender's glTF exporter writes of them, upright as Blender shows them and the PSD's merged composite opaque, and the DPX, Cineon, IRIS and AVIF images to the pixels Blender reads from them, which its exporter does not write as it draws them, encoded as sRGB where Blender reads them as linear or as floats and with the alpha divided out where Blender multiplies it in, the Cineon densities converted as Blender converts them.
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
	pixData, err := os.ReadFile(dir + "formats_b52_pixels.json")
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]struct {
		Float, Linear, Premul bool
		Pixels                []float64
	}
	if err := json.Unmarshal(pixData, &decoded); err != nil {
		t.Fatal(err)
	}
	gotDoc, _ := loadGLBParts(t, glb)
	wantDoc, _ := loadGLBParts(t, wantData)
	gotImages, wantImages := glbImages(t, glb), glbImages(t, wantData)
	for _, file := range []string{"ramp_raw.tga", "ramp_rle.tga", "dds_ramp.dds", "psd_ramp.psd", "ramp8.dpx", "ramp10.dpx", "ramp12.dpx", "ramp_bw10.dpx", "dpx_be10b.dpx", "dpx_luma16.dpx", "ramp.cin", "cin_q1.cin", "ramp.rgb", "iris16.sgi", "ramp.avif", "ramp10.avif", "ramp12.avif", "ramp_bw.avif"} {
		name := strings.ReplaceAll(file, ".", "_")
		gi, wi := baseColorImage(t, gotDoc, gotImages, name), baseColorImage(t, wantDoc, wantImages, name)
		if px, ok := decoded[file]; ok && wi != nil {
			wi = blenderDraws(wi.Bounds(), px.Pixels, px.Float, px.Linear, px.Premul)
		}
		if gi == nil || wi == nil || gi.Bounds() != wi.Bounds() {
			t.Errorf("%s: base colour %v, Blender's %v", name, gi, wi)
			continue
		}
		tol := uint8(1)
		if file == "ramp10.avif" || file == "ramp12.avif" {
			// gav1d interpolates the 4:2:0 chroma of images deeper than 8 bits where Blender takes the nearest sample, up to 38 levels apart on this ramp's edges, until it can upsample by nearest neighbour (https://github.com/gen2brain/gav1d/pull/6).
			tol = 40
		}
		worst := uint8(0)
		for y := range wi.Bounds().Dy() {
			for x := range wi.Bounds().Dx() {
				gc, wc := color.NRGBAModel.Convert(gi.At(x, y)).(color.NRGBA), color.NRGBAModel.Convert(wi.At(x, y)).(color.NRGBA)
				d := max(absDiff(gc.R, wc.R), absDiff(gc.G, wc.G), absDiff(gc.B, wc.B), absDiff(gc.A, wc.A))
				if d > tol && d > worst {
					t.Errorf("%s: pixel %d,%d %v, Blender's %v", name, x, y, gc, wc)
				}
				worst = max(worst, d)
			}
		}
		if strings.HasSuffix(file, ".avif") {
			t.Logf("%s: at most %d levels from Blender", name, worst)
		}
	}
}

// blenderDraws returns the straight sRGB colour Cycles draws of the RGBA pixels Blender reads from an image whose Alpha the material uses, rows top down: a float image's, which Blender premultiplies and takes to linear, with the alpha divided out and encoded, an 8-bit one's encoded where it is linear, and an 8-bit premultiplied one's, whose alpha Blender has divided out, with it divided out again, as Cycles does.
func blenderDraws(b image.Rectangle, pix []float64, float, linear, premul bool) *image.NRGBA {
	img := image.NewNRGBA(b)
	for i := range len(pix) / 4 {
		p := pix[4*i : 4*i+4]
		for c := range 4 {
			v := p[c]
			if c < 3 {
				if (float || premul) && p[3] > 0 {
					v /= p[3]
				}
				if float || linear {
					v = linearToSRGB(v)
				}
			}
			img.Pix[4*i+c] = uint8(math.Round(255 * min(max(v, 0), 1)))
		}
	}
	return img
}

func linearToSRGB(v float64) float64 {
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}
