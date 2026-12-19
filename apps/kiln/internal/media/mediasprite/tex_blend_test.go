package mediasprite

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func txblSolid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func txblEncodeNormal(nx, ny, nz float64) color.NRGBA {
	x, y, z := txblNormalize3(nx, ny, nz)
	return color.NRGBA{
		R: mediatexpack.QuantizeU8(x*0.5 + 0.5),
		G: mediatexpack.QuantizeU8(y*0.5 + 0.5),
		B: mediatexpack.QuantizeU8(z*0.5 + 0.5),
		A: 255,
	}
}

func txblDecodeNormal(c color.NRGBA) (nx, ny, nz float64) {
	return (float64(c.R)/255.0)*2.0 - 1.0,
		(float64(c.G)/255.0)*2.0 - 1.0,
		(float64(c.B)/255.0)*2.0 - 1.0
}

func TestTexBlendMultiplyAndScreen(t *testing.T) {
	half := color.NRGBA{R: 128, G: 128, B: 128, A: 255}
	base := txblSolid(8, 8, half)
	layer := txblSolid(8, 8, half)

	// Multiply: 0.5 * 0.5 = 0.25 (~64/255).
	mulOut, mulRep, err := BlendTextures(base, layer, TexBlendOptions{Mode: TexBlendMultiply})
	if err != nil {
		t.Fatalf("multiply: %v", err)
	}
	if mulRep.Mode != string(TexBlendMultiply) || mulRep.Width != 8 || mulRep.Height != 8 || mulRep.Factor != 1.0 || mulRep.TileLayer != 1.0 || mulRep.HasMask {
		t.Fatalf("unexpected multiply report: %+v", mulRep)
	}
	mp := mulOut.NRGBAAt(4, 4)
	if math.Abs(float64(mp.R)-64) > 1 || math.Abs(float64(mp.G)-64) > 1 || math.Abs(float64(mp.B)-64) > 1 || mp.A != 255 {
		t.Fatalf("multiply(0.5, 0.5) = %+v, want ~{64 64 64 255}", mp)
	}

	// Screen: 1 - (1-0.5)*(1-0.5) = 0.75 (~191/255).
	scrOut, _, err := BlendTextures(base, layer, TexBlendOptions{Mode: TexBlendScreen})
	if err != nil {
		t.Fatalf("screen: %v", err)
	}
	sp := scrOut.NRGBAAt(4, 4)
	if math.Abs(float64(sp.R)-191) > 1 || math.Abs(float64(sp.G)-191) > 1 || math.Abs(float64(sp.B)-191) > 1 || sp.A != 255 {
		t.Fatalf("screen(0.5, 0.5) = %+v, want ~{191 191 191 255}", sp)
	}
}

