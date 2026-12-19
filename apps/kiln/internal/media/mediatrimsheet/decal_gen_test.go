package mediatrimsheet

import (
	"bytes"
	"math"
	"testing"
)

func TestDecalGenAllTypesSingle(t *testing.T) {
	types := DecalTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 decal types, got %d", len(types))
	}

	metallicTypes := map[DecalType]bool{
		DecalVent:   true,
		DecalGrate:  true,
		DecalRivets: true,
	}

	for _, name := range types {
		dt := DecalType(name)
		t.Run(name, func(t *testing.T) {
			res, err := GenerateDecal(DecalOptions{
				Type:     dt,
				CellSize: 64,
				Seed:     1,
			})
			if err != nil {
				t.Fatalf("GenerateDecal(%s) failed: %v", name, err)
			}
			if res.IsSheet || res.Cols != 1 || res.Rows != 1 || res.Width != 64 || res.Height != 64 {
				t.Fatalf("unexpected single decal metadata: %+v", res)
			}
			if len(res.Entries) != 1 || res.Entries[0].Type != dt {
				t.Fatalf("unexpected entries: %+v", res.Entries)
			}
			if res.Entries[0].UV != [4]float64{0, 0, 1, 1} {
				t.Fatalf("single decal UV = %v, want [0 0 1 1]", res.Entries[0].UV)
			}

			// Verify albedo has both transparent background and opaque/visible foreground.
			var transparentCount, visibleCount int
			for i := 0; i < len(res.Albedo.Pix); i += 4 {
				a := res.Albedo.Pix[i+3]
				if a == 0 {
					transparentCount++
				} else if a >= 80 {
					visibleCount++
				}
			}
			if transparentCount == 0 {
				t.Fatalf("%s: expected transparent background pixels in albedo alpha mask", name)
			}
			if visibleCount == 0 {
				t.Fatalf("%s: expected visible decal foreground pixels in albedo", name)
			}

			// Verify tangent-space normals: +Z hemisphere everywhere, non-flat bevels/recesses present.
			var tiltedNormals int
			for i := 0; i < len(res.Normal.Pix); i += 4 {
				nx := res.Normal.Pix[i+0]
				ny := res.Normal.Pix[i+1]
				nz := res.Normal.Pix[i+2]
				na := res.Normal.Pix[i+3]
				if na != 255 {
					t.Fatalf("%s: normal alpha = %d, want 255", name, na)
				}
				if nz < 128 {
					t.Fatalf("%s: normal Z = %d, expected +Z hemisphere (>= 128)", name, nz)
				}
				if math.Abs(float64(int(nx)-128)) > 6 || math.Abs(float64(int(ny)-128)) > 6 {
					tiltedNormals++
				}
			}
			if tiltedNormals == 0 {
				t.Fatalf("%s: expected height-derived tilted tangent normals, got completely flat normal map", name)
			}

			// Verify ORM map (R=AO, G=Roughness, B=Metallic, A=255).
			var minAO, maxMetal uint8 = 255, 0
			for i := 0; i < len(res.ORM.Pix); i += 4 {
				ao := res.ORM.Pix[i+0]
				metal := res.ORM.Pix[i+2]
				oa := res.ORM.Pix[i+3]
				if oa != 255 {
					t.Fatalf("%s: ORM alpha = %d, want 255", name, oa)
				}
				if ao < minAO {
					minAO = ao
				}
				if metal > maxMetal {
					maxMetal = metal
				}
			}
			if metallicTypes[dt] && maxMetal < 180 {
				t.Fatalf("%s: expected metallic pixels (B >= 180), got max %d", name, maxMetal)
			}
			if !metallicTypes[dt] && dt != DecalRune && maxMetal > 32 {
				t.Fatalf("%s: expected dielectric material (B <= 32), got max %d", name, maxMetal)
			}
		})
	}
}

