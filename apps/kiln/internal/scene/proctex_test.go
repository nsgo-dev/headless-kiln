package scene

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/color"
	"math"
	"testing"
)

func imageSHA256(img *image.NRGBA) [32]byte {
	return sha256.Sum256(img.Pix)
}

func TestSynthesizeProcTexAllPresetsDeterministic(t *testing.T) {
	presets := ProcTexPresets()
	if len(presets) != 13 {
		t.Fatalf("expected 13 presets, got %d: %v", len(presets), presets)
	}

	seenBase := make(map[[32]byte]string, len(presets))
	seenNorm := make(map[[32]byte]string, len(presets))
	seenORM := make(map[[32]byte]string, len(presets))

	for _, name := range presets {
		t.Run(name, func(t *testing.T) {
			opts := ProcTexOptions{
				Preset: ProcTexPreset(name),
				Size:   128,
				Seed:   42,
				Scale:  1.0,
			}
			r1, err := SynthesizeProcTex(opts)
			if err != nil {
				t.Fatalf("SynthesizeProcTex(%s): %v", name, err)
			}
			r2, err := SynthesizeProcTex(opts)
			if err != nil {
				t.Fatalf("SynthesizeProcTex(%s) repeat: %v", name, err)
			}

			// Bit-exact determinism across repeated runs.
			if !bytes.Equal(r1.BaseColor.Pix, r2.BaseColor.Pix) {
				t.Fatalf("%s: BaseColor not deterministic", name)
			}
			if !bytes.Equal(r1.Normal.Pix, r2.Normal.Pix) {
				t.Fatalf("%s: Normal not deterministic", name)
			}
			if !bytes.Equal(r1.ORM.Pix, r2.ORM.Pix) {
				t.Fatalf("%s: ORM not deterministic", name)
			}

			// Verify dimensions and non-trivial variance.
			if r1.BaseColor.Bounds().Dx() != 128 || r1.BaseColor.Bounds().Dy() != 128 {
				t.Fatalf("%s: unexpected size %v", name, r1.BaseColor.Bounds())
			}

			// Check normal map has +Z dominant and non-flat XY perturbation.
			var xyDev float64
			var minZ uint8 = 255
			for i := 0; i < len(r1.Normal.Pix); i += 4 {
				nx := math.Abs(float64(r1.Normal.Pix[i+0]) - 128.0)
				ny := math.Abs(float64(r1.Normal.Pix[i+1]) - 128.0)
				nz := r1.Normal.Pix[i+2]
				xyDev += nx + ny
				if nz < minZ {
					minZ = nz
				}
			}
			meanXYDev := xyDev / float64(128*128)
			if meanXYDev < 0.5 {
				t.Fatalf("%s: normal map looks flat (mean XY deviation %.3f)", name, meanXYDev)
			}
			if minZ < 128 {
				t.Fatalf("%s: normal map has inverted Z (%d < 128)", name, minZ)
			}

			// Physical sanity per preset.
			switch ProcTexPreset(name) {
			case PresetBrushedMetal:
				if r1.MeanMetallic < 0.85 || r1.MeanRoughness > 0.45 {
					t.Fatalf("brushed-metal: unexpected metallic=%.3f roughness=%.3f", r1.MeanMetallic, r1.MeanRoughness)
				}
			case PresetFabric:
				if r1.MeanRoughness < 0.75 || r1.MeanMetallic > 0.05 {
					t.Fatalf("fabric: unexpected metallic=%.3f roughness=%.3f", r1.MeanMetallic, r1.MeanRoughness)
				}
			case PresetStone:
				if r1.MeanRoughness < 0.70 || r1.MeanMetallic > 0.05 {
					t.Fatalf("stone: unexpected metallic=%.3f roughness=%.3f", r1.MeanMetallic, r1.MeanRoughness)
				}
			}

			// Ensure all presets produce distinct BaseColor, Normal, and ORM maps.
			hb := imageSHA256(r1.BaseColor)
			if prev, dup := seenBase[hb]; dup {
				t.Fatalf("%s BaseColor identical to %s", name, prev)
			}
			seenBase[hb] = name

			hn := imageSHA256(r1.Normal)
			if prev, dup := seenNorm[hn]; dup {
				t.Fatalf("%s Normal identical to %s", name, prev)
			}
			seenNorm[hn] = name

			ho := imageSHA256(r1.ORM)
			if prev, dup := seenORM[ho]; dup {
				t.Fatalf("%s ORM identical to %s", name, prev)
			}
			seenORM[ho] = name
		})
	}
}