func TestTexBlendNormalRNM(t *testing.T) {
	flat := txblSolid(8, 8, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
	tiltedColor := txblEncodeNormal(0.4, -0.3, 0.866)
	tilted := txblSolid(8, 8, tiltedColor)

	// Blending flat base (128, 128, 255) with tilted detail preserves the tilted normal cleanly.
	outFlat, _, err := BlendTextures(flat, tilted, TexBlendOptions{Mode: TexBlendNormalRNM})
	if err != nil {
		t.Fatalf("normal-rnm flat+tilted: %v", err)
	}
	gotFlat := outFlat.NRGBAAt(4, 4)
	nx, ny, nz := txblDecodeNormal(gotFlat)
	length := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if math.Abs(length-1.0) > 0.03 {
		t.Fatalf("flat+tilted normal not unit length: (%v,%v,%v) len=%v", nx, ny, nz, length)
	}
	tx, ty, tz := txblDecodeNormal(tiltedColor)
	if math.Abs(nx-tx) > 0.03 || math.Abs(ny-ty) > 0.03 || math.Abs(nz-tz) > 0.03 {
		t.Fatalf("flat+tilted did not preserve tilted normal: got=(%.3f,%.3f,%.3f) want=(%.3f,%.3f,%.3f)", nx, ny, nz, tx, ty, tz)
	}

	// Blending two tilted normals produces a properly reoriented unit-length normal.
	baseTilted := txblSolid(8, 8, txblEncodeNormal(0.35, 0.2, 0.915))
	detailTilted := txblSolid(8, 8, txblEncodeNormal(0.25, -0.15, 0.956))
	outBoth, _, err := BlendTextures(baseTilted, detailTilted, TexBlendOptions{Mode: TexBlendNormalRNM})
	if err != nil {
		t.Fatalf("normal-rnm tilted+tilted: %v", err)
	}
	bnx, bny, bnz := txblDecodeNormal(outBoth.NRGBAAt(4, 4))
	blen := math.Sqrt(bnx*bnx + bny*bny + bnz*bnz)
	if math.Abs(blen-1.0) > 0.03 {
		t.Fatalf("tilted+tilted normal not unit length: (%v,%v,%v) len=%v", bnx, bny, bnz, blen)
	}
	// Combined +X tilt should exceed either individual +X tilt.
	if bnx <= 0.45 || bnz <= 0 {
		t.Fatalf("expected combined +X tilt > 0.45 and +Z > 0, got (%.3f,%.3f,%.3f)", bnx, bny, bnz)
	}

	// DirectX mode flips Y polarity consistently.
	baseDX := txblSolid(8, 8, txblEncodeNormal(0.35, -0.2, 0.915))
	detailDX := txblSolid(8, 8, txblEncodeNormal(0.25, 0.15, 0.956))
	outDX, _, err := BlendTextures(baseDX, detailDX, TexBlendOptions{Mode: TexBlendNormalRNM, DirectX: true})
	if err != nil {
		t.Fatalf("normal-rnm directx: %v", err)
	}
	dnx, dny, dnz := txblDecodeNormal(outDX.NRGBAAt(4, 4))
	if math.Abs(dnx-bnx) > 0.03 || math.Abs(dny-(-bny)) > 0.03 || math.Abs(dnz-bnz) > 0.03 {
		t.Fatalf("DirectX RNM mismatch: GL=(%.3f,%.3f,%.3f) DX=(%.3f,%.3f,%.3f)", bnx, bny, bnz, dnx, dny, dnz)
	}
}

func TestTexBlendMask(t *testing.T) {
	baseCol := color.NRGBA{R: 40, G: 80, B: 120, A: 255}
	layerCol := color.NRGBA{R: 220, G: 180, B: 60, A: 255}
	base := txblSolid(16, 8, baseCol)
	layer := txblSolid(16, 8, layerCol)

	// Left half black (0), right half white (255).
	mask := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := range 8 {
		for x := range 16 {
			v := uint8(0)
			if x >= 8 {
				v = 255
			}
			mask.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	out, rep, err := BlendTextures(base, layer, TexBlendOptions{
		Mode: TexBlendMix,
		Mask: mask,
	})
	if err != nil {
		t.Fatalf("masked blend: %v", err)
	}
	if !rep.HasMask {
		t.Fatalf("expected HasMask=true")
	}

	// Black half keeps base untouched.
	for y := range 8 {
		for x := range 8 {
			if got := out.NRGBAAt(x, y); got != baseCol {
				t.Fatalf("masked black pixel (%d,%d) = %+v, want base %+v", x, y, got, baseCol)
			}
		}
	}
	// White half applies layer completely.
	for y := range 8 {
		for x := 8; x < 16; x++ {
			if got := out.NRGBAAt(x, y); got != layerCol {
				t.Fatalf("masked white pixel (%d,%d) = %+v, want layer %+v", x, y, got, layerCol)
			}
		}
	}
}

func TestTexBlendTileLayer(t *testing.T) {
	base := txblSolid(16, 16, color.NRGBA{R: 0, G: 0, B: 0, A: 255})

	// 8x8 detail layer with distinct quadrants (4x4 blocks).
	layer := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			c := color.NRGBA{R: 20, G: 20, B: 20, A: 255}
			if x < 4 && y < 4 {
				c = color.NRGBA{R: 250, G: 10, B: 10, A: 255}
			} else if x >= 4 && y >= 4 {
				c = color.NRGBA{R: 10, G: 250, B: 10, A: 255}
			}
			layer.SetNRGBA(x, y, c)
		}
	}

	out, rep, err := BlendTextures(base, layer, TexBlendOptions{
		Mode:         TexBlendMix,
		TileLayer:    2.0,
		TileLayerSet: true,
	})
	if err != nil {
		t.Fatalf("tile-layer 2: %v", err)
	}
	if rep.TileLayer != 2.0 || rep.Width != 16 || rep.Height != 16 {
		t.Fatalf("unexpected tile report: %+v", rep)
	}

	// With 8x8 layer tiled 2x onto 16x16 base, (x,y) and (x+8,y+8) must match identically.
	for y := range 8 {
		for x := range 8 {
			p00 := out.NRGBAAt(x, y)
			p10 := out.NRGBAAt(x+8, y)
			p01 := out.NRGBAAt(x, y+8)
			p11 := out.NRGBAAt(x+8, y+8)
			want := layer.NRGBAAt(x, y)
			if p00 != want || p10 != want || p01 != want || p11 != want {
				t.Fatalf("tile mismatch at (%d,%d): got %+v %+v %+v %+v, want %+v", x, y, p00, p10, p01, p11, want)
			}
		}
	}
}

func TestTexBlendAllModesDeterminismAndValidation(t *testing.T) {
	base := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	layer := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	for y := range 16 {
		for x := range 16 {
			base.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*13 + y*5) % 256),
				G: uint8((x*7 + y*11) % 256),
				B: uint8(180 + (x+y)*2%75),
				A: 255,
			})
		}
	}
	for y := range 12 {
		for x := range 12 {
			layer.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*17 + y*3) % 256),
				G: uint8((x*9 + y*15) % 256),
				B: uint8(190 + (x*3+y)%65),
				A: 255,
			})
		}
	}

	modes := []TexBlendMode{
		TexBlendMix,
		TexBlendMultiply,
		TexBlendScreen,
		TexBlendOverlay,
		TexBlendSoftLight,
		TexBlendAdd,
		TexBlendSubtract,
		TexBlendDarken,
		TexBlendLighten,
		TexBlendNormalRNM,
	}

	for _, mode := range modes {
		opts := TexBlendOptions{
			Mode:         mode,
			Factor:       0.75,
			FactorSet:    true,
			TileLayer:    1.5,
			TileLayerSet: true,
		}
		a, repA, err := BlendTextures(base, layer, opts)
		if err != nil {
			t.Fatalf("mode %s first run: %v", mode, err)
		}
		b, repB, err := BlendTextures(base, layer, opts)
		if err != nil {
			t.Fatalf("mode %s second run: %v", mode, err)
		}
		if repA != repB {
			t.Fatalf("mode %s reports differ: %+v vs %+v", mode, repA, repB)
		}
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("mode %s is non-deterministic", mode)
		}
	}

	// Validation checks.
	if _, _, err := BlendTextures(nil, layer, TexBlendOptions{}); err == nil {
		t.Fatalf("expected error for nil base")
	}
	if _, _, err := BlendTextures(base, nil, TexBlendOptions{}); err == nil {
		t.Fatalf("expected error for nil layer")
	}
	if _, _, err := BlendTextures(base, layer, TexBlendOptions{Mode: "bogus"}); err == nil {
		t.Fatalf("expected error for unknown mode")
	}
	if _, _, err := BlendTextures(base, layer, TexBlendOptions{Factor: 1.5, FactorSet: true}); err == nil {
		t.Fatalf("expected error for factor > 1")
	}
	if _, _, err := BlendTextures(base, layer, TexBlendOptions{Factor: -0.1, FactorSet: true}); err == nil {
		t.Fatalf("expected error for factor < 0")
	}
	if _, _, err := BlendTextures(base, layer, TexBlendOptions{TileLayer: 0, TileLayerSet: true}); err == nil {
		t.Fatalf("expected error for tile-layer <= 0")
	}
}
