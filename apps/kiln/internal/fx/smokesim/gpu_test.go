package smokesim

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo/gpu"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
)

func TestSmokeGPUGap(t *testing.T) {
	smoke := tinyOptions()
	smoke.Turbulence, smoke.Solver = 0, SolverNSGo
	for _, tc := range []struct {
		name string
		edit func(*BakeOptions)
		want string
	}{
		{"buoyant smoke", func(*BakeOptions) {}, ""},
		{"turbulence without emitters", func(o *BakeOptions) { o.Sim.Turbulence, o.Sim.Emitters = 0.3, nil }, ""},
		{"kiln's own solver", func(o *BakeOptions) { o.Sim.Solver = "" }, "sharp gas solver (-solver nsgo runs there)"},
		{"fire", func(o *BakeOptions) { o.Sim.Flow = FlowFire }, "fire"},
		{"fire and smoke", func(o *BakeOptions) { o.Sim.Flow = FlowBoth }, "fire"},
		{"motion vectors", func(o *BakeOptions) { o.Render.Motion = true }, "motion vectors"},
		{"emitter velocity", func(o *BakeOptions) { o.Sim.Emitters[0].Velocity = [3]float64{0, 1, 0} }, "emitter velocity"},
		{"turbulence", func(o *BakeOptions) { o.Sim.Turbulence = 0.3 }, "emitter turbulence"},
	} {
		o := BakeOptions{Sim: smoke, Render: gpuTestRender()}
		o.Sim.Emitters = append([]Emitter(nil), smoke.Emitters...)
		tc.edit(&o)
		if got := SmokeGPUGap(o); got != tc.want {
			t.Errorf("%s: SmokeGPUGap = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// gpuTestRender is testRender without the motion vectors the GPU cannot sample.
func gpuTestRender() RenderOptions {
	r := testRender()
	r.Motion = false
	return r
}

func openSmokeGPU(t testing.TB) *gpu.HardwareRenderer {
	hw, err := rendercore.NewHardwareRenderer(1, 1, gpu.FormatUndefined)
	if err != nil {
		t.Skipf("no hardware GPU: %v", err)
	}
	t.Cleanup(func() { hw.Close() })
	if d := hw.Device(); !d.SupportsCompute() || !d.SupportsTexture3D() {
		t.Skip("the hardware GPU has no compute shaders or 3D textures")
	}
	return hw
}

// TestSmokeGPUMatchesCPU bakes smoke on both devices and compares every frame's grids voxel by voxel: a buoyant plume with vorticity rising out of an open domain, and a box that bursts for half a second into a closed, dissipating domain over two substeps a frame. GPUDomain runs fluid3d's passes on its grid in float32, so the GPU drifts from the CPU only by its compilers' fused multiply-adds and division and square-root rounding: within 7.8e-6 of the peaks on an Apple M1 Max and 4.9e-6 on an AMD Radeon RX 6900 XT, and not a colour level apart. The bounds leave twice that for other GPUs.
func TestSmokeGPUMatchesCPU(t *testing.T) {
	hw := openSmokeGPU(t)
	plume := tinyOptions()
	plume.Res, plume.Domain, plume.Turbulence = 32, [3]float64{1, 2, 1}, 0
	burst := tinyOptions()
	plume.Solver, burst.Solver = SolverNSGo, SolverNSGo
	burst.Res, burst.Boundary, burst.Turbulence, burst.Dissipation = 24, BoundaryClosed, 0, 0.5
	burst.BuoyancyDensity = -0.5
	burst.Emitters = []Emitter{{Shape: ShapeBox, Center: [3]float64{0.1, 0.25, -0.05}, Size: [3]float64{0.3, 0.2, 0.25}, Temperature: 2, Density: 0.8, Burst: 0.5}}
	for _, tc := range []struct {
		name             string
		sim              Options
		frames, substeps int
	}{
		{"open plume", plume, 32, 1},
		{"closed burst", burst, 16, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := BakeOptions{Sim: tc.sim, Render: gpuTestRender(), Frames: tc.frames, Substeps: tc.substeps, FPS: 24, Volume: &VolumeOptions{Every: 1, Velocity: true}}
			cpu, err := Bake(o)
			if err != nil {
				t.Fatal(err)
			}
			o.Hardware = hw
			gpuRes, err := Bake(o)
			if err != nil {
				t.Fatal(err)
			}
			if gpuRes.Steps != cpu.Steps || len(gpuRes.Volumes) != len(cpu.Volumes) || gpuRes.Steps < 30 {
				t.Fatalf("GPU took %d steps and kept %d volumes, CPU %d and %d", gpuRes.Steps, len(gpuRes.Volumes), cpu.Steps, len(cpu.Volumes))
			}
			var peakT, peakV float64
			for _, v := range cpu.Volumes {
				for c := range v.Density {
					peakT = max(peakT, math.Abs(float64(v.Temperature[c])))
					for a := range 3 {
						peakV = max(peakV, math.Abs(float64(v.Velocity[c][a])))
					}
				}
			}
			var dens, temp, vel float64
			pix := 0
			for f, want := range cpu.Volumes {
				got := gpuRes.Volumes[f]
				for c := range want.Density {
					dens = max(dens, diff32(got.Density[c], want.Density[c]))
					temp = max(temp, diff32(got.Temperature[c], want.Temperature[c]))
					for a := range 3 {
						vel = max(vel, diff32(got.Velocity[c][a], want.Velocity[c][a]))
					}
				}
				for i, b := range cpu.Frames[f].Color.Pix {
					pix = max(pix, int(math.Abs(float64(b)-float64(gpuRes.Frames[f].Color.Pix[i]))))
				}
			}
			dens, temp, vel = dens/cpu.PeakDensity, temp/peakT, vel/peakV
			t.Logf("%s over %d steps: density %.3g, temperature %.3g and velocity %.3g of their peaks; colour %d levels", hw.Device().Adapter().Description, cpu.Steps, dens, temp, vel, pix)
			if !(cpu.PeakDensity > 0.1) || math.Abs(gpuRes.PeakDensity-cpu.PeakDensity) > 2e-5*cpu.PeakDensity {
				t.Fatalf("peak density %v on the GPU, %v on the CPU", gpuRes.PeakDensity, cpu.PeakDensity)
			}
			if dens > 2e-5 || temp > 2e-5 || vel > 2e-5 || pix > 1 {
				t.Fatalf("GPU drifted from the CPU by %.3g of the peak density, %.3g of the peak temperature and %.3g of the peak velocity, and %d colour levels; want 2e-5 and 1 level", dens, temp, vel, pix)
			}
		})
	}
}

// diff32 is |a - b|, infinite when either is NaN so a NaN fails every bound.
func diff32(a, b float32) float64 {
	d := math.Abs(float64(a) - float64(b))
	if math.IsNaN(d) {
		return math.Inf(1)
	}
	return d
}