func TestDecalGenSheet4x2AndCellParity(t *testing.T) {
	const cellSize = 48
	sheet, err := GenerateDecal(DecalOptions{
		Type:     "sheet",
		CellSize: cellSize,
		Seed:     7,
	})
	if err != nil {
		t.Fatalf("GenerateDecal(sheet) failed: %v", err)
	}
	if !sheet.IsSheet || sheet.Cols != 4 || sheet.Rows != 2 {
		t.Fatalf("expected 4x2 sheet, got isSheet=%v cols=%d rows=%d", sheet.IsSheet, sheet.Cols, sheet.Rows)
	}
	if sheet.Width != 4*cellSize || sheet.Height != 2*cellSize {
		t.Fatalf("unexpected sheet dimensions %dx%d", sheet.Width, sheet.Height)
	}
	if len(sheet.Entries) != 8 {
		t.Fatalf("expected 8 atlas entries, got %d", len(sheet.Entries))
	}

	for i, entry := range sheet.Entries {
		wantCol := i % 4
		wantRow := i / 4
		if entry.Col != wantCol || entry.Row != wantRow {
			t.Fatalf("entry %d (%s): col=%d row=%d, want %d,%d", i, entry.Type, entry.Col, entry.Row, wantCol, wantRow)
		}
		wantUV := [4]float64{
			float64(wantCol) / 4.0,
			float64(wantRow) / 2.0,
			float64(wantCol+1) / 4.0,
			float64(wantRow+1) / 2.0,
		}
		if entry.UV != wantUV {
			t.Fatalf("entry %d (%s): UV = %v, want %v", i, entry.Type, entry.UV, wantUV)
		}
		wantRect := [4]int{wantCol * cellSize, wantRow * cellSize, cellSize, cellSize}
		if entry.PixelRect != wantRect {
			t.Fatalf("entry %d (%s): PixelRect = %v, want %v", i, entry.Type, entry.PixelRect, wantRect)
		}
	}

	// Verify one sheet cell matches its standalone single decal bit-for-bit (zero cross-cell bleed).
	single, err := GenerateDecal(DecalOptions{
		Type:     DecalVent,
		CellSize: cellSize,
		Seed:     7,
	})
	if err != nil {
		t.Fatalf("GenerateDecal(vent) failed: %v", err)
	}
	ventEntry := sheet.Entries[3] // crack=0, bullet-hole=1, scorch=2, vent=3
	if ventEntry.Type != DecalVent {
		t.Fatalf("expected entry 3 to be vent, got %s", ventEntry.Type)
	}
	x0, y0 := ventEntry.PixelRect[0], ventEntry.PixelRect[1]
	for py := range cellSize {
		for px := range cellSize {
			sOff := py*single.Albedo.Stride + px*4
			aOff := (y0+py)*sheet.Albedo.Stride + (x0+px)*4
			if !bytes.Equal(single.Albedo.Pix[sOff:sOff+4], sheet.Albedo.Pix[aOff:aOff+4]) {
				t.Fatalf("vent sheet albedo mismatch at (%d,%d)", px, py)
			}
			if !bytes.Equal(single.Normal.Pix[sOff:sOff+4], sheet.Normal.Pix[aOff:aOff+4]) {
				t.Fatalf("vent sheet normal mismatch at (%d,%d)", px, py)
			}
			if !bytes.Equal(single.ORM.Pix[sOff:sOff+4], sheet.ORM.Pix[aOff:aOff+4]) {
				t.Fatalf("vent sheet ORM mismatch at (%d,%d)", px, py)
			}
		}
	}
}

func TestDecalGenCustomSubsetAndDeterminism(t *testing.T) {
	opts := DecalOptions{
		Type:     "crack,vent,rivets,warning",
		CellSize: 48,
		Seed:     42,
	}
	r1, err := GenerateDecal(opts)
	if err != nil {
		t.Fatalf("GenerateDecal subset failed: %v", err)
	}
	if !r1.IsSheet || r1.Cols != 2 || r1.Rows != 2 || len(r1.Entries) != 4 {
		t.Fatalf("expected 2x2 sheet with 4 entries, got %+v", r1)
	}

	r2, err := GenerateDecal(opts)
	if err != nil {
		t.Fatalf("second GenerateDecal failed: %v", err)
	}
	if !bytes.Equal(r1.Albedo.Pix, r2.Albedo.Pix) ||
		!bytes.Equal(r1.Normal.Pix, r2.Normal.Pix) ||
		!bytes.Equal(r1.ORM.Pix, r2.ORM.Pix) {
		t.Fatalf("GenerateDecal is not deterministic for identical options")
	}

	// Changing seed changes procedural output.
	diffSeed, err := GenerateDecal(DecalOptions{
		Type:     DecalCrack,
		CellSize: 48,
		Seed:     99,
	})
	if err != nil {
		t.Fatalf("diff seed failed: %v", err)
	}
	sameSeed, err := GenerateDecal(DecalOptions{
		Type:     DecalCrack,
		CellSize: 48,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("same seed failed: %v", err)
	}
	if bytes.Equal(diffSeed.Albedo.Pix, sameSeed.Albedo.Pix) {
		t.Fatalf("different seeds produced identical crack decal")
	}

	// Custom tint alters albedo.
	tinted, err := GenerateDecal(DecalOptions{
		Type:     DecalRune,
		CellSize: 48,
		Seed:     1,
		Color:    "#ff2244",
	})
	if err != nil {
		t.Fatalf("tinted rune failed: %v", err)
	}
	untinted, err := GenerateDecal(DecalOptions{
		Type:     DecalRune,
		CellSize: 48,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("untinted rune failed: %v", err)
	}
	if bytes.Equal(tinted.Albedo.Pix, untinted.Albedo.Pix) {
		t.Fatalf("custom -color did not change rune albedo")
	}
}

func TestDecalGenValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts DecalOptions
	}{
		{"unknown type", DecalOptions{Type: "mud"}},
		{"sheet combined", DecalOptions{Type: "sheet,crack"}},
		{"size too small", DecalOptions{Type: DecalCrack, CellSize: 8}},
		{"size too large", DecalOptions{Type: DecalCrack, CellSize: 4096}},
		{"bad color", DecalOptions{Type: DecalWarning, CellSize: 64, Color: "not-a-color"}},
		{"negative normal strength", DecalOptions{Type: DecalVent, CellSize: 64, NormalStrength: -1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := GenerateDecal(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
