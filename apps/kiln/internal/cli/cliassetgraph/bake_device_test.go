package cliassetgraph_test

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
)

// TestBakeGPUMatchesCPU bakes the room on the CPU and with ray queries on the hardware GPU and holds the GPU's lightmap to the CPU's: the two draw different random samples, so they agree in the mean, block by block, rather than texel by texel.
func TestBakeGPUMatchesCPU(t *testing.T) {
	bake := func(device string) (cliassetgraph.BakeResult, []float64, int) {
		dir := t.TempDir()
		scenePath := filepath.Join(dir, "room.scene.yaml")
		if err := os.WriteFile(scenePath, []byte(clitest1.BakeRoomScene), 0o644); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := clitest1.RunCapture(t, "bake", scenePath, "-resolution", "128", "-texels-per-unit", "16", "-samples", "64", "-device", device, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("bake -device %s: exit %d, stderr=%s, stdout=%s", device, code, stderr, stdout)
		}
		var doc cliassetgraph.BakeResult
		clitest1.DecodeOne(t, stdout, &doc)
		f, err := os.Open(filepath.Join(dir, "room.lightmap_0.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return doc, rgbmLuminance(img), img.Bounds().Dx()
	}
	gpuDoc, gpuLum, w := bake(rendercore.DeviceAuto)
	if gpuDoc.Device != rendercore.DeviceGPU {
		t.Skipf("no hardware GPU with ray queries bakes: %s", gpuDoc.DeviceFallback)
	}
	_, cpuLum, _ := bake(rendercore.DeviceCPU)
	if len(gpuLum) != len(cpuLum) {
		t.Fatalf("atlas sizes differ: %d and %d texels", len(gpuLum), len(cpuLum))
	}
	const block = 8
	var cpuSum, gpuSum, worst float64
	for by := 0; by < w; by += block {
		for bx := 0; bx < w; bx += block {
			var c, g float64
			for y := by; y < by+block; y++ {
				for x := bx; x < bx+block; x++ {
					c += cpuLum[y*w+x]
					g += gpuLum[y*w+x]
				}
			}
			cpuSum += c
			gpuSum += g
			if c > 0.05*block*block {
				worst = max(worst, math.Abs(g-c)/c)
			}
		}
	}
	frame := math.Abs(gpuSum-cpuSum) / cpuSum
	t.Logf("gpu %s %q: frame mean %.2f%% off the cpu, worst lit %dx%d block %.2f%%", gpuDoc.DeviceBackend, gpuDoc.DeviceAdapter, 100*frame, block, block, 100*worst)
	if frame > 0.02 || worst > 0.08 {
		t.Errorf("gpu lightmap is %.2f%% off the cpu's in the mean and %.2f%% in its worst block, want within 2%% and 8%%", 100*frame, 100*worst)
	}
}

// rgbmLuminance decodes an RGBM lightmap atlas, whose alpha scales its colour up to render3d.DefaultRGBMMaxRange, to one luminance per texel.
func rgbmLuminance(img image.Image) []float64 {
	b := img.Bounds()
	out := make([]float64, 0, b.Dx()*b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			m := float64(c.A) / 255 * float64(render3d.DefaultRGBMMaxRange)
			out = append(out, m*(0.2126*float64(c.R)+0.7152*float64(c.G)+0.0722*float64(c.B))/255)
		}
	}
	return out
}

// TestBakeReportsCPUFallback bakes a room lit by a light with a radius, which NSGo Game's ray-query baker turns down, on the hardware GPU: the JSON names the CPU as the device that baked and says why.
func TestBakeReportsCPUFallback(t *testing.T) {
	scenePath := filepath.Join(t.TempDir(), "room.scene.yaml")
	scene := strings.Replace(clitest1.BakeRoomScene, "kind: directional", "kind: point\n          radius: 0.2", 1)
	if err := os.WriteFile(scenePath, []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	hw, info, err := rendercore.OpenRayQueryDevice(rendercore.DeviceAuto)
	if err != nil {
		t.Fatal(err)
	}
	if hw == nil {
		t.Skipf("no hardware GPU with ray queries: %s", info.Fallback)
	}
	hw.Close()
	code, stdout, stderr := clitest1.RunCapture(t, "bake", scenePath, "-resolution", "64", "-texels-per-unit", "4", "-samples", "4", "-no-probes", "-device", "gpu", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s, stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stderr, "finite radius") {
		t.Errorf("stderr %q, want it to say that -device gpu baked on the cpu", stderr)
	}
	var doc cliassetgraph.BakeResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.Device != rendercore.DeviceCPU || doc.DeviceBackend != rendercore.BackendSoftware || !strings.Contains(doc.DeviceFallback, "finite radius") {
		t.Errorf("device %q (%s), fallback %q, want the cpu because of the light's radius", doc.Device, doc.DeviceBackend, doc.DeviceFallback)
	}
}
