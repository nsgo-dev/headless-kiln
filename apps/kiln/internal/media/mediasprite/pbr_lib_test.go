package mediasprite

import (
	"bytes"
	"math"
	"testing"
)

func TestPBRMaterialsCatalog(t *testing.T) {
	names := PBRMaterials()
	if len(names) != 16 {
		t.Fatalf("PBRMaterials() len = %d, want 16", len(names))
	}
	catalog := PBRMaterialCatalog()
	if len(catalog) != 16 {
		t.Fatalf("PBRMaterialCatalog() len = %d, want 16", len(catalog))
	}
	seen := make(map[PBRMaterial]bool, 16)
	for i, info := range catalog {
		if info.Name == "" || info.Category == "" || info.Description == "" {
			t.Fatalf("catalog[%d] has empty fields: %+v", i, info)
		}
		if seen[info.Name] {
			t.Fatalf("duplicate material %q", info.Name)
		}
		seen[info.Name] = true
		parsed, err := ParsePBRMaterial("  " + string(info.Name) + " ")
		if err != nil || parsed != info.Name {
			t.Fatalf("ParsePBRMaterial(%q) = (%q, %v)", info.Name, parsed, err)
		}
	}
	if _, err := ParsePBRMaterial("unobtanium"); err == nil {
		t.Fatal("expected error for unknown material")
	}
}

func TestBakePBRMaterialAll16SeamlessNormalsAndStats(t *testing.T) {
	for _, name := range PBRMaterials() {
		mat := PBRMaterial(name)
		t.Run(name, func(t *testing.T) {
			res, err := BakePBRMaterial(PBRBakeOptions{
				Material:       mat,
				Width:          64,
				Height:         64,
				Scale:          1,
				Wear:           0.0,
				NormalStrength: 2.5,
				Seed:           7,
			})
			if err != nil {
				t.Fatalf("BakePBRMaterial(%s): %v", name, err)
			}

			// Verify dimensions of all 4 maps.
			if res.Albedo.Bounds().Dx() != 64 || res.Albedo.Bounds().Dy() != 64 ||
				res.Normal.Bounds().Dx() != 64 || res.Normal.Bounds().Dy() != 64 ||
				res.ORM.Bounds().Dx() != 64 || res.ORM.Bounds().Dy() != 64 ||
				res.Height.Bounds().Dx() != 64 || res.Height.Bounds().Dy() != 64 {
				t.Fatalf("unexpected image bounds for %s", name)
			}

			// 1. Exact analytical X and Y periodicity on [0,1)^2 (both base and worn).
			seed := uint64(7) ^ 0x9e3779b97f4a7c15
			for _, scale := range []int{1, 2} {
				for iy := range 8 {
					v := (float64(iy) + 0.37) / 8.0
					for ix := range 8 {
						u := (float64(ix) + 0.23) / 8.0
						s0 := applyPBRWear(evalPBRMaterial(mat, u, v, scale, seed), u, v, scale, 0.35, seed)
						sx := applyPBRWear(evalPBRMaterial(mat, u+1.0, v, scale, seed), u+1.0, v, scale, 0.35, seed)
						sy := applyPBRWear(evalPBRMaterial(mat, u, v+1.0, scale, seed), u, v+1.0, scale, 0.35, seed)
						sxy := applyPBRWear(evalPBRMaterial(mat, u+1.0, v+1.0, scale, seed), u+1.0, v+1.0, scale, 0.35, seed)

						assertSampleClose(t, name, "X-wrap", s0, sx)
						assertSampleClose(t, name, "Y-wrap", s0, sy)
						assertSampleClose(t, name, "XY-wrap", s0, sxy)
					}
				}
			}

			// 2. Tileability error metric must be very small.
			if res.TileabilityError > 0.04 {
				t.Fatalf("%s tileabilityError = %.4f, want <= 0.04", name, res.TileabilityError)
			}

			// 3. Valid OpenGL +Z tangent-space unit normals at every pixel.
			for y := range 64 {
				row := y * res.Normal.Stride
				for x := range 64 {
					off := row + x*4
					nx := (float64(res.Normal.Pix[off+0])/255.0)*2.0 - 1.0
					ny := (float64(res.Normal.Pix[off+1])/255.0)*2.0 - 1.0
					nz := (float64(res.Normal.Pix[off+2])/255.0)*2.0 - 1.0
					if nz <= 0 {
						t.Fatalf("%s normal at (%d,%d) has non-positive Z: (%.3f, %.3f, %.3f)", name, x, y, nx, ny, nz)
					}
					length := math.Sqrt(nx*nx + ny*ny + nz*nz)
					if math.Abs(length-1.0) > 0.03 {
						t.Fatalf("%s normal at (%d,%d) not unit length: %.4f", name, x, y, length)
					}
				}
			}

			// 4. Channel stats bounds sanity.
			if res.AO.Min < 0 || res.AO.Max > 1 || res.AO.Min > res.AO.Mean || res.AO.Mean > res.AO.Max {
				t.Fatalf("%s invalid AO stats: %+v", name, res.AO)
			}
			if res.Roughness.Min < 0 || res.Roughness.Max > 1 || res.Roughness.Min > res.Roughness.Mean || res.Roughness.Mean > res.Roughness.Max {
				t.Fatalf("%s invalid Roughness stats: %+v", name, res.Roughness)
			}
			if res.Metallic.Min < 0 || res.Metallic.Max > 1 || res.Metallic.Min > res.Metallic.Mean || res.Metallic.Mean > res.Metallic.Max {
				t.Fatalf("%s invalid Metallic stats: %+v", name, res.Metallic)
			}
		})
	}
}

