package sceneboids

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo/gpu"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
)

func openLiquidGPU(t testing.TB) *gpu.HardwareRenderer {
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

func meanParticle(ps []LiquidParticle) [3]float64 {
	var m [3]float64
	for _, p := range ps {
		for c := range 3 {
			m[c] += float64(p.Pos[c])
		}
	}
	for c := range 3 {
		m[c] /= float64(max(len(ps), 1))
	}
	return m
}

// TestLiquidGPUMatchesCPU runs the dam break against a rock on both devices: the GPU must keep every particle, hold the CPU's volume and settle as the CPU does, keep out of the rock and follow the CPU's flow.
func TestLiquidGPUMatchesCPU(t *testing.T) {
	hw := openLiquidGPU(t)
	opts := liquidOpts(40)
	opts.Resolution = 16
	cpu, err := BakeLiquid(liquidDamScene(t, true), opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Hardware = hw
	gpuRes, err := BakeLiquid(liquidDamScene(t, true), opts)
	if err != nil {
		t.Fatal(err)
	}
	h := cpu.Stats.CellSize
	var worstVol, worstMean float64
	for f := range cpu.Stats.PerFrame {
		c, g := cpu.Stats.PerFrame[f], gpuRes.Stats.PerFrame[f]
		if g.Particles != c.Particles {
			t.Fatalf("frame %d: GPU kept %d particles, CPU %d", f, g.Particles, c.Particles)
		}
		worstVol = max(worstVol, math.Abs(g.Volume-c.Volume)/c.Volume)
		mc, mg := meanParticle(cpu.Particles[f]), meanParticle(gpuRes.Particles[f])
		worstMean = max(worstMean, math.Sqrt((mc[0]-mg[0])*(mc[0]-mg[0])+(mc[1]-mg[1])*(mc[1]-mg[1])+(mc[2]-mg[2])*(mc[2]-mg[2]))/h)
		t.Logf("frame %2d: substeps %d/%d volume %.4f/%.4f mean %.3v/%.3v", f, c.Substeps, g.Substeps, c.Volume, g.Volume, mc, mg)
	}
	t.Logf("worst volume difference %.2f%%, worst mean particle distance %.3f cells", 100*worstVol, worstMean)
	if worstVol > 0.1 {
		t.Fatalf("GPU surface volume strays %.1f%% from the CPU's, want within 10%%", 100*worstVol)
	}
	if worstMean > 0.5 {
		t.Fatalf("GPU liquid's centre strays %.2f cells from the CPU's, want within 0.5", worstMean)
	}
	n := len(gpuRes.Particles)
	var0, var1 := surfaceHeightVariance(gpuRes.Particles[0], 12), surfaceHeightVariance(gpuRes.Particles[n-1], 12)
	if var1 > 0.25*var0 {
		t.Fatalf("GPU surface height variance %.5f -> %.5f, want the liquid to level out", var0, var1)
	}
	tol := 0.01 * h
	for f, ps := range gpuRes.Particles {
		for _, p := range ps {
			x, y, z := float64(p.Pos[0]), float64(p.Pos[1]), float64(p.Pos[2])
			if x > 0.1+tol && x < 0.4-tol && y < 0.3-tol && z > -0.15+tol && z < 0.15-tol {
				t.Fatalf("frame %d: GPU particle %v inside the rock", f, p.Pos)
			}
		}
	}
}

// TestLiquidGPUInflowAndViscosity runs a viscous inflow on both devices: the GPU must seed as many particles as the CPU, within 5%, and stop when the inflow does.
func TestLiquidGPUInflowAndViscosity(t *testing.T) {
	hw := openLiquidGPU(t)
	scene := func() string {
		return `      - id: domain
        "y": 0.5
        mesh: box
      - id: inflow
        "y": 0.8
        scaleX: 0.2
        scaleY: 0.2
        scaleZ: 0.2
        mesh: sphere
`
	}
	opts := liquidOpts(16)
	opts.Velocity = [3]float64{0, -1, 0}
	opts.InflowFrames = 8
	opts.Viscosity = 2e-3
	cpu, err := BakeLiquid(loadRigidScene(t, scene()), opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Hardware = hw
	gpuRes, err := BakeLiquid(loadRigidScene(t, scene()), opts)
	if err != nil {
		t.Fatal(err)
	}
	for f := range cpu.Stats.PerFrame {
		c, g := cpu.Stats.PerFrame[f], gpuRes.Stats.PerFrame[f]
		t.Logf("frame %2d: particles %d/%d volume %.4f/%.4f", f, c.Particles, g.Particles, c.Volume, g.Volume)
		if math.Abs(float64(g.Particles-c.Particles)) > 0.05*float64(c.Particles) {
			t.Fatalf("frame %d: GPU has %d particles, CPU %d", f, g.Particles, c.Particles)
		}
	}
	pf := gpuRes.Stats.PerFrame
	if pf[15].Particles != pf[9].Particles {
		t.Fatalf("GPU particles grew from %d to %d after the inflow stopped", pf[9].Particles, pf[15].Particles)
	}
}

// TestLiquidWGSLCompiles compiles the shaders on machines without a GPU too, since NSGo refuses WGSL only when a shader is created.
func TestLiquidWGSLCompiles(t *testing.T) {
	if _, err := gpu.CompileWGSL(liquidGPUSource()); err != nil {
		t.Fatal(err)
	}
}
