package sceneproject

import (
	"context"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
)

// aoDeviceShelf is a shelf under an overhanging roof, held apart by a spacer, so both crevice and vertex occlusion vary across it.
func aoDeviceShelf() *scenemodel.Built {
	mat := scenemodel.Material{Name: "trim", BaseColor: math3d.Vec4{X: 0.6, Y: 0.5, Z: 0.4, W: 1}, Roughness: 0.4}
	return makeBoxBuilt([]struct {
		name string
		pos  math3d.Vec3
		sz   math3d.Vec3
		mat  scenemodel.Material
		mid  uint32
	}{
		{name: "shelf", sz: math3d.Vec3{X: 0.6, Y: 0.1, Z: 0.6}, mat: mat, mid: 1},
		{name: "roof", pos: math3d.Vec3{Y: 0.12}, sz: math3d.Vec3{X: 1.0, Y: 0.1, Z: 1.0}, mat: mat, mid: 1},
		{name: "spacer", pos: math3d.Vec3{Y: 0.06}, sz: math3d.Vec3{X: 0.15, Y: 0.02, Z: 0.15}, mat: mat, mid: 2},
	})
}

// TestBakeCADAOGPUMatchesCPU bakes the shelf's crevice occlusion on the CPU and the hardware GPU: the maps agree but at a few texels, by a ray or two, where a ray grazes an edge.
func TestBakeCADAOGPUMatchesCPU(t *testing.T) {
	const samples = 32
	bake := func(device string) (CADBakeAOResult, [][]byte) {
		b := aoDeviceShelf()
		if _, err := scenemeshops.UnwrapCADUVs(b); err != nil {
			t.Fatal(err)
		}
		res, err := BakeCADAO(context.Background(), b, CADBakeAOOptions{Size: 128, Samples: samples, Distance: 0.3, Device: device})
		if err != nil {
			t.Fatal(err)
		}
		return res, occlusionMaps(b)
	}
	cpu, cpuMaps := bake(rendercore.DeviceCPU)
	gpu, gpuMaps := bake(rendercore.DeviceAuto)
	if gpu.Device.Device != rendercore.DeviceGPU {
		t.Skipf("no hardware GPU runs the bake traversal: %s", gpu.Device.Fallback)
	}
	if cpu.MinAO >= 0.9 {
		t.Fatalf("min AO %v: the shelf is barely occluded, so the test tests too little", cpu.MinAO)
	}
	if math.Abs(gpu.MeanAO-cpu.MeanAO) > 0.002 {
		t.Errorf("mean AO %v on the GPU, %v on the CPU", gpu.MeanAO, cpu.MeanAO)
	}
	texels, differ := 0, 0
	for i, c := range cpuMaps {
		g := gpuMaps[i]
		for o := 0; o < len(c); o += 4 {
			texels++
			// One ray of samples moves a texel's occlusion by 255/samples, about 8 levels.
			if math.Abs(float64(c[o])-float64(g[o])) > 2*255/samples+1 {
				differ++
			}
		}
	}
	t.Logf("%s %q: mean AO %v (cpu %v), %d of %d texels differ by more than two rays", gpu.Device.Backend, gpu.Device.Adapter, gpu.MeanAO, cpu.MeanAO, differ, texels)
	if differ > texels/200 {
		t.Errorf("%d of %d texels differ by more than two rays", differ, texels)
	}
}

// occlusionMaps lists the red-channel bytes of every part's baked occlusion texture, in drawable order.
func occlusionMaps(b *scenemodel.Built) [][]byte {
	var out [][]byte
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			tex := p.Material.OcclusionTexture
			if tex == nil || tex.Image == nil {
				continue
			}
			bounds := tex.Image.Bounds()
			px := make([]byte, 0, 4*bounds.Dx()*bounds.Dy())
			for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
				for x := bounds.Min.X; x < bounds.Max.X; x++ {
					r, g, bl, a := tex.Image.At(x, y).RGBA()
					px = append(px, byte(r>>8), byte(g>>8), byte(bl>>8), byte(a>>8))
				}
			}
			out = append(out, px)
		}
	}
	return out
}

// TestVertexAOGPUMatchesCPU bakes the shelf's vertex occlusion with kiln vcolor's ao field on the CPU and the hardware GPU: every vertex agrees within a ray.
func TestVertexAOGPUMatchesCPU(t *testing.T) {
	const samples = 64
	bake := func(device string) (scenevetclinic.VColorReport, []float32) {
		b := aoDeviceShelf()
		rep, err := BakeVertexColors(b, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorAO, Samples: samples, Device: device})
		if err != nil {
			t.Fatal(err)
		}
		var ao []float32
		for _, d := range b.Drawables {
			for i := range d.Parts {
				p := &d.Parts[i]
				cols, ok := scenemesh.ReadPartLinearColors(p, &p.Mesh)
				if !ok {
					t.Fatalf("part %s has no vertex colours", d.Object)
				}
				for _, c := range cols {
					ao = append(ao, c.X)
				}
			}
		}
		return rep, ao
	}
	cpuRep, cpu := bake(rendercore.DeviceCPU)
	gpuRep, gpu := bake(rendercore.DeviceAuto)
	if cpuRep.Device.Device != rendercore.DeviceCPU {
		t.Fatalf("cpu bake ran on %+v", cpuRep.Device)
	}
	if gpuRep.Device.Device != rendercore.DeviceGPU {
		t.Skipf("no hardware GPU runs the bake traversal: %s", gpuRep.Device.Fallback)
	}
	occluded, worst := 0, 0.0
	for i := range cpu {
		if cpu[i] < 0.99 {
			occluded++
		}
		worst = max(worst, math.Abs(float64(gpu[i]-cpu[i])))
	}
	t.Logf("%s %q: %d of %d vertices occluded, worst difference %.4f", gpuRep.Device.Backend, gpuRep.Device.Adapter, occluded, len(cpu), worst)
	if occluded < len(cpu)/4 {
		t.Fatalf("only %d of %d vertices are occluded: the test tests too little", occluded, len(cpu))
	}
	if worst > 1.0/samples+1e-6 {
		t.Errorf("a vertex's occlusion differs by %.4f, more than one ray of %d", worst, samples)
	}
}
