package scenevertex

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildMineAllPresets(t *testing.T) {
	types := MineTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 mine presets, got %d: %v", len(types), types)
	}

	for _, mType := range types {
		t.Run(mType, func(t *testing.T) {
			sc, stats, err := BuildMine(MineSpec{
				Type: mType,
				Ore:  MineOreGold,
				Seed: 7,
			})
			if err != nil {
				t.Fatalf("BuildMine(%s): %v", mType, err)
			}
			if stats.Type != mType || stats.Ore != MineOreGold {
				t.Fatalf("unexpected type/ore: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", mType, stats)
			}
			if !stats.HasUVs || !stats.HasNormals || !stats.HasTangents {
				t.Fatalf("missing mesh attributes for %s: uv=%v nrm=%v tan=%v",
					mType, stats.HasUVs, stats.HasNormals, stats.HasTangents)
			}
			if len(stats.Materials) < 2 {
				t.Fatalf("expected multiple distinct PBR materials for %s, got %v", mType, stats.Materials)
			}

			// Ground alignment flush at Y = 0.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s MinY = %.6f, want 0.0", mType, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.2 {
				t.Errorf("%s MaxY = %.6f, expected positive height", mType, stats.Bounds.Max[1])
			}

			// Verify finite positions, unit normals, UVs, and tangents on all parts.
			for _, d := range sc.Built.Drawables {
				for pi, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid mesh: verts=%d idx=%d", mType, pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %d attribute length mismatch: pos=%d nrm=%d uv=%d tan=%d",
							mType, pi, len(m.Positions), len(m.Normals), len(m.UVs), len(m.Tangents))
					}
					for vi, pos := range m.Positions {
						if !isFiniteVec3(pos.X, pos.Y, pos.Z) {
							t.Fatalf("%s part %d vertex %d non-finite: %+v", mType, pi, vi, pos)
						}
					}
					for vi, n := range m.Normals {
						if !isFiniteVec3(n.X, n.Y, n.Z) {
							t.Fatalf("%s part %d normal %d non-finite: %+v", mType, pi, vi, n)
						}
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %d normal %d not unit length: %.6f", mType, pi, vi, nLen)
						}
					}
					for vi, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %d uv %d non-finite: %+v", mType, pi, vi, uv)
						}
					}
				}
			}

			// GLB export and gltf.Load round-trip.
			glb, rep, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", mType, err)
			}
			if len(glb) < 64 || string(glb[:4]) != "glTF" || rep.Meshes == 0 {
				t.Fatalf("invalid GLB for %s: bytes=%d report=%+v", mType, len(glb), rep)
			}
			parsed, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", mType, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) < 2 {
				t.Fatalf("unexpected parsed glTF for %s: meshes=%d mats=%d", mType, len(parsed.Meshes), len(parsed.Materials))
			}

			// Companion NSGo Game v4 .scene.yaml validation.
			yamlBytes, err := BuildMineSceneYAML(mType+".glb", stats)
			if err != nil {
				t.Fatalf("BuildMineSceneYAML(%s): %v", mType, err)
			}
			doc, err := sceneformat.ParseWith(yamlBytes, sceneformat.ParseOptions{File: mType + ".scene.yaml"})
			if err != nil {
				t.Fatalf("sceneformat.ParseWith(%s): %v\n%s", mType, err, string(yamlBytes))
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", mType, err)
			}
			if doc.Version != sceneformat.CurrentVersion {
				t.Errorf("%s scene version = %d, want %d", mType, doc.Version, sceneformat.CurrentVersion)
			}
		})
	}
}

func TestBuildMineAllOreVariants(t *testing.T) {
	ores := MineOres()
	if len(ores) != 5 {
		t.Fatalf("expected 5 ore variants, got %d: %v", len(ores), ores)
	}

	seenColors := make(map[[3]float32]string)
	for _, ore := range ores {
		t.Run(ore, func(t *testing.T) {
			sc, stats, err := BuildMine(MineSpec{
				Type: MineTypeOreVein,
				Ore:  ore,
				Seed: 3,
			})
			if err != nil {
				t.Fatalf("BuildMine(ore-vein, %s): %v", ore, err)
			}
			if stats.Ore != ore {
				t.Fatalf("ore = %q, want %q", stats.Ore, ore)
			}
			wantMat := "ore_" + ore
			found := false
			for _, d := range sc.Built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == wantMat {
						found = true
						col := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
						if prev, dup := seenColors[col]; dup {
							t.Errorf("ore %s shares base color with %s", ore, prev)
						}
						seenColors[col] = ore
						if ore == MineOreCrystal && p.Material.Emissive.Z <= 0.5 {
							t.Errorf("crystal ore expected strong emissive glow, got %+v", p.Material.Emissive)
						}
						if ore == MineOreMithril && p.Material.Metallic < 0.8 {
							t.Errorf("mithril ore expected high metallic, got %v", p.Material.Metallic)
						}
					}
				}
			}
			if !found {
				t.Fatalf("expected material %q in ore-vein parts, got %v", wantMat, stats.Materials)
			}
		})
	}
}

func TestBuildMineDeterminismAndOverrides(t *testing.T) {
	spec := MineSpec{
		Type:   MineTypeChamber,
		Ore:    MineOreCrystal,
		Width:  7.2,
		Depth:  9.0,
		Height: 4.1,
		Seed:   42,
	}
	scA, statsA, err := BuildMine(spec)
	if err != nil {
		t.Fatalf("BuildMine A: %v", err)
	}
	scB, statsB, err := BuildMine(spec)
	if err != nil {
		t.Fatalf("BuildMine B: %v", err)
	}
	if statsA.Width != 7.2 || statsA.Depth != 9.0 || statsA.Height != 4.1 {
		t.Fatalf("dimension overrides not applied: %+v", statsA)
	}
	if statsA.Vertices != statsB.Vertices || statsA.Triangles != statsB.Triangles {
		t.Fatalf("stats mismatch across identical runs: %+v vs %+v", statsA, statsB)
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
		t.Fatalf("GLB output is not byte-identical for identical seed")
	}
}

func TestBuildMineInvalidSpecs(t *testing.T) {
	cases := []struct {
		name string
		spec MineSpec
	}{
		{"unknown type", MineSpec{Type: "quarry"}},
		{"unknown ore", MineSpec{Type: MineTypeOreVein, Ore: "unobtainium"}},
		{"negative width", MineSpec{Type: MineTypePortal, Width: -2}},
		{"too small depth", MineSpec{Type: MineTypePortal, Depth: 0.01}},
		{"too large height", MineSpec{Type: MineTypePortal, Height: 999}},
		{"nan width", MineSpec{Type: MineTypePortal, Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMine(tc.spec); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
