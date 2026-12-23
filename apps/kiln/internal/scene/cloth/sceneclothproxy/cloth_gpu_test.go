package sceneclothproxy

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo/gpu"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
)

func openClothGPU(t testing.TB) *gpu.HardwareRenderer {
	hw, err := rendercore.NewHardwareRenderer(1, 1, gpu.FormatUndefined)
	if err != nil {
		t.Skipf("no hardware GPU: %v", err)
	}
	t.Cleanup(func() { hw.Close() })
	if !hw.Device().SupportsCompute() {
		t.Skip("the hardware GPU has no compute shaders")
	}
	return hw
}

// clothFrames returns every captured frame's vertex positions: the base mesh plus each morph target, or the base mesh alone for a static cloth.
func clothFrames(r *ClothSimResult) [][]math3d.Vec3 {
	d := r.Scene.Built.Drawables[0]
	base := d.Parts[0].Mesh.Positions
	targets := d.MorphTargets(0)
	if len(targets) == 0 {
		return [][]math3d.Vec3{base}
	}
	out := make([][]math3d.Vec3, len(targets))
	for f, tg := range targets {
		out[f] = make([]math3d.Vec3, len(base))
		for v := range base {
			out[f][v] = base[v].Add(tg.Positions[v])
		}
	}
	return out
}

// clothGPUvsCPU runs opts on both devices and returns the largest and the mean distance in metres between a vertex's CPU and GPU positions over every captured frame.
func clothGPUvsCPU(t *testing.T, hw *gpu.HardwareRenderer, opts ClothSimOptions) (cpu, gpuRes *ClothSimResult, worst, mean float64) {
	t.Helper()
	cpu, err := SimulateCloth(opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Hardware = hw
	gpuRes, err = SimulateCloth(opts)
	if err != nil {
		t.Fatal(err)
	}
	fc, fg := clothFrames(cpu), clothFrames(gpuRes)
	if len(fc) != len(fg) {
		t.Fatalf("GPU captured %d frames, CPU %d", len(fg), len(fc))
	}
	n := 0
	for f := range fc {
		for v := range fc[f] {
			d := float64(fc[f][v].Sub(fg[f][v]).Len())
			worst = max(worst, d)
			mean += d
			n++
		}
	}
	mean /= float64(n)
	return cpu, gpuRes, worst, mean
}

// TestClothGPUMatchesCPU runs windless cloth on both devices: a pinned curtain hanging under gravity, a drape falling onto the floor of TestClothSimFloorAndObstacleBVHCollision, and a looping, warmed-up banner of softer, more damped cloth. Both hang the pinned sheets from the same tethers, which leave the solvers' different convergence (XPBD compliance on the GPU, per-iteration PBD stiffness on the CPU) little room: the GPU, about 0.05% of the sheet's size from the CPU on average and 0.17% at worst on an Apple GPU, must keep each vertex within 0.25% of it on average and 1% at worst over every frame, keep the floor test's clearance and pins, and report floor contacts.
func TestClothGPUMatchesCPU(t *testing.T) {
	hw := openClothGPU(t)
	for _, tc := range []struct {
		name string
		opts ClothSimOptions
		// size is the sheet's larger side in metres.
		size float64
	}{
		{"curtain", ClothSimOptions{Preset: ClothPresetCurtain, ResX: 24, ResY: 24, Frames: 60}, 2.2},
		{"floor", ClothSimOptions{Preset: ClothPresetDrape, SizeW: 1.2, SizeH: 1.2, ResX: 10, ResY: 10, Frames: 40, HasFloorY: true, Thickness: clothSimF64(0.02)}, 1.2},
		{"banner", ClothSimOptions{Preset: ClothPresetBanner, ResX: 12, ResY: 20, Frames: 24, Animate: true, Loop: true, Warmup: 12, Stiffness: clothSimF64(0.6), Damping: clothSimF64(0.1), Substeps: 8, ShrinkMin: 0.05}, 1.8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cpu, g, worst, mean := clothGPUvsCPU(t, hw, tc.opts)
			t.Logf("vertex distance GPU-CPU: worst %.2f mm (%.2f%%), mean %.2f mm (%.2f%%); max displacement %.4f/%.4f m; bounds %v-%v / %v-%v; collision hits %d/%d",
				1e3*worst, 100*worst/tc.size, 1e3*mean, 100*mean/tc.size, cpu.Stats.MaxDisplacement, g.Stats.MaxDisplacement, cpu.Stats.BoundsMin, cpu.Stats.BoundsMax, g.Stats.BoundsMin, g.Stats.BoundsMax, cpu.Stats.CollisionHits, g.Stats.CollisionHits)
			if worst > 0.01*tc.size || mean > 0.0025*tc.size {
				t.Fatalf("GPU cloth strays from the CPU's by %.2f%% of its size at worst and %.2f%% on average, want within 1%% and 0.25%%", 100*worst/tc.size, 100*mean/tc.size)
			}
			if g.Stats.PinnedParticles != cpu.Stats.PinnedParticles || g.Stats.Constraints != cpu.Stats.Constraints {
				t.Fatalf("GPU pinned %d particles with %d constraints, CPU %d with %d", g.Stats.PinnedParticles, g.Stats.Constraints, cpu.Stats.PinnedParticles, cpu.Stats.Constraints)
			}
			if tc.opts.HasFloorY {
				if g.Stats.CollisionHits == 0 {
					t.Fatal("GPU reports no floor contacts")
				}
				if g.Stats.BoundsMin[1] < 0.02-1e-3 {
					t.Fatalf("GPU cloth penetrated the floor: minY = %v, want >= 0.02", g.Stats.BoundsMin[1])
				}
			}
		})
	}
}

// TestClothGPUGap holds the features gpuxpbd cannot simulate to the CPU solver: SimulateCloth refuses them on a GPU before touching it.
func TestClothGPUGap(t *testing.T) {
	if gap := ClothGPUGap(ClothSimOptions{HasFloorY: true, InternalSprings: &scenevertex.ClothInternalSprings{}, ShrinkMin: 0.1}); gap != "" {
		t.Fatalf("a windless cloth on the floor has gap %q, want none", gap)
	}
	for _, tc := range []struct {
		opts ClothSimOptions
		want string
	}{
		{ClothSimOptions{Wind: [3]float64{0, 0, 1}}, "aerodynamic wind"},
		{ClothSimOptions{CollideScene: makeClothTestBoxScene(t, 0, 0, 0, 1, 1, 1)}, "mesh obstacle"},
		{ClothSimOptions{Pressure: &scenevertex.ClothPressure{}}, "air pressure"},
		{ClothSimOptions{SelfCollision: &scenevertex.ClothSelfCollision{}}, "self collision"},
		{ClothSimOptions{Tear: &ClothTear{Threshold: 1.5}}, "tearing"},
		{ClothSimOptions{Body: &ClothBody{}}, "animated body"},
	} {
		if got := ClothGPUGap(tc.opts); got != tc.want {
			t.Errorf("ClothGPUGap = %q, want %q", got, tc.want)
		}
	}
	opts := ClothSimOptions{Wind: [3]float64{1, 0, 0}, Hardware: &gpu.HardwareRenderer{}}
	if _, err := SimulateCloth(opts); err == nil || !strings.Contains(err.Error(), "aerodynamic wind") {
		t.Fatalf("SimulateCloth with wind on a GPU: %v, want the wind gap", err)
	}
}
