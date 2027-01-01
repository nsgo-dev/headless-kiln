package renderlookdev

import (
	"image"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
)

// denoiseTestScene is a floor under a row of spheres, seen from above and in front, so the image holds flat and curved surfaces, object edges and background.
func denoiseTestScene(t testing.TB) (*scenemodel.Built, *scene3d.Camera) {
	b := &scenemodel.Built{}
	add := func(name, prim string, pos, sz math3d.Vec3) {
		m, err := scenemodel.PrimitiveMesh(prim)
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range m.Positions {
			m.Positions[i] = math3d.Vec3{X: p.X*sz.X + pos.X, Y: p.Y*sz.Y + pos.Y, Z: p.Z*sz.Z + pos.Z}
		}
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Object: name, Node: scene3d.NewNode(name), Parts: []scenemodel.Part{{Mesh: m}}})
	}
	add("floor", "box", math3d.Vec3{Y: -0.55}, math3d.Vec3{X: 6, Y: 0.1, Z: 6})
	for i := range 5 {
		add("ball", "sphere", math3d.Vec3{X: float32(i) - 2, Z: float32(i%2) * 0.5}, math3d.Vec3{X: 0.9, Y: 0.9, Z: 0.9})
	}
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{Y: 1.5, Z: 4}, math3d.DegToRad(50), 1.0, 0.1, 50)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	return b, cam
}

// denoiseTestRadiance lights the G-buffer's surfaces from above with a falloff and a hard shadow line, times exponential per-pixel noise, as a few samples per pixel give.
func denoiseTestRadiance(pos, nrm []math3d.Vec3, obj []uint32) []math3d.Vec3 {
	rng := rand.New(rand.NewPCG(7, 11))
	src := make([]math3d.Vec3, len(pos))
	for i := range src {
		noise := float32(rng.ExpFloat64())
		if obj[i] == 0 {
			src[i] = math3d.Vec3{X: 0.2, Y: 0.3, Z: 0.5}
			continue
		}
		light := max(nrm[i].Y, 0)*0.8 + 0.1
		light /= 1 + pos[i].X*pos[i].X*0.2
		if pos[i].Z < -0.6 {
			light *= 0.25
		}
		src[i] = math3d.Vec3{X: light * noise, Y: light * 0.8 * noise, Z: light * 0.6 * noise}
	}
	return src
}

func openDenoiseGPU(t testing.TB) *DenoiseGPU {
	hw, err := rendercore.NewHardwareRenderer(1, 1, gpu.FormatUndefined)
	if err != nil {
		t.Skipf("no hardware GPU: %v", err)
	}
	t.Cleanup(func() { hw.Close() })
	g, err := NewDenoiseGPU(hw)
	if err != nil {
		t.Skipf("no GPU denoiser: %v", err)
	}
	t.Cleanup(g.Close)
	return g
}

// TestDenoiseGPUMatchesCPU filters one noisy image with both filters on the CPU and the hardware GPU: the GPU's float32 arithmetic and its own exp, log and pow leave every pixel within 1% of the CPU's and the image's mean within 0.1% (on an Apple M4 Pro, within 0.001%).
func TestDenoiseGPUMatchesCPU(t *testing.T) {
	g := openDenoiseGPU(t)
	b, cam := denoiseTestScene(t)
	const w, h = 96, 72
	pos, nrm, obj := denoiseGBuffer(b, cam, w, h, image.Rect(0, 0, w, h), w, h)
	src := denoiseTestRadiance(pos, nrm, obj)
	for _, filter := range []DenoiseFilter{DenoiseFilterRegression, DenoiseFilterATrous} {
		cpu := FilterRadiance(filter, b, append([]math3d.Vec3(nil), src...), pos, nrm, obj, w, h)
		got, err := g.Filter(filter, b, src, pos, nrm, obj, w, h)
		if err != nil {
			t.Fatalf("%s: %v", filter, err)
		}
		var sumCPU, sumGPU, worst float64
		for i := range cpu {
			c, d := Vec3Luma(cpu[i]), Vec3Luma(got[i])
			sumCPU += c
			sumGPU += d
			rel := math.Abs(d-c) / max(c, 0.02)
			worst = max(worst, rel)
		}
		t.Logf("%s: mean %.5f cpu, %.5f gpu; worst pixel %.3g relative", filter, sumCPU/(w*h), sumGPU/(w*h), worst)
		if math.Abs(sumGPU-sumCPU) > 0.001*sumCPU {
			t.Errorf("%s: mean luminance %v on the GPU, %v on the CPU", filter, sumGPU/(w*h), sumCPU/(w*h))
		}
		if worst > 0.01 {
			t.Errorf("%s: a pixel differs by %.1f%% between the GPU and the CPU", filter, worst*100)
		}
	}
	if !slices.Equal(src, denoiseTestRadiance(pos, nrm, obj)) {
		t.Error("the GPU filter modified its input")
	}

	// With storage buffers that hold the fits of 24 rows, the regression runs in strips of 10 and gives the same pixels.
	whole, err := g.Filter(DenoiseFilterRegression, b, src, pos, nrm, obj, w, h)
	if err != nil {
		t.Fatal(err)
	}
	limit := g.maxBinding
	g.maxBinding = uint64(4 * denoiseBetaFloats * w * (2*regressionRadius + 10))
	defer func() { g.maxBinding = limit }()
	strips, err := g.Filter(DenoiseFilterRegression, b, src, pos, nrm, obj, w, h)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(whole, strips) {
		t.Error("the regression in strips differs from the regression in one pass")
	}
}

// TestDenoiseWGSLCompiles compiles the shaders on machines without a GPU too, since NSGo refuses WGSL only when a shader is created.
func TestDenoiseWGSLCompiles(t *testing.T) {
	for name, src := range map[string]string{"atrous": denoiseAtrousWGSL, "fit": denoiseFitWGSL, "gather": denoiseGatherWGSL} {
		if _, err := gpu.CompileWGSL(src); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
