package sceneprop

import (
	"bytes"
	"math"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestCreatureGenAllTypesGroundAlignedSymmetryAndGLB(t *testing.T) {
	types := CreatureTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 creature types, got %d: %v", len(types), types)
	}

	for _, ct := range types {
		t.Run(ct, func(t *testing.T) {
			sc, stats, err := BuildCreature(CreatureSpec{
				Type:      ct,
				Palette:   CreaturePaletteForest,
				Scale:     1.0,
				Spikiness: 0.5,
				Seed:      7,
			})
			if err != nil {
				t.Fatalf("BuildCreature(%s): %v", ct, err)
			}
			if stats.Type != ct || stats.Palette != CreaturePaletteForest {
				t.Fatalf("unexpected stats header: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", ct)
			}
			if len(stats.Materials) < 3 {
				t.Fatalf("expected at least 3 distinct PBR materials on %s, got %v", ct, stats.Materials)
			}
			if len(stats.Hitboxes) == 0 || len(stats.Sockets) == 0 {
				t.Fatalf("expected hitboxes and sockets on %s: hitboxes=%d sockets=%d", ct, len(stats.Hitboxes), len(stats.Sockets))
			}

			// Ground alignment: min Y == 0.
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s min Y = %.6f, want 0 (ground-aligned)", ct, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.2 {
				t.Errorf("%s max Y = %.4f, expected positive height", ct, stats.Bounds.Max[1])
			}
			// Bilateral X-symmetry: MinX + MaxX == 0.
			if math.Abs(stats.Bounds.Min[0]+stats.Bounds.Max[0]) > 1e-3 {
				t.Errorf("%s X bounds not symmetric: [%.5f, %.5f]", ct, stats.Bounds.Min[0], stats.Bounds.Max[0])
			}

			parts := sc.Built.Drawables[0].Parts
			if len(parts) != len(stats.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(stats.Materials))
			}

			sawEyeEmissive := false
			sawSlimeTransmission := false
			for i, p := range parts {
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
				if p.Material.Name == "eye" && (p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0) {
					sawEyeEmissive = true
				}
				if ct == CreatureTypeSlime && p.Material.Name == "skin" && p.Material.Transmission > 0.3 {
					sawSlimeTransmission = true
				}
			}
			if !sawEyeEmissive {
				t.Errorf("%s expected emissive eye material", ct)
			}
			if ct == CreatureTypeSlime && !sawSlimeTransmission {
				t.Errorf("slime expected translucent skin material (Transmission > 0.3)")
			}

			// Valid GLB export and round-trip parse.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", ct, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
			gdoc, err := gltf.LoadFS(fstest.MapFS{"creature.glb": {Data: glb}}, "creature.glb")
			if err != nil {
				t.Fatalf("gltf.LoadFS(%s): %v", ct, err)
			}
			if len(gdoc.Meshes) == 0 || len(gdoc.Materials) != len(parts) {
				t.Fatalf("round-trip GLB meshes=%d materials=%d (want %d)", len(gdoc.Meshes), len(gdoc.Materials), len(parts))
			}
			rtTris := 0
			for _, m := range gdoc.Meshes {
				for _, prim := range m.Primitives {
					if len(prim.Positions) == 0 || len(prim.Normals) != len(prim.Positions) || len(prim.TexCoords0) != len(prim.Positions) {
						t.Errorf("round-trip primitive missing attributes: pos=%d nrm=%d uv=%d", len(prim.Positions), len(prim.Normals), len(prim.TexCoords0))
					}
					rtTris += len(prim.Indices) / 3
				}
			}
			if rtTris != stats.Triangles {
				t.Errorf("round-trip triangles = %d, want %d", rtTris, stats.Triangles)
			}
		})
	}
}