func assertSampleClose(t *testing.T, mat, label string, a, b pbrSample) {
	t.Helper()
	const eps = 1e-6
	if math.Abs(a.r-b.r) > eps || math.Abs(a.g-b.g) > eps || math.Abs(a.b-b.b) > eps ||
		math.Abs(a.h-b.h) > eps || math.Abs(a.ao-b.ao) > eps ||
		math.Abs(a.rough-b.rough) > eps || math.Abs(a.metal-b.metal) > eps {
		t.Fatalf("%s %s discontinuity: a=%+v b=%+v", mat, label, a, b)
	}
}

func TestBakePBRMaterialPhysicalProperties(t *testing.T) {
	bake := func(mat PBRMaterial, wear float64) *PBRBakeResult {
		t.Helper()
		res, err := BakePBRMaterial(PBRBakeOptions{
			Material: mat,
			Width:    64,
			Height:   64,
			Scale:    1,
			Wear:     wear,
			Seed:     1,
		})
		if err != nil {
			t.Fatalf("BakePBRMaterial(%s): %v", mat, err)
		}
		return res
	}

	// Metallic materials: > 0.5 mean metallic.
	metalPlate := bake(PBRMaterialMetalPlate, 0)
	if metalPlate.Metallic.Mean <= 0.5 {
		t.Fatalf("metal-plate Metallic.Mean = %.4f, want > 0.5", metalPlate.Metallic.Mean)
	}
	scifiHull := bake(PBRMaterialSciFiHull, 0)
	if scifiHull.Metallic.Mean <= 0.5 {
		t.Fatalf("scifi-hull Metallic.Mean = %.4f, want > 0.5", scifiHull.Metallic.Mean)
	}

	// Rust must exhibit clear metallic mask separation (bare steel vs oxidized rust).
	rust := bake(PBRMaterialRust, 0)
	if rust.Metallic.Min > 0.1 || rust.Metallic.Max < 0.75 {
		t.Fatalf("rust metallic separation too weak: min=%.4f max=%.4f", rust.Metallic.Min, rust.Metallic.Max)
	}

	// Non-metallic dielectric materials: ~0 metallic.
	for _, mat := range []PBRMaterial{
		PBRMaterialBrick, PBRMaterialFabric, PBRMaterialCobblestone,
		PBRMaterialBark, PBRMaterialConcrete, PBRMaterialAsphalt,
		PBRMaterialSand, PBRMaterialSnow, PBRMaterialMud,
		PBRMaterialMarble, PBRMaterialCeramicTile, PBRMaterialGrassGround,
	} {
		res := bake(mat, 0)
		if res.Metallic.Mean > 0.01 {
			t.Fatalf("%s Metallic.Mean = %.4f, want ~0", mat, res.Metallic.Mean)
		}
	}

	// Glossy materials have low minimum roughness.
	marble := bake(PBRMaterialMarble, 0)
	if marble.Roughness.Mean > 0.30 {
		t.Fatalf("marble Roughness.Mean = %.4f, want <= 0.30", marble.Roughness.Mean)
	}
	ceramic := bake(PBRMaterialCeramicTile, 0)
	if ceramic.Roughness.Min > 0.25 {
		t.Fatalf("ceramic-tile Roughness.Min = %.4f, want <= 0.25", ceramic.Roughness.Min)
	}

	// Wear must increase mean roughness.
	wornMetal := bake(PBRMaterialMetalPlate, 0.7)
	if wornMetal.Roughness.Mean <= metalPlate.Roughness.Mean+0.05 {
		t.Fatalf("expected wear to boost roughness: clean=%.4f worn=%.4f", metalPlate.Roughness.Mean, wornMetal.Roughness.Mean)
	}
}

