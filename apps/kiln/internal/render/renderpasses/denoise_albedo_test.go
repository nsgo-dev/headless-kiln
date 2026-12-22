package renderpasses

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func buildTexturedQuadScene(tex image.Image, baseCol math3d.Vec4) (*scenemodel.Built, *scene3d.Camera) {
	// Single front-facing quad covering the camera view.
	quad := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1.5, Y: -1.5, Z: 0},
			{X: 1.5, Y: -1.5, Z: 0},
			{X: 1.5, Y: 1.5, Z: 0},
			{X: -1.5, Y: 1.5, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 1},
			{X: 1, Y: 1},
			{X: 1, Y: 0},
			{X: 0, Y: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	node := scene3d.NewNode("textured_quad")
	mat := scenemodel.Material{
		Name:      "checker",
		BaseColor: baseCol,
		Roughness: 0.8,
	}
	if tex != nil {
		mat.BaseColorTexture = &scenemodel.Texture{Image: tex}
	}
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Object: "textured_quad", Node: node, Parts: []scenemodel.Part{{Mesh: quad, Material: mat, MaterialID: 0}}},
		},
	}
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 0, Y: 0, Z: 2.5}, math3d.DegToRad(45), 1.0, 0.1, 20)
	cam.LookAt(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 0, Y: 1, Z: 0})
	return b, cam
}

func TestDenoiseAlbedoPreservesCheckerboardTexture(t *testing.T) {
	b, cam := buildTexturedQuadScene(checkerTexture(), math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	const w, h = 64, 64
	region := image.Rect(0, 0, w, h)
	gb := RenderGBuffer(b, cam, w, h, region)

	clean, noisy := noisyChecker(gb)
	ci := &lightbake.CameraImage{Width: w, Height: h, Pix: noisy}

	// 1. Legacy DenoiseCameraImage and AlbedoDemodulation=false must be bit-exact identical.
	rawA := renderlookdev.DenoiseCameraImage(b, cam, w, h, region, ci, renderlookdev.DenoiseFilterATrous)
	rawB := cpuDenoise(t, b, cam, w, h, region, ci, renderlookdev.DenoiseOptions{Filter: renderlookdev.DenoiseFilterATrous, AlbedoDemodulation: false})
	for i := range rawA.Pix {
		if rawA.Pix[i] != rawB.Pix[i] {
			t.Fatalf("AlbedoDemodulation=false differed from DenoiseCameraImage at %d: %v vs %v", i, rawA.Pix[i], rawB.Pix[i])
		}
	}

	// 2. Albedo-demodulated denoise must be deterministic and far closer to clean ground truth than both noisy input and raw denoise.
	alb1 := cpuDenoise(t, b, cam, w, h, region, ci, renderlookdev.DenoiseOptions{Filter: renderlookdev.DenoiseFilterATrous, AlbedoDemodulation: true})
	alb2 := cpuDenoise(t, b, cam, w, h, region, ci, renderlookdev.DenoiseOptions{Filter: renderlookdev.DenoiseFilterATrous, AlbedoDemodulation: true})
	for i := range alb1.Pix {
		if alb1.Pix[i] != alb2.Pix[i] {
			t.Fatalf("albedo denoise not deterministic at pixel %d: %v vs %v", i, alb1.Pix[i], alb2.Pix[i])
		}
	}

	mse := func(pix []math3d.Vec3) float64 {
		var sum float64
		var cnt int
		for y := 8; y < h-8; y++ {
			for x := 8; x < w-8; x++ {
				i := y*w + x
				if !gb.Hit[i] {
					continue
				}
				d := pix[i].Sub(clean[i])
				sum += float64(d.LenSq())
				cnt++
			}
		}
		return sum / float64(cnt)
	}

	mseNoisy := mse(noisy)
	mseRaw := mse(rawA.Pix)
	mseAlb := mse(alb1.Pix)
	if mseAlb >= mseNoisy*0.35 {
		t.Errorf("albedo denoise did not sufficiently reduce noise: mseAlb=%.6f, mseNoisy=%.6f", mseAlb, mseNoisy)
	}
	if mseAlb >= mseRaw*0.5 {
		t.Errorf("albedo denoise did not preserve texture better than raw denoise: mseAlb=%.6f, mseRaw=%.6f", mseAlb, mseRaw)
	}
}

func TestDenoiseAlbedoDarkSurfaceClamp(t *testing.T) {
	// Pure black base color (albedo = 0) with specular highlight radiance must not produce NaN/Inf or zero out radiance.
	b, cam := buildTexturedQuadScene(nil, math3d.Vec4{X: 0, Y: 0, Z: 0, W: 1})
	const w, h = 16, 16
	region := image.Rect(0, 0, w, h)
	pix := make([]math3d.Vec3, w*h)
	for i := range pix {
		pix[i] = math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}
	}
	ci := &lightbake.CameraImage{Width: w, Height: h, Pix: pix}
	out := cpuDenoise(t, b, cam, w, h, region, ci, renderlookdev.DenoiseOptions{Filter: renderlookdev.DenoiseFilterATrous, AlbedoDemodulation: true})
	center := out.Pix[(h/2)*w+(w/2)]
	if math.IsNaN(float64(center.X)) || math.IsInf(float64(center.X), 0) || center.X < 0.4 || center.X > 0.6 {
		t.Fatalf("black surface denoised center = %v, want ~0.5 without NaN/energy loss", center)
	}
}

// checkerTexture is a 16x16 high-contrast checkerboard texture (bright vs dark squares).
func checkerTexture() *image.RGBA {
	tex := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if ((x/2)+(y/2))%2 == 0 {
				tex.SetRGBA(x, y, color.RGBA{R: 235, G: 235, B: 235, A: 255})
			} else {
				tex.SetRGBA(x, y, color.RGBA{R: 95, G: 95, B: 95, A: 255})
			}
		}
	}
	return tex
}

// noisyChecker returns the clean radiance of the checkerboard quad under uniform irradiance 1.2 and the same radiance with deterministic low-SPP Monte Carlo noise on the irradiance.
func noisyChecker(gb *GBuffer) (clean, noisy []math3d.Vec3) {
	w, h := gb.W, gb.H
	clean = make([]math3d.Vec3, w*h)
	noisy = make([]math3d.Vec3, w*h)
	const irrad = float32(1.2)
	for y := range h {
		for x := range w {
			i := y*w + x
			if !gb.Hit[i] {
				continue
			}
			a := gb.Albedo[i]
			clean[i] = a.Scale(irrad)
			// Deterministic zero-mean pseudo-random noise in [-0.35, +0.35] on irradiance.
			h32 := MurmurHash3_32([]byte{byte(x), byte(y), 17, 42}, 0)
			u := (float32(h32&0xffff)/32767.5 - 1.0) * 0.35
			noisyIrrad := max(float32(0.05), irrad+u)
			noisy[i] = a.Scale(noisyIrrad)
		}
	}
	return clean, noisy
}

// cpuDenoise runs DenoiseCameraImageWithOptions with opts on the CPU, which never fails.
func cpuDenoise(t *testing.T, b *scenemodel.Built, cam *scene3d.Camera, w, h int, region image.Rectangle, ci *lightbake.CameraImage, opts renderlookdev.DenoiseOptions) *lightbake.CameraImage {
	t.Helper()
	out, err := DenoiseCameraImageWithOptions(b, cam, w, h, region, ci, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
