package renderpasses

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

func TestVariancePassHeatmap(t *testing.T) {
	setLin := func(im *LinearImage, x, y int, r, g, b, a float32) {
		off := (y*im.Width + x) * 4
		im.Pix[off+0], im.Pix[off+1], im.Pix[off+2], im.Pix[off+3] = r, g, b, a
	}

	// 1. Flat constant image -> zero variance everywhere and black heatmap.
	flat := NewLinearImage(16, 16)
	for y := range 16 {
		for x := range 16 {
			setLin(flat, x, y, 0.4, 0.4, 0.4, 1)
		}
	}
	flatImg, flatCh := RenderVarianceFromLinear(flat)
	if len(flatCh) != 1 || flatCh[0].Name != "variance.Y" {
		t.Fatalf("flat variance channels = %+v", flatCh)
	}
	for i, v := range flatCh[0].Data {
		if v != 0 {
			t.Fatalf("flat variance[%d] = %g, want 0", i, v)
		}
		off := i * 4
		if flatImg.Pix[off] != 0 || flatImg.Pix[off+1] != 0 || flatImg.Pix[off+2] != 0 || flatImg.Pix[off+3] != 255 {
			t.Fatalf("flat heatmap pixel %d = %v, want opaque black", i, flatImg.Pix[off:off+4])
		}
	}

	// 2. Left half smooth, right half noisy checkerboard -> right half has high variance & warm heatmap.
	lin := NewLinearImage(32, 16)
	for y := range 16 {
		for x := range 32 {
			if x < 16 {
				setLin(lin, x, y, 0.5, 0.5, 0.5, 1)
			} else if (x+y)%2 == 0 {
				setLin(lin, x, y, 0.95, 0.95, 0.95, 1)
			} else {
				setLin(lin, x, y, 0.05, 0.05, 0.05, 1)
			}
		}
	}
	hm1, ch1 := RenderVarianceFromLinear(lin)
	hm2, _ := RenderVarianceFromLinear(lin)
	if !bytes.Equal(hm1.Pix, hm2.Pix) {
		t.Fatal("RenderVarianceFromLinear is not deterministic")
	}
	smoothVar := ch1[0].Data[8*32+4]
	noisyVar := ch1[0].Data[8*32+24]
	if smoothVar != 0 {
		t.Errorf("smooth region variance = %g, want 0", smoothVar)
	}
	if noisyVar < 0.15 {
		t.Errorf("noisy checkerboard variance = %g, want >= 0.15", noisyVar)
	}
	hot := hm1.RGBAAt(24, 8)
	if hot.R < 180 {
		t.Errorf("noisy region heatmap pixel = %v, expected warm high-red color", hot)
	}

	// 3. CameraImage and sRGB image entry points both produce non-zero variance on noisy input.
	ci := &lightbake.CameraImage{Width: 32, Height: 16, Pix: make([]math3d.Vec3, 32*16)}
	srgb := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 32 {
			off := (y*32 + x) * 4
			r, g, bl := lin.Pix[off+0], lin.Pix[off+1], lin.Pix[off+2]
			ci.Pix[y*32+x] = math3d.Vec3{X: r, Y: g, Z: bl}
			srgb.SetRGBA(x, y, color.RGBA{
				R: linearToSRGBByte(r),
				G: linearToSRGBByte(g),
				B: linearToSRGBByte(bl),
				A: 255,
			})
		}
	}
	_, ciCh := RenderVarianceFromCameraImage(ci)
	if math.Abs(float64(ciCh[0].Data[8*32+24]-noisyVar)) > 1e-6 {
		t.Errorf("CameraImage variance = %g, want %g", ciCh[0].Data[8*32+24], noisyVar)
	}
	_, imgCh := RenderVarianceFromImage(srgb)
	if imgCh[0].Data[8*32+24] < 0.12 {
		t.Errorf("sRGB image variance = %g, want >= 0.12", imgCh[0].Data[8*32+24])
	}
}