func TestBlendNormalsRNM(t *testing.T) {
	flat := [3]float64{0, 0, 1}
	tilted := unit3([3]float64{0.35, -0.25, 0.90})
	detail := unit3([3]float64{-0.2, 0.3, 0.93})

	// Identity with flat base.
	got := BlendNormalsRNM(flat, detail)
	for i := 0; i < 3; i++ {
		if math.Abs(got[i]-detail[i]) > 1e-6 {
			t.Fatalf("RNM(flat, detail) = %v, want %v", got, detail)
		}
	}

	// Identity with flat detail.
	got = BlendNormalsRNM(tilted, flat)
	for i := 0; i < 3; i++ {
		if math.Abs(got[i]-tilted[i]) > 1e-6 {
			t.Fatalf("RNM(tilted, flat) = %v, want %v", got, tilted)
		}
	}

	// Non-trivial combination stays unit length and preserves +Z orientation.
	comb := BlendNormalsRNM(tilted, detail)
	mag := math.Sqrt(comb[0]*comb[0] + comb[1]*comb[1] + comb[2]*comb[2])
	if math.Abs(mag-1.0) > 1e-6 {
		t.Fatalf("RNM output not unit length: %v (mag=%f)", comb, mag)
	}
	if comb[2] <= 0.5 {
		t.Fatalf("RNM output Z unexpectedly low: %v", comb)
	}
}

