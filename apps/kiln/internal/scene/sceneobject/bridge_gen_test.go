package sceneobject

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestBridgeGenAllStylesAndGLBExport(t *testing.T) {
	styles := BridgeKitStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 bridge kit styles, got %d: %v", len(styles), styles)
	}
	wantMats := []string{"deck", "structure", "railing", "metal"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			sc, stats, err := BuildBridge(BridgeSpec{
				Style:  style,
				Length: 10.0,
				Width:  3.0,
				Height: 2.5,
				Arches: 1,
				Sag:    0.6,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("BuildBridge(%s): %v", style, err)
			}
			if stats.Style != style {
				t.Fatalf("style = %q, want %q", stats.Style, style)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", style)
			}
			if !slices.Equal(stats.Materials, wantMats) {
				t.Fatalf("materials = %v, want %v", stats.Materials, wantMats)
			}

			// Centered at X=0, Z=0 and spanning [-Length/2, +Length/2] along Z.
			cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
			cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])
			if math.Abs(cx) > 0.05 || math.Abs(cz) > 0.05 {
				t.Errorf("%s center (%.4f, %.4f) not near (0, 0)", style, cx, cz)
			}
			spanZ := stats.Bounds.Max[2] - stats.Bounds.Min[2]
			if math.Abs(spanZ-10.0) > 0.25 {
				t.Errorf("%s Z span = %.4f, want ~10.0 (bounds Z: [%.3f, %.3f])", style, spanZ, stats.Bounds.Min[2], stats.Bounds.Max[2])
			}
			// Bridge must straddle deck level Y=0 (substructure below, railings/towers above).
			if stats.Bounds.Min[1] >= -0.2 {
				t.Errorf("%s MinY = %.4f, expected substructure below Y=0", style, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.8 {
				t.Errorf("%s MaxY = %.4f, expected railings/towers above Y=0", style, stats.Bounds.Max[1])
			}

			parts := sc.Built.Drawables[0].Parts
			if len(parts) != len(wantMats) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(wantMats))
			}
			for i, p := range parts {
				wantName := wantMats[i]
				if p.Material.Name != wantName {
					t.Errorf("part %d material name = %q, want %q", i, p.Material.Name, wantName)
				}
				if sc.MaterialNames[p.MaterialID] != wantName {
					t.Errorf("sc.MaterialNames[%d] = %q, want %q", p.MaterialID, sc.MaterialNames[p.MaterialID], wantName)
				}
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
					t.Fatalf("part %d normals count mismatch", i)
				}
				if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part %d UVs count mismatch", i)
				}
				if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
					t.Fatalf("part %d tangents count mismatch", i)
				}
				for vi, n := range p.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d normal %d not unit length: %.6f", i, vi, nLen)
					}
				}
				if wantName == "metal" && p.Material.Metallic <= 0.5 {
					t.Errorf("metal material metallic = %v, want > 0.5", p.Material.Metallic)
				}
			}

			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", style, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
		})
	}
}

func TestBridgeGenStoneArchMultiArchesAndRise(t *testing.T) {
	prevTris := 0
	for arches := 1; arches <= 5; arches++ {
		_, stats, err := BuildBridge(BridgeSpec{
			Style:    BridgeStyleStoneArch,
			Length:   16.0,
			Width:    3.5,
			Height:   3.0,
			Arches:   arches,
			ArchRise: 1.1,
			Seed:     1,
		})
		if err != nil {
			t.Fatalf("arches=%d: %v", arches, err)
		}
		if stats.Arches != arches {
			t.Errorf("stats.Arches = %d, want %d", stats.Arches, arches)
		}
		if math.Abs(stats.ArchRise-1.1) > 1e-6 {
			t.Errorf("stats.ArchRise = %v, want 1.1", stats.ArchRise)
		}
		if arches > 1 && stats.Triangles <= prevTris {
			t.Errorf("arches=%d tris=%d expected > arches=%d tris=%d", arches, stats.Triangles, arches-1, prevTris)
		}
		prevTris = stats.Triangles
	}
}

func TestBridgeGenSuspensionSagAndDeterminism(t *testing.T) {
	spec := BridgeSpec{
		Style:          BridgeStyleSuspension,
		Length:         12.0,
		Width:          2.6,
		Height:         2.8,
		Sag:            0.9,
		Seed:           42,
		DeckColor:      "#7d5634",
		StructureColor: "#5a3b22",
		RailingColor:   "#bfa675",
		MetalColor:     "#393e45",
	}
	sc1, st1, err := BuildBridge(spec)
	if err != nil {
		t.Fatalf("BuildBridge 1: %v", err)
	}
	sc2, st2, err := BuildBridge(spec)
	if err != nil {
		t.Fatalf("BuildBridge 2: %v", err)
	}
	if st1.Vertices != st2.Vertices || st1.Triangles != st2.Triangles || st1.Bounds != st2.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", st1, st2)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("expected byte-identical GLB outputs")
	}

	// Larger sag lowers the minimum Y of the suspension bridge deck.
	_, stDeep, err := BuildBridge(BridgeSpec{
		Style:  BridgeStyleSuspension,
		Length: 12.0,
		Width:  2.6,
		Height: 2.8,
		Sag:    1.8,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("BuildBridge deep sag: %v", err)
	}
	if stDeep.Bounds.Min[1] >= st1.Bounds.Min[1]-0.5 {
		t.Errorf("expected deeper sag to lower MinY: sag=1.8 MinY=%.4f vs sag=0.9 MinY=%.4f", stDeep.Bounds.Min[1], st1.Bounds.Min[1])
	}

	// Different seed alters weathered plank jitter.
	scOther, _, err := BuildBridge(BridgeSpec{
		Style:  BridgeStyleSuspension,
		Length: 12.0,
		Width:  2.6,
		Height: 2.8,
		Sag:    0.9,
		Seed:   99,
	})
	if err != nil {
		t.Fatalf("BuildBridge seed 99: %v", err)
	}
	glbOther, _, err := sceneexportglb.ExportGLB(scOther.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glbOther) {
		t.Errorf("expected different seeds to produce different suspension plank geometry")
	}
}

func TestBridgeGenValidation(t *testing.T) {
	badCases := []BridgeSpec{
		{Style: "drawbridge"},
		{Style: BridgeStyleStoneArch, Length: -5},
		{Style: BridgeStyleStoneArch, Length: 0.5},
		{Style: BridgeStyleStoneArch, Width: 0.2},
		{Style: BridgeStyleStoneArch, Height: 0.2},
		{Style: BridgeStyleStoneArch, Arches: 6},
		{Style: BridgeStyleStoneArch, Arches: -1},
		{Style: BridgeStyleStoneArch, Height: 2.0, ArchRise: 2.5},
		{Style: BridgeStyleStoneArch, ArchRise: -0.5},
		{Style: BridgeStyleSuspension, Sag: -0.2},
		{Style: BridgeStyleSuspension, Length: 10, Sag: 5.0},
		{Style: BridgeStyleCatwalk, DeckColor: "nothex"},
		{Style: BridgeStyleTimber, StructureColor: "#12"},
		{Style: BridgeStyleTimber, RailingColor: "#gggggg"},
		{Style: BridgeStyleTimber, MetalColor: "bad"},
	}
	for i, bad := range badCases {
		if _, _, err := BuildBridge(bad); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, bad)
		}
	}
}