func TestBakePBRMaterialDeterminismAndSeedVariation(t *testing.T) {
	opts := PBRBakeOptions{
		Material:       PBRMaterialCobblestone,
		Width:          64,
		Height:         64,
		Scale:          2,
		Wear:           0.25,
		NormalStrength: 3.0,
		Seed:           42,
	}
	a, err := BakePBRMaterial(opts)
	if err != nil {
		t.Fatalf("first bake: %v", err)
	}
	b, err := BakePBRMaterial(opts)
	if err != nil {
		t.Fatalf("second bake: %v", err)
	}
	if !bytes.Equal(a.Albedo.Pix, b.Albedo.Pix) ||
		!bytes.Equal(a.Normal.Pix, b.Normal.Pix) ||
		!bytes.Equal(a.ORM.Pix, b.ORM.Pix) ||
		!bytes.Equal(a.Height.Pix, b.Height.Pix) {
		t.Fatal("BakePBRMaterial is not bit-deterministic across runs")
	}

	opts.Seed = 99
	c, err := BakePBRMaterial(opts)
	if err != nil {
		t.Fatalf("third bake: %v", err)
	}
	if bytes.Equal(a.Albedo.Pix, c.Albedo.Pix) {
		t.Fatal("different seeds produced identical albedo")
	}
}

func TestBakePBRMaterialValidation(t *testing.T) {
	cases := []struct {
		name string
		opts PBRBakeOptions
	}{
		{"bad material", PBRBakeOptions{Material: "obsidian"}},
		{"size too small", PBRBakeOptions{Material: PBRMaterialBrick, Width: 8, Height: 8}},
		{"size too large", PBRBakeOptions{Material: PBRMaterialBrick, Width: 8192, Height: 8192}},
		{"width too small", PBRBakeOptions{Material: PBRMaterialBrick, Width: 8, Height: 64}},
		{"height too large", PBRBakeOptions{Material: PBRMaterialBrick, Width: 64, Height: 8192}},
		{"scale negative", PBRBakeOptions{Material: PBRMaterialBrick, Scale: -1}},
		{"scale too large", PBRBakeOptions{Material: PBRMaterialBrick, Scale: 32}},
		{"wear negative", PBRBakeOptions{Material: PBRMaterialBrick, Wear: -0.1}},
		{"wear > 1", PBRBakeOptions{Material: PBRMaterialBrick, Wear: 1.2}},
		{"normal strength negative", PBRBakeOptions{Material: PBRMaterialBrick, NormalStrength: -1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := BakePBRMaterial(tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
