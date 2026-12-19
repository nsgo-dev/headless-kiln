package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mpyrBoolPtr(v bool) *bool { return &v }

func TestMeshPyramidAllStylesBuildGroundAndRoundTrip(t *testing.T) {
	styles := MeshPyramidStyles()
	if len(styles) != 5 {
		t.Fatalf("MeshPyramidStyles len = %d, want 5", len(styles))
	}

	for _, style := range styles {
		t.Run(string(style), func(t *testing.T) {
			built, rep, err := BuildMeshPyramid(MeshPyramidOptions{
				Style: style,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildMeshPyramid(%s): %v", style, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildMeshPyramid(%s) returned empty built scene", style)
			}
			if rep.Style != style {
				t.Errorf("Style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < 4 {
				t.Errorf("expected at least 4 PBR materials for %s, got %v", style, rep.Materials)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Errorf("missing UVs or tangents: hasUVs=%v hasTangents=%v", rep.HasUVs, rep.HasTangents)
			}
			wantEmissive := style == MeshPyramidScifi
			if rep.HasEmissive != wantEmissive {
				t.Errorf("HasEmissive = %v, want %v for %s", rep.HasEmissive, wantEmissive, style)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-3 {
				t.Errorf("pyramid not grounded on y=0: minY=%f", rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 1.0 {
				t.Errorf("pyramid height too small: maxY=%f", rep.Bounds.Max[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("normal count mismatch in %s", p.Material.Name)
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("UV count mismatch in %s", p.Material.Name)
					}
					if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
						t.Fatalf("tangent count mismatch in %s", p.Material.Name)
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("non-unit normal at %s[%d]: len=%f", p.Material.Name, i, l)
						}
					}
				}
			}

			glb, _, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", style, err)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if doc == nil || len(doc.Meshes) == 0 {
				t.Fatalf("gltf.Load(%s) returned empty document", style)
			}
		})
	}
}

func TestMeshPyramidTiersAndToggles(t *testing.T) {
	for _, style := range []MeshPyramidStyle{MeshPyramidMayan, MeshPyramidZiggurat, MeshPyramidRuined} {
		_, rep3, err := BuildMeshPyramid(MeshPyramidOptions{Style: style, Tiers: 3, Seed: 3})
		if err != nil {
			t.Fatalf("BuildMeshPyramid(%s, tiers=3): %v", style, err)
		}
		_, rep10, err := BuildMeshPyramid(MeshPyramidOptions{Style: style, Tiers: 10, Seed: 3})
		if err != nil {
			t.Fatalf("BuildMeshPyramid(%s, tiers=10): %v", style, err)
		}
		if rep3.Tiers != 3 || rep10.Tiers != 10 {
			t.Fatalf("unexpected tiers report: %d vs %d", rep3.Tiers, rep10.Tiers)
		}
		if rep10.Triangles <= rep3.Triangles {
			t.Errorf("%s: expected 10 tiers (%d tris) > 3 tiers (%d tris)", style, rep10.Triangles, rep3.Triangles)
		}
	}

	// Sci-fi with glow=false disables emissive.
	_, scifiNoGlow, err := BuildMeshPyramid(MeshPyramidOptions{
		Style: MeshPyramidScifi,
		Glow:  mpyrBoolPtr(false),
	})
	if err != nil {
		t.Fatalf("scifi glow=false: %v", err)
	}
	if scifiNoGlow.Glow || scifiNoGlow.HasEmissive {
		t.Errorf("expected scifi glow=false to have no emissive: glow=%v hasEmissive=%v", scifiNoGlow.Glow, scifiNoGlow.HasEmissive)
	}

	// Egyptian with glow=true enables emissive material.
	_, egyptGlow, err := BuildMeshPyramid(MeshPyramidOptions{
		Style: MeshPyramidEgyptian,
		Glow:  mpyrBoolPtr(true),
	})
	if err != nil {
		t.Fatalf("egyptian glow=true: %v", err)
	}
	if !egyptGlow.Glow || !egyptGlow.HasEmissive || !slices.Contains(egyptGlow.Materials, "pyramid_glow") {
		t.Errorf("expected egyptian glow=true to emit pyramid_glow: %+v", egyptGlow)
	}

	// Capstone toggle on egyptian and scifi.
	_, egyptNoCap, err := BuildMeshPyramid(MeshPyramidOptions{
		Style:    MeshPyramidEgyptian,
		Capstone: mpyrBoolPtr(false),
	})
	if err != nil {
		t.Fatalf("egyptian capstone=false: %v", err)
	}
	if egyptNoCap.Capstone {
		t.Errorf("expected Capstone=false")
	}
	_, scifiNoCap, err := BuildMeshPyramid(MeshPyramidOptions{
		Style:    MeshPyramidScifi,
		Capstone: mpyrBoolPtr(false),
	})
	if err != nil {
		t.Fatalf("scifi capstone=false: %v", err)
	}
	if scifiNoCap.Capstone {
		t.Errorf("expected scifi Capstone=false")
	}
}

func TestMeshPyramidRuinedDeterminism(t *testing.T) {
	b1, _, err := BuildMeshPyramid(MeshPyramidOptions{Style: MeshPyramidRuined, Seed: 42})
	if err != nil {
		t.Fatalf("build 1: %v", err)
	}
	b2, _, err := BuildMeshPyramid(MeshPyramidOptions{Style: MeshPyramidRuined, Seed: 42})
	if err != nil {
		t.Fatalf("build 2: %v", err)
	}
	b3, _, err := BuildMeshPyramid(MeshPyramidOptions{Style: MeshPyramidRuined, Seed: 99})
	if err != nil {
		t.Fatalf("build 3: %v", err)
	}

	g1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("export 1: %v", err)
	}
	g2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("export 2: %v", err)
	}
	g3, _, err := sceneexportglb.ExportGLB(b3, nil)
	if err != nil {
		t.Fatalf("export 3: %v", err)
	}

	if !bytes.Equal(g1, g2) {
		t.Fatalf("same seed produced different GLB bytes")
	}
	if bytes.Equal(g1, g3) {
		t.Fatalf("different seeds produced identical GLB bytes for ruined pyramid")
	}
}

func TestMeshPyramidValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshPyramidOptions
	}{
		{"bad-style", MeshPyramidOptions{Style: "aztec"}},
		{"neg-base", MeshPyramidOptions{Base: -4}},
		{"nan-base", MeshPyramidOptions{Base: math.NaN()}},
		{"neg-height", MeshPyramidOptions{Height: -2}},
		{"tiers-low", MeshPyramidOptions{Tiers: 2}},
		{"tiers-high", MeshPyramidOptions{Tiers: 13}},
		{"bad-stone-color", MeshPyramidOptions{StoneColor: "not-a-hex"}},
		{"bad-trim-color", MeshPyramidOptions{TrimColor: "#12"}},
		{"bad-accent-color", MeshPyramidOptions{AccentColor: "#GGGGGG"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshPyramid(tc.opts); err == nil {
				t.Errorf("BuildMeshPyramid(%+v) succeeded, want error", tc.opts)
			}
		})
	}
}

func TestWriteMeshPyramidGLB(t *testing.T) {
	out := filepath.Join(t.TempDir(), "mayan.glb")
	rep, nBytes, err := WriteMeshPyramidGLB(out, MeshPyramidOptions{
		Style:  MeshPyramidMayan,
		Base:   20,
		Height: 14,
		Tiers:  7,
	})
	if err != nil {
		t.Fatalf("WriteMeshPyramidGLB: %v", err)
	}
	if nBytes <= 12 || rep.Triangles <= 0 {
		t.Fatalf("unexpected write result: bytes=%d rep=%+v", nBytes, rep)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(raw) != nBytes || string(raw[:4]) != "glTF" {
		t.Fatalf("invalid GLB file: len=%d want=%d", len(raw), nBytes)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
}