func TestCreatureGenAllPalettesDistinctPBR(t *testing.T) {
	palettes := CreaturePalettes()
	if len(palettes) != 7 {
		t.Fatalf("expected 7 creature palettes, got %d: %v", len(palettes), palettes)
	}

	type sig struct {
		sr, sg, sb float32
		er, eg, eb float32
		cr, cg, cb float32
	}
	seen := make(map[sig]string, len(palettes))
	for _, pal := range palettes {
		sc, stats, err := BuildCreature(CreatureSpec{
			Type:      CreatureTypeGolem,
			Palette:   pal,
			Spikiness: 0.5,
			Seed:      1,
		})
		if err != nil {
			t.Fatalf("BuildCreature(golem, %s): %v", pal, err)
		}
		if stats.Palette != pal {
			t.Fatalf("palette = %q, want %q", stats.Palette, pal)
		}
		var s sig
		for _, p := range sc.Built.Drawables[0].Parts {
			switch p.Material.Name {
			case "skin":
				s.sr, s.sg, s.sb = p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z
			case "eye":
				s.er, s.eg, s.eb = p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z
			case "core":
				s.cr, s.cg, s.cb = p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z
			}
		}
		if prev, dup := seen[s]; dup {
			t.Errorf("palette %s has identical PBR signature to %s: %+v", pal, prev, s)
		}
		seen[s] = pal
	}
}

func TestCreatureGenSpikinessVariation(t *testing.T) {
	for _, ct := range CreatureTypes() {
		t.Run(ct, func(t *testing.T) {
			_, low, err := BuildCreature(CreatureSpec{Type: ct, Palette: CreaturePaletteFire, Spikiness: 0.0, Seed: 3})
			if err != nil {
				t.Fatalf("BuildCreature(%s, spikiness=0): %v", ct, err)
			}
			_, high, err := BuildCreature(CreatureSpec{Type: ct, Palette: CreaturePaletteFire, Spikiness: 0.9, Seed: 3})
			if err != nil {
				t.Fatalf("BuildCreature(%s, spikiness=0.9): %v", ct, err)
			}
			if high.Triangles <= low.Triangles {
				t.Errorf("%s expected spikiness=0.9 (%d tris) > spikiness=0.0 (%d tris)", ct, high.Triangles, low.Triangles)
			}
			if math.Abs(low.Bounds.Min[1]) > 1e-4 || math.Abs(high.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s ground alignment broken under spikiness: low=%.5f high=%.5f", ct, low.Bounds.Min[1], high.Bounds.Min[1])
			}
		})
	}
}

func TestCreatureGenDeterminismAndScale(t *testing.T) {
	spec := CreatureSpec{
		Type:      CreatureTypeWyvern,
		Palette:   CreaturePaletteArcane,
		Scale:     1.0,
		Spikiness: 0.65,
		Seed:      42,
	}
	scA, stA, err := BuildCreature(spec)
	if err != nil {
		t.Fatalf("BuildCreature A: %v", err)
	}
	scB, stB, err := BuildCreature(spec)
	if err != nil {
		t.Fatalf("BuildCreature B: %v", err)
	}
	glbA, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("non-deterministic GLB output for identical spec")
	}
	if stA.Bounds != stB.Bounds || stA.Triangles != stB.Triangles {
		t.Fatalf("non-deterministic stats: %+v vs %+v", stA, stB)
	}

	spec2 := spec
	spec2.Scale = 2.0
	_, st2, err := BuildCreature(spec2)
	if err != nil {
		t.Fatalf("BuildCreature 2x: %v", err)
	}
	if math.Abs(st2.Bounds.Max[1]-2.0*stA.Bounds.Max[1]) > 1e-3 {
		t.Errorf("2x scale height = %.4f, want %.4f", st2.Bounds.Max[1], 2.0*stA.Bounds.Max[1])
	}
}

func TestCreatureGenInvalidSpecs(t *testing.T) {
	cases := []CreatureSpec{
		{Type: "dragon"},
		{Type: CreatureTypeSlime, Palette: "neon"},
		{Type: CreatureTypeSlime, Scale: -1},
		{Type: CreatureTypeSlime, Spikiness: -0.1},
		{Type: CreatureTypeSlime, Spikiness: 1.5},
	}
	for _, spec := range cases {
		if _, _, err := BuildCreature(spec); err == nil {
			t.Errorf("expected error for invalid spec %+v", spec)
		}
	}
}
