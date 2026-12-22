package renderanime

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

// TestPathTraceGPUMatchesCPU renders the basic scene with the path tracer on the CPU, with the hardware GPU's fragment-shader traversal and, where the GPU has ray queries, with its RayQuery traversal: the GPU images may differ from the CPU one by noise, not by light, so their means agree over the frame and over every block of it.
func TestPathTraceGPUMatchesCPU(t *testing.T) {
	requireHardwareGPU(t)
	b := loadBasic(t)
	const w, h = 64, 36
	cam, ok := b.ActiveCamera(float32(w) / h)
	if !ok {
		t.Fatal("basic scene has no camera")
	}
	render := func(t *testing.T, hw bool, rayQuery bool) *lightbake.CameraImage {
		t.Helper()
		opts := lightbake.CameraRenderOptions{Width: w, Height: h, Samples: 64, Bounces: 2, Seed: 1}
		if hw {
			dev, info, err := rendercore.OpenPathDevice(rendercore.DeviceGPU)
			if err != nil {
				t.Skipf("no GPU path tracer: %v", err)
			}
			defer dev.Close()
			if rayQuery && !rendercore.PathRayQuery(dev) {
				t.Skipf("the %s GPU %q has no ray queries", info.Backend, info.Adapter)
			}
			opts.Hardware, opts.HardwareRayQuery = dev, rayQuery
			opts.HardwareShadows, opts.HardwareShading = !rayQuery, !rayQuery
		}
		ci, err := lightbake.RenderCamera(b, cam, opts)
		if err != nil {
			t.Fatal(err)
		}
		if hw && ci.HardwareReadbacks == 0 {
			t.Fatal("the GPU traced no ray batch")
		}
		return ci
	}
	cpu := render(t, false, false)
	for _, tc := range []struct {
		name     string
		rayQuery bool
	}{{"fragment", false}, {"rayquery", true}} {
		t.Run(tc.name, func(t *testing.T) {
			got := render(t, true, tc.rayQuery)
			// The GPU draws the CPU's samples, so only its float32 hits and half-float lighting move the means, by hundredths of a percent on an Apple M4 Pro; the bounds leave room for other GPUs and drivers.
			const bw, bh = 16, 12
			worst := 0.0
			for by := 0; by < h; by += bh {
				for bx := 0; bx < w; bx += bw {
					want, have := pathBlockMean(cpu, bx, by, bw, bh), pathBlockMean(got, bx, by, bw, bh)
					d := pathMeanDiff(want, have)
					worst = max(worst, d)
					if d > 0.08 {
						t.Errorf("block at %d,%d: mean %v on the GPU, %v on the CPU (%.1f%% apart)", bx, by, have, want, 100*d)
					}
				}
			}
			want, have := pathBlockMean(cpu, 0, 0, w, h), pathBlockMean(got, 0, 0, w, h)
			d := pathMeanDiff(want, have)
			if d > 0.02 {
				t.Errorf("frame mean %v on the GPU, %v on the CPU (%.1f%% apart)", have, want, 100*d)
			}
			t.Logf("frame means %.2f%% apart, blocks at most %.2f%%", 100*d, 100*worst)
		})
	}
}

// pathBlockMean is the mean linear radiance of the w x h block of ci at x, y.
func pathBlockMean(ci *lightbake.CameraImage, x, y, w, h int) math3d.Vec3 {
	var sum math3d.Vec3
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			sum = sum.Add(ci.Pix[j*ci.Width+i])
		}
	}
	return sum.Scale(1 / float32(w*h))
}

// pathMeanDiff is how far apart two mean radiances are, relative to the brighter one, summed over the channels.
func pathMeanDiff(a, b math3d.Vec3) float64 {
	d := math.Abs(float64(a.X-b.X)) + math.Abs(float64(a.Y-b.Y)) + math.Abs(float64(a.Z-b.Z))
	return d / max(float64(a.X+a.Y+a.Z), float64(b.X+b.Y+b.Z), 1e-6)
}
