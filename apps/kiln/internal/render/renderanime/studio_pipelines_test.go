package renderanime

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo/gpu"
)

// TestStudioProbeSharesThePicturesPipeline holds the ray that finds out whether the GPU can draw a studio to the pipeline its picture needs anyway: a driver may take seconds to compile one the first time.
func TestStudioProbeSharesThePicturesPipeline(t *testing.T) {
	requireHardwareGPU(t)
	b := loadBasic(t)
	cam, ok := b.ActiveCamera(1)
	if !ok {
		t.Fatal("basic scene has no camera")
	}
	dev, info, err := rendercore.OpenPathTracer(rendercore.DeviceGPU)
	if err != nil {
		t.Fatal(err)
	}
	if dev == nil {
		t.Skipf("no GPU path tracer: %s", info.Fallback)
	}
	defer dev.Close()
	room, err := render3d.NewHDRCubemap(4)
	if err != nil {
		t.Fatal(err)
	}
	// A ceiling brighter than the walls, as the tracer samples no sky that is as bright everywhere.
	for face := range room.Faces {
		light := float32(0.5)
		if gpu.CubeFace(face) == gpu.CubeFacePosY {
			light = 10
		}
		for i := range room.Faces[face] {
			room.Set(gpu.CubeFace(face), i%4, i/4, [3]float32{light, light, light})
		}
	}
	lit := *b
	lit.Environment.Present, lit.Environment.IBLIntensity = true, 1
	in := rendercore.Studio{Room: room}
	pipelines := func(t *testing.T, dir string) int {
		t.Helper()
		files, err := filepath.Glob(filepath.Join(dir, "*.bin"))
		if err != nil {
			t.Fatal(err)
		}
		return len(files)
	}
	for name, opts := range map[string]lightbake.CameraRenderOptions{
		"plain":    {},
		"adaptive": {AdaptiveError: 0.05},
		"denoised": {Passes: lightbake.PassDenoise},
	} {
		t.Run(name, func(t *testing.T) {
			opts.Width, opts.Height, opts.Samples, opts.Bounces, opts.Seed = 8, 8, 4, 1, 1
			opts.Hardware, opts.HardwareRayQuery, opts.HardwareWholePaths = dev, true, true
			// A cache with a folder leaves one file there for each pipeline.
			dir := t.TempDir()
			cache, err := gpu.NewPipelineCache(dir)
			if err != nil {
				t.Fatal(err)
			}
			dev.Device().SetPipelineCache(cache)
			defer dev.Device().SetPipelineCache(nil)
			tracer := new(rendercore.Tracer)
			defer tracer.Close()
			gap, err := rendercore.StudioDeviceGap(tracer, &lit, cam, opts, in)
			if err != nil || gap.Reason != "" {
				t.Fatalf("StudioDeviceGap = %+v, %v", gap, err)
			}
			if n := pipelines(t, dir); n != 1 {
				t.Errorf("the probe compiles %d pipelines, want 1", n)
			}
			if _, _, err := rendercore.TraceStudio(tracer, &lit, cam, opts, in, nil); err != nil {
				t.Fatal(err)
			}
			if n := pipelines(t, dir); n != 2 {
				t.Errorf("the studio compiles %d pipelines, want 2: the picture's and its coverage's", n)
			}
		})
	}
}
