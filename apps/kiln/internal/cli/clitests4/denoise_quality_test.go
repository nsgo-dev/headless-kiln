package clitests4

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
)

// TestDenoiseCloserToReference path traces a small Cornell-style room, lit only by a point light and its interreflections, at 4 and 16 samples per pixel and measures each result's root-mean-square error over 8-bit sRGB channels against a 1024-sample reference (another seed). The regression filter must cut the error of the À-Trous filter by at least a fifth, the default network that of the regression by a third, and all must beat the noisy render. Rendering twice must give the same bytes.
func TestDenoiseCloserToReference(t *testing.T) {
	scene := filepath.Join("testdata", "denoise-room.scene.yaml")
	dir := t.TempDir()
	render := func(name string, args ...string) *image.RGBA {
		out := filepath.Join(dir, name)
		args = append([]string{"render", scene, "-size", "128x72", "-renderer", "pathtrace", "-device", "cpu", "-o", out}, args...)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d: %s", args, code, stderr)
		}
		return clitest1.ReadPNG(t, out)
	}
	ref := render("ref.png", "-spp", "1024", "-seed", "7")
	for _, spp := range []string{"4", "16"} {
		raw := rmse(render("raw"+spp+".png", "-spp", spp), ref)
		atrous := rmse(render("atrous"+spp+".png", "-spp", spp, "-denoise", "-denoise-filter", "atrous"), ref)
		regression := rmse(render("regression"+spp+".png", "-spp", spp, "-denoise", "-denoise-filter", "regression"), ref)
		got := render("network"+spp+".png", "-spp", spp, "-denoise")
		network := rmse(got, ref)
		t.Logf("-spp %s: RMSE noisy %.2f, atrous %.2f, regression %.2f, network %.2f", spp, raw, atrous, regression, network)
		if regression > 0.8*atrous {
			t.Errorf("-spp %s: regression RMSE %.2f is not at most 80%% of the À-Trous RMSE %.2f", spp, regression, atrous)
		}
		if network > 0.67*regression {
			t.Errorf("-spp %s: network RMSE %.2f is not at most two thirds of the regression's %.2f", spp, network, regression)
		}
		if atrous >= raw || regression >= raw {
			t.Errorf("-spp %s: denoised RMSE (atrous %.2f, regression %.2f) not below the noisy %.2f", spp, atrous, regression, raw)
		}
		again := render("again"+spp+".png", "-spp", spp, "-denoise")
		if string(again.Pix) != string(got.Pix) {
			t.Errorf("-spp %s -denoise: two renders differ", spp)
		}
	}
}

// rmse is the root-mean-square difference of a and b over their RGB channels, in 8-bit units.
func rmse(a, b *image.RGBA) float64 {
	var sum float64
	var n int
	for i := range a.Pix {
		if i%4 == 3 {
			continue
		}
		d := float64(a.Pix[i]) - float64(b.Pix[i])
		sum += d * d
		n++
	}
	return math.Sqrt(sum / float64(n))
}

// denoiseTextureScene is a wall of two halves under an even sky and a lamp: a checker with cells little wider than a pixel on the left, a slanted edge between two greys on the right.
const denoiseTextureScene = `version: 4
name: Textures
environment:
  ambientIntensity: 0.4
  tonemapping: none
layers:
  - name: main
    objects:
      - {id: cam, posZ: 2, camera: {fov: 45, current: true}}
      - {id: lamp, x: 0.3, "y": 0.6, posZ: 1.2, light: {kind: point, color: '#ffffff', intensity: 2, range: 9, shadows: true}}
      - {id: left, x: -0.75, rotX: 1.5708, scaleX: 1.5, scaleZ: 1.7, mesh: plane, material: checker.material.yaml}
      - {id: right, x: 0.75, rotX: 1.5708, scaleX: 1.5, scaleZ: 1.7, mesh: plane, material: edge.material.yaml}
`

