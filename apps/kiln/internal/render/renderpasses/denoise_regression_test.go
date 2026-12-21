package renderpasses

import (
	"image"
	"math"
	"runtime"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

// pointLitQuad returns the exact irradiance a white Lambertian quad receives from a point light of unit intensity 0.8 above it at each G-buffer position, cos(theta)/d^2, and the same image with deterministic multiplicative noise of up to +-60% per pixel, as a low-sample path tracer leaves it.
func pointLitQuad(gb *GBuffer) (clean, noisy []math3d.Vec3) {
	light := math3d.Vec3{X: 0.4, Y: 0.2, Z: 0.8}
	clean = make([]math3d.Vec3, len(gb.Pos))
	noisy = make([]math3d.Vec3, len(gb.Pos))
	for i, p := range gb.Pos {
		if !gb.Hit[i] {
			continue
		}
		d := light.Sub(p)
		dist := d.Len()
		e := d.Z / (dist * dist * dist)
		clean[i] = math3d.Vec3{X: e, Y: e, Z: e}
		h := MurmurHash3_32([]byte{byte(i), byte(i >> 8), byte(i >> 16), 7}, 0)
		u := float32(h&0xffff)/32767.5 - 1
		noisy[i] = clean[i].Scale(1 + 0.6*u)
	}
	return clean, noisy
}

// TestDenoiseRegressionFollowsLightingGradient checks the regression filter against the analytic irradiance of a point-lit plane: it must land much closer to it than the À-Trous filter, which flattens the light's falloff, and its output must not depend on GOMAXPROCS. The image is taller than one 64-row strip of the filter, so the strip seams are covered.
func TestDenoiseRegressionFollowsLightingGradient(t *testing.T) {
	b, cam := buildTexturedQuadScene(nil, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	const w, h = 64, 150
	region := image.Rect(0, 0, w, h)
	gb := RenderGBuffer(b, cam, w, h, region)
	clean, noisy := pointLitQuad(gb)
	ci := &lightbake.CameraImage{Width: w, Height: h, Pix: noisy}
	denoise := func(f renderlookdev.DenoiseFilter) []math3d.Vec3 {
		return DenoiseCameraImageWithOptions(b, cam, w, h, region, ci, renderlookdev.DenoiseOptions{Filter: f}).Pix
	}
	mse := func(pix []math3d.Vec3) float64 {
		var sum float64
		var n int
		for i := range pix {
			if gb.Hit[i] {
				sum += float64(pix[i].Sub(clean[i]).LenSq())
				n++
			}
		}
		return sum / float64(n)
	}

	prev := runtime.GOMAXPROCS(1)
	serial := denoise(renderlookdev.DenoiseFilterRegression)
	runtime.GOMAXPROCS(4)
	parallel := denoise(renderlookdev.DenoiseFilterRegression)
	runtime.GOMAXPROCS(prev)
	for i := range serial {
		if serial[i] != parallel[i] {
			t.Fatalf("pixel %d: %v with GOMAXPROCS 1, %v with 4", i, serial[i], parallel[i])
		}
	}

	raw, atrous, regression := mse(noisy), mse(denoise(renderlookdev.DenoiseFilterATrous)), mse(serial)
	t.Logf("MSE against the analytic irradiance: noisy %.5f, atrous %.5f, regression %.5f", raw, atrous, regression)
	if regression > 0.5*atrous {
		t.Errorf("regression MSE %.5f is not below half the À-Trous MSE %.5f", regression, atrous)
	}
	if regression > 0.05*raw {
		t.Errorf("regression MSE %.5f is not below 5%% of the noisy MSE %.5f", regression, raw)
	}
}

// TestDenoiseRegressionKeepsTexture runs the default filter with albedo demodulation over the noisy checkerboard: the texture must survive as it does with À-Trous, and the result must be finite.
func TestDenoiseRegressionKeepsTexture(t *testing.T) {
	b, cam := buildTexturedQuadScene(checkerTexture(), math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	const w, h = 64, 64
	region := image.Rect(0, 0, w, h)
	gb := RenderGBuffer(b, cam, w, h, region)
	clean, noisy := noisyChecker(gb)
	ci := &lightbake.CameraImage{Width: w, Height: h, Pix: noisy}
	out := DenoiseCameraImageWithOptions(b, cam, w, h, region, ci, renderlookdev.DenoiseOptions{AlbedoDemodulation: true}).Pix
	var sumOut, sumNoisy float64
	for i := range out {
		if !gb.Hit[i] {
			continue
		}
		for _, v := range []float32{out[i].X, out[i].Y, out[i].Z} {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || v < 0 {
				t.Fatalf("pixel %d: %v", i, out[i])
			}
		}
		sumOut += float64(out[i].Sub(clean[i]).LenSq())
		sumNoisy += float64(noisy[i].Sub(clean[i]).LenSq())
	}
	if sumOut >= 0.2*sumNoisy {
		t.Errorf("regression with albedo demodulation left squared error %.4f of the noisy %.4f", sumOut, sumNoisy)
	}
}
