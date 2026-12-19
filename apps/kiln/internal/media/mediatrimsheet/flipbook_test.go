package mediatrimsheet

import (
	"bytes"
	"math"
	"testing"
)

func TestFlipbookAllEffectsAndNormals(t *testing.T) {
	for _, name := range FlipbookEffects() {
		effect := FlipbookEffect(name)
		t.Run(name, func(t *testing.T) {
			res, err := RenderFlipbook(FlipbookOptions{
				Effect:    effect,
				Cols:      2,
				Rows:      2,
				CellSize:  32,
				Seed:      42,
				Loop:      DefaultFlipbookLoop(effect),
				NormalMap: true,
			})
			if err != nil {
				t.Fatalf("RenderFlipbook(%s) failed: %v", name, err)
			}
			if res.Width != 64 || res.Height != 64 || res.Frames != 4 {
				t.Fatalf("got %dx%d (%d frames), want 64x64 (4 frames)", res.Width, res.Height, res.Frames)
			}
			if res.Color == nil || res.Normal == nil {
				t.Fatalf("expected non-nil Color and Normal images")
			}
			if res.Color.Bounds().Dx() != 64 || res.Color.Bounds().Dy() != 64 {
				t.Fatalf("unexpected Color bounds %v", res.Color.Bounds())
			}
			if res.Normal.Bounds().Dx() != 64 || res.Normal.Bounds().Dy() != 64 {
				t.Fatalf("unexpected Normal bounds %v", res.Normal.Bounds())
			}

			// Verify visible pixels exist and frames animate over time.
			nonZeroAlpha := 0
			for i := 3; i < len(res.Color.Pix); i += 4 {
				if res.Color.Pix[i] > 10 {
					nonZeroAlpha++
				}
			}
			if nonZeroAlpha < 64 {
				t.Fatalf("effect %s produced too few visible pixels: %d", name, nonZeroAlpha)
			}

			// Compare cell (0,0) vs cell (1,0) to ensure animation changes across frames.
			cellDiff := 0
			for y := range 32 {
				for x := range 32 {
					o0 := y*res.Color.Stride + x*4
					o1 := y*res.Color.Stride + (32+x)*4
					for c := range 4 {
						if res.Color.Pix[o0+c] != res.Color.Pix[o1+c] {
							cellDiff++
							break
						}
					}
				}
			}
			if cellDiff == 0 {
				t.Fatalf("effect %s frame 0 and frame 1 are identical; expected animation", name)
			}

			// Verify tangent-space normals are unit-length (+Z facing) and have non-flat relief.
			nonFlat := 0
			for i := 0; i < len(res.Normal.Pix); i += 4 {
				nx := (float64(res.Normal.Pix[i+0])/255.0)*2.0 - 1.0
				ny := (float64(res.Normal.Pix[i+1])/255.0)*2.0 - 1.0
				nz := (float64(res.Normal.Pix[i+2])/255.0)*2.0 - 1.0
				length := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if math.Abs(length-1.0) > 0.04 {
					t.Fatalf("normal at pixel %d not unit length: (%f,%f,%f) len=%f", i/4, nx, ny, nz, length)
				}
				if nz <= 0 {
					t.Fatalf("normal at pixel %d has non-positive Z: %f", i/4, nz)
				}
				if res.Normal.Pix[i+3] != 255 {
					t.Fatalf("normal alpha at pixel %d = %d, want 255", i/4, res.Normal.Pix[i+3])
				}
				if math.Abs(nx) > 0.05 || math.Abs(ny) > 0.05 {
					nonFlat++
				}
			}
			if nonFlat < 32 {
				t.Fatalf("effect %s normal map has too little relief (%d non-flat pixels)", name, nonFlat)
			}
		})
	}
}

func TestFlipbookDeterminismAndSeed(t *testing.T) {
	opts := FlipbookOptions{
		Effect:    FlipbookFire,
		Cols:      2,
		Rows:      2,
		CellSize:  32,
		Seed:      1337,
		Color:     "#ff6622",
		Loop:      true,
		NormalMap: true,
	}
	a, err := RenderFlipbook(opts)
	if err != nil {
		t.Fatalf("first render: %v", err)
	}
	b, err := RenderFlipbook(opts)
	if err != nil {
		t.Fatalf("second render: %v", err)
	}
	if !bytes.Equal(a.Color.Pix, b.Color.Pix) {
		t.Fatalf("color flipbook is not deterministic")
	}
	if !bytes.Equal(a.Normal.Pix, b.Normal.Pix) {
		t.Fatalf("normal flipbook is not deterministic")
	}

	opts.Seed = 9999
	c, err := RenderFlipbook(opts)
	if err != nil {
		t.Fatalf("third render: %v", err)
	}
	if bytes.Equal(a.Color.Pix, c.Color.Pix) {
		t.Fatalf("different seeds produced identical fire flipbooks")
	}
}