// TestDenoiseKeepsAntialiasing checks that the denoised picture keeps the antialiasing of the noisy one on every device: a checker too fine for the pixels averages to an even grey without moire, and the pixels along a slanted edge in a texture take the values between its sides. Guides with one sample at the pixel's centre fail both.
func TestDenoiseKeepsAntialiasing(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, at func(x, y int) uint8) {
		t.Helper()
		img := image.NewGray(image.Rect(0, 0, 192, 192))
		for i := range img.Pix {
			img.Pix[i] = at(i%192, i/192)
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".material.yaml"), []byte("type: material\nversion: 1\nbaseColor: '#ffffff'\nroughness: 1\ntexture: "+name+".png\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pick := func(light bool) uint8 {
		if light {
			return 200
		}
		return 60
	}
	write("checker", func(x, y int) uint8 { return pick((x/4+y/4)%2 == 0) })
	write("edge", func(x, y int) uint8 { return pick(10*y+3*x > 1250) })
	scene := filepath.Join(dir, "textures.scene.yaml")
	if err := os.WriteFile(scene, []byte(denoiseTextureScene), 0o644); err != nil {
		t.Fatal(err)
	}
	const w, h = 128, 72
	render := func(device string, args ...string) (*image.RGBA, string) {
		t.Helper()
		out := filepath.Join(dir, "r.png")
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"render", scene, "-size", "128x72", "-renderer", "pathtrace", "-device", device, "-json", "-o", out}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("-device %s %v: exit %d: %s", device, args, code, stderr)
		}
		var doc climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &doc)
		return clitest1.ReadPNG(t, out), doc.Device
	}
	ref, _ := render(rendercore.DeviceCPU, "-spp", "512", "-seed", "7")
	luma := func(c color.RGBA) float64 { return (float64(c.R) + float64(c.G) + float64(c.B)) / 3 }
	// Blocks of 6 pixels show a pattern coarser than the checker, and none of its cells.
	coarse := func(img *image.RGBA) float64 {
		worst := 0.0
		for y := 6; y+6 <= h-6; y += 6 {
			for x := 6; x+6 <= w/2-4; x += 6 {
				r := image.Rect(x, y, x+6, y+6)
				worst = max(worst, math.Abs(meanLuma(img, r)-meanLuma(ref, r)))
			}
		}
		return worst
	}
	// Each column right of the middle crosses the edge once, at some height the pixels there have to tell.
	between := func(img *image.RGBA) int {
		n := 0
		for x := w/2 + 4; x < w-4; x++ {
			top, bottom := luma(img.RGBAAt(x, 6)), luma(img.RGBAAt(x, h-7))
			lo, hi := min(top, bottom), max(top, bottom)
			for y := 6; y < h-6; y++ {
				if f := (luma(img.RGBAAt(x, y)) - lo) / (hi - lo); f > 0.2 && f < 0.8 {
					n++
				}
			}
		}
		return n
	}
	want := between(ref)
	if want < 20 {
		t.Fatalf("only %d pixels of the reference lie between the sides of the edge", want)
	}
	check := func(t *testing.T, img *image.RGBA) {
		t.Helper()
		if d := coarse(img); d > 5 {
			t.Errorf("the checker is %.1f levels off in places, want an even grey", d)
		}
		if n := between(img); n < want*7/10 || n > want*3/2 {
			t.Errorf("%d pixels lie between the sides of the edge, want about %d", n, want)
		}
	}
	t.Run("cpu", func(t *testing.T) {
		img, _ := render(rendercore.DeviceCPU, "-spp", "32", "-denoise")
		check(t, img)
	})
	t.Run("gpu", func(t *testing.T) {
		img, device := render(rendercore.DeviceAuto, "-spp", "32", "-denoise")
		if device != rendercore.DeviceGPU {
			t.Skip("no hardware GPU with ray queries path-traces")
		}
		check(t, img)
	})
}

// TestDenoiseFilterFlag checks that -denoise-filter takes only the known filters and only with -denoise.
func TestDenoiseFilterFlag(t *testing.T) {
	scene := filepath.Join("testdata", "denoise-room.scene.yaml")
	out := filepath.Join(t.TempDir(), "a.png")
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"-renderer", "pathtrace", "-spp", "1", "-denoise", "-denoise-filter", "atrous"}, clicore.ExitOK},
		{[]string{"-renderer", "pathtrace", "-spp", "1", "-denoise", "-denoise-filter", "regression"}, clicore.ExitOK},
		{[]string{"-renderer", "pathtrace", "-spp", "1", "-denoise", "-denoise-filter", "network"}, clicore.ExitOK},
		{[]string{"-renderer", "pathtrace", "-spp", "1", "-denoise", "-denoise-albedo=false"}, clicore.ExitUsage},
		{[]string{"-renderer", "pathtrace", "-spp", "1", "-denoise", "-denoise-filter", "oidn"}, clicore.ExitUsage},
		{[]string{"-renderer", "pathtrace", "-spp", "1", "-denoise-filter", "atrous"}, clicore.ExitUsage},
		{[]string{"-denoise-filter", "atrous"}, clicore.ExitUsage},
	} {
		args := append([]string{"render", scene, "-size", "16x9", "-o", out}, tc.args...)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != tc.want {
			t.Errorf("%v: exit %d, want %d: %s", tc.args, code, tc.want, stderr)
		}
	}
}