func TestSynthesizeProcTexMaskModulation(t *testing.T) {
	const size = 128
	curvImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	aoImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	baseNormImg := image.NewNRGBA(image.Rect(0, 0, size, size))

	// Base normal tilted toward +X: (0.4, 0.0, sqrt(1-0.16)=0.9165) -> ~(179, 128, 244).
	baseN := unit3([3]float64{0.4, 0.0, 0.9165})
	bnR := uint8(math.Round((baseN[0]*0.5 + 0.5) * 255))
	bnG := uint8(math.Round((baseN[1]*0.5 + 0.5) * 255))
	bnB := uint8(math.Round((baseN[2]*0.5 + 0.5) * 255))

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			baseNormImg.SetNRGBA(x, y, color.NRGBA{R: bnR, G: bnG, B: bnB, A: 255})
			switch {
			case x < size/3:
				// Convex edge region: high curvature, unoccluded AO.
				curvImg.SetNRGBA(x, y, color.NRGBA{R: 245, G: 245, B: 245, A: 255})
				aoImg.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			case x < 2*size/3:
				// Neutral flat region.
				curvImg.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
				aoImg.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			default:
				// Concave crevice region: low curvature, occluded AO.
				curvImg.SetNRGBA(x, y, color.NRGBA{R: 20, G: 20, B: 20, A: 255})
				aoImg.SetNRGBA(x, y, color.NRGBA{R: 35, G: 35, B: 35, A: 255})
			}
		}
	}

	res, err := SynthesizeProcTex(ProcTexOptions{
		Preset:        PresetPaintedMetal,
		Size:          size,
		Seed:          7,
		AOMap:         aoImg,
		CurvatureMap:  curvImg,
		BaseNormalMap: baseNormImg,
	})
	if err != nil {
		t.Fatalf("SynthesizeProcTex: %v", err)
	}

	regionMeans := func(x0, x1 int) (luma, ao, rough, metal, normX float64) {
		var count float64
		for y := 0; y < size; y++ {
			for x := x0; x < x1; x++ {
				off := 4 * (y*size + x)
				r := float64(res.BaseColor.Pix[off+0]) / 255.0
				g := float64(res.BaseColor.Pix[off+1]) / 255.0
				b := float64(res.BaseColor.Pix[off+2]) / 255.0
				luma += 0.2126*r + 0.7152*g + 0.0722*b
				ao += float64(res.ORM.Pix[off+0]) / 255.0
				rough += float64(res.ORM.Pix[off+1]) / 255.0
				metal += float64(res.ORM.Pix[off+2]) / 255.0
				normX += float64(res.Normal.Pix[off+0])/255.0*2.0 - 1.0
				count++
			}
		}
		return luma / count, ao / count, rough / count, metal / count, normX / count
	}

	edgeLuma, edgeAO, edgeRough, edgeMetal, edgeNX := regionMeans(4, size/3-4)
	flatLuma, flatAO, flatRough, flatMetal, flatNX := regionMeans(size/3+4, 2*size/3-4)
	crevLuma, crevAO, crevRough, crevMetal, _ := regionMeans(2*size/3+4, size-4)

	// Convex edges on painted-metal should wear through to brighter, more metallic, smoother bare steel.
	if edgeMetal <= flatMetal+0.25 {
		t.Fatalf("expected convex edge wear to increase metallic: edge=%.3f flat=%.3f", edgeMetal, flatMetal)
	}
	if edgeLuma <= flatLuma+0.05 {
		t.Fatalf("expected convex edge wear to brighten basecolor: edge=%.3f flat=%.3f", edgeLuma, flatLuma)
	}
	if edgeRough >= flatRough {
		t.Fatalf("expected convex edge wear to lower roughness: edge=%.3f flat=%.3f", edgeRough, flatRough)
	}

	// Concave crevices should darken, roughen, and carry low AO in ORM's R channel.
	if crevLuma >= flatLuma-0.05 {
		t.Fatalf("expected crevice grime to darken basecolor: crev=%.3f flat=%.3f", crevLuma, flatLuma)
	}
	if crevRough <= flatRough+0.10 {
		t.Fatalf("expected crevice grime to increase roughness: crev=%.3f flat=%.3f", crevRough, flatRough)
	}
	if crevAO >= flatAO-0.50 || edgeAO < 0.95 {
		t.Fatalf("expected AO in ORM R channel to match mask: edgeAO=%.3f flatAO=%.3f crevAO=%.3f", edgeAO, flatAO, crevAO)
	}
	if crevMetal > flatMetal {
		t.Fatalf("expected crevice grime not to increase metallic: crev=%.3f flat=%.3f", crevMetal, flatMetal)
	}

	// RNM normal blending should preserve the +0.4 X tilt of BaseNormalMap.
	if flatNX < 0.25 || edgeNX < 0.25 {
		t.Fatalf("expected RNM normal to retain +X tilt (~0.4): flatNX=%.3f edgeNX=%.3f", flatNX, edgeNX)
	}
}

func TestSynthesizeProcTexSeamlessTiling(t *testing.T) {
	const size = 128
	res, err := SynthesizeProcTex(ProcTexOptions{
		Preset: PresetStone,
		Size:   size,
		Seed:   12,
		Scale:  1.0,
	})
	if err != nil {
		t.Fatalf("SynthesizeProcTex: %v", err)
	}
	// Compare mean pixel difference across the wrap seam (x=0 vs x=size-1) to interior adjacent pixels (x=63 vs x=64).
	var seamDiff, innerDiff float64
	for y := 0; y < size; y++ {
		o0 := 4 * (y*size + 0)
		oLast := 4 * (y*size + size - 1)
		oA := 4 * (y*size + 63)
		oB := 4 * (y*size + 64)
		for c := 0; c < 3; c++ {
			seamDiff += math.Abs(float64(res.BaseColor.Pix[o0+c]) - float64(res.BaseColor.Pix[oLast+c]))
			innerDiff += math.Abs(float64(res.BaseColor.Pix[oA+c]) - float64(res.BaseColor.Pix[oB+c]))
		}
	}
	seamMean := seamDiff / float64(size*3)
	innerMean := innerDiff / float64(size*3)
	if seamMean > innerMean*2.0+2.0 {
		t.Fatalf("expected seamless tiling: seamMean=%.2f much larger than innerMean=%.2f", seamMean, innerMean)
	}
}