func TestFlipbookColorTint(t *testing.T) {
	redRes, err := RenderFlipbook(FlipbookOptions{
		Effect:   FlipbookMagicRing,
		Cols:     1,
		Rows:     1,
		CellSize: 32,
		Color:    "#ff2200",
		Loop:     true,
	})
	if err != nil {
		t.Fatalf("red render: %v", err)
	}
	blueRes, err := RenderFlipbook(FlipbookOptions{
		Effect:   FlipbookMagicRing,
		Cols:     1,
		Rows:     1,
		CellSize: 32,
		Color:    "#0044ff",
		Loop:     true,
	})
	if err != nil {
		t.Fatalf("blue render: %v", err)
	}

	var redSumR, redSumB, blueSumR, blueSumB int64
	for i := 0; i < len(redRes.Color.Pix); i += 4 {
		if redRes.Color.Pix[i+3] > 20 {
			redSumR += int64(redRes.Color.Pix[i+0])
			redSumB += int64(redRes.Color.Pix[i+2])
		}
		if blueRes.Color.Pix[i+3] > 20 {
			blueSumR += int64(blueRes.Color.Pix[i+0])
			blueSumB += int64(blueRes.Color.Pix[i+2])
		}
	}
	if redSumR <= redSumB {
		t.Fatalf("expected red tint to have R > B, got R=%d B=%d", redSumR, redSumB)
	}
	if blueSumB <= blueSumR {
		t.Fatalf("expected blue tint to have B > R, got R=%d B=%d", blueSumR, blueSumB)
	}
}

func TestFlipbookCausticsLoopAndTileability(t *testing.T) {
	tint := rgb3{r: 0.27, g: 0.87, b: 1.0}
	// Verify temporal loop continuity: t=0 and t=1 must match exactly.
	r0, g0, b0, a0, h0 := evalCausticsPixel(0.33, 0.61, 0.0, tint, 42)
	r1, g1, b1, a1, h1 := evalCausticsPixel(0.33, 0.61, 1.0, tint, 42)
	if math.Abs(r0-r1) > 1e-9 || math.Abs(g0-g1) > 1e-9 || math.Abs(b0-b1) > 1e-9 ||
		math.Abs(a0-a1) > 1e-9 || math.Abs(h0-h1) > 1e-9 {
		t.Fatalf("caustics not temporally periodic: t=0 (%v,%v,%v,%v,%v) vs t=1 (%v,%v,%v,%v,%v)",
			r0, g0, b0, a0, h0, r1, g1, b1, a1, h1)
	}

	// Verify spatial periodicity: u=0 and u=1 must match exactly.
	ru0, _, _, _, hu0 := evalCausticsPixel(0.0, 0.42, 0.25, tint, 42)
	ru1, _, _, _, hu1 := evalCausticsPixel(1.0, 0.42, 0.25, tint, 42)
	if math.Abs(ru0-ru1) > 1e-9 || math.Abs(hu0-hu1) > 1e-9 {
		t.Fatalf("caustics not spatially tileable in U: u=0 (%v,%v) vs u=1 (%v,%v)", ru0, hu0, ru1, hu1)
	}
}

func TestFlipbookValidation(t *testing.T) {
	if _, _, err := ParseFlipbookGrid("4x4"); err != nil {
		t.Fatalf("ParseFlipbookGrid(4x4): %v", err)
	}
	if _, _, err := ParseFlipbookGrid("bad"); err == nil {
		t.Fatalf("expected error for bad grid")
	}
	if _, _, err := ParseFlipbookGrid("0x4"); err == nil {
		t.Fatalf("expected error for 0x4 grid")
	}
	if _, _, _, err := ParseHexColor("#ff6622"); err != nil {
		t.Fatalf("ParseHexColor(#ff6622): %v", err)
	}
	if _, _, _, err := ParseHexColor("not-a-color"); err == nil {
		t.Fatalf("expected error for invalid hex color")
	}
	if _, err := RenderFlipbook(FlipbookOptions{Effect: "laser-cat"}); err == nil {
		t.Fatalf("expected error for unknown effect")
	}
	if _, err := RenderFlipbook(FlipbookOptions{Effect: FlipbookFire, CellSize: 4}); err == nil {
		t.Fatalf("expected error for too-small cell size")
	}
}
