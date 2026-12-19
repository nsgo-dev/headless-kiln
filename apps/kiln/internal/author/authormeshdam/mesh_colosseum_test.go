package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildColosseumAllPresets(t *testing.T) {
	presets := []string{"roman", "ruined", "greek", "tournament", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshColosseumOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshColosseum(opts)
			if err != nil {
				t.Fatalf("BuildMeshColosseum(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 4 {
				t.Fatalf("expected 4 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > opts.Height*0.03 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.Height)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d is empty", preset, pi)
				}
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
			}

			// Sci-fi accent material must carry emissive glow.
			accentMat := built.Drawables[0].Parts[3].Material
			emissiveSum := accentMat.Emissive.X + accentMat.Emissive.Y + accentMat.Emissive.Z
			if preset == "scifi" && emissiveSum <= 0 {
				t.Fatalf("scifi accent material expected emissive > 0, got %v", accentMat.Emissive)
			}
			if preset != "scifi" && emissiveSum != 0 {
				t.Fatalf("%s accent material expected zero emissive, got %v", preset, accentMat.Emissive)
			}
		})
	}
}

func TestBuildColosseumParametersAffectGeometry(t *testing.T) {
	base := DefaultMeshColosseumOptions()
	base.Preset = "roman"
	base.Tiers = 2
	base.Bays = 16
	base.SeatRows = 6
	_, repLow, err := BuildMeshColosseum(base)
	if err != nil {
		t.Fatalf("low detail roman: %v", err)
	}

	high := base
	high.Tiers = 4
	high.Bays = 36
	high.SeatRows = 14
	_, repHigh, err := BuildMeshColosseum(high)
	if err != nil {
		t.Fatalf("high detail roman: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more tiers/bays/rows to increase triangles: high=%d low=%d", repHigh.Triangles, repLow.Triangles)
	}

	// Ruined damage parameter should alter collapse & rubble geometry.
	ruinLow := DefaultMeshColosseumOptions()
	ruinLow.Preset = "ruined"
	ruinLow.Damage = 0.15
	_, repRuinLow, err := BuildMeshColosseum(ruinLow)
	if err != nil {
		t.Fatalf("ruined low damage: %v", err)
	}
	ruinHigh := ruinLow
	ruinHigh.Damage = 0.85
	_, repRuinHigh, err := BuildMeshColosseum(ruinHigh)
	if err != nil {
		t.Fatalf("ruined high damage: %v", err)
	}
	if repRuinLow.Triangles == repRuinHigh.Triangles {
		t.Fatalf("expected different damage levels to produce distinct geometry: both=%d tris", repRuinLow.Triangles)
	}
}

func TestBuildColosseumDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "colosseum_a.glb")
	outB := filepath.Join(dir, "colosseum_b.glb")
	outC := filepath.Join(dir, "colosseum_c.glb")

	opts := DefaultMeshColosseumOptions()
	opts.Preset = "ruined"
	opts.RadiusX = 32
	opts.RadiusZ = 25
	opts.Height = 18
	opts.Tiers = 3
	opts.Bays = 24
	opts.SeatRows = 8
	opts.Damage = 0.55
	opts.StoneColor = "#d8c7aa"
	opts.SandColor = "#cca977"
	opts.TrimColor = "#b5a489"
	opts.AccentColor = "#9e2a2b"
	opts.Seed = 42

	repA, err := WriteMeshColosseumGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshColosseumGLB A: %v", err)
	}
	repB, err := WriteMeshColosseumGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshColosseumGLB B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output not deterministic for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshColosseumGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshColosseumGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildColosseumValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshColosseumOptions)
	}{
		{"bad preset", func(o *MeshColosseumOptions) { o.Preset = "stadium" }},
		{"zero radiusX", func(o *MeshColosseumOptions) { o.RadiusX = 0 }},
		{"neg radiusZ", func(o *MeshColosseumOptions) { o.RadiusZ = -5 }},
		{"nan height", func(o *MeshColosseumOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshColosseumOptions) { o.Height = math.Inf(1) }},
		{"low tiers", func(o *MeshColosseumOptions) { o.Tiers = 0 }},
		{"high tiers", func(o *MeshColosseumOptions) { o.Tiers = 6 }},
		{"low bays", func(o *MeshColosseumOptions) { o.Bays = 7 }},
		{"high bays", func(o *MeshColosseumOptions) { o.Bays = 65 }},
		{"low seatRows", func(o *MeshColosseumOptions) { o.SeatRows = 2 }},
		{"high seatRows", func(o *MeshColosseumOptions) { o.SeatRows = 25 }},
		{"neg damage", func(o *MeshColosseumOptions) { o.Damage = -0.1 }},
		{"high damage", func(o *MeshColosseumOptions) { o.Damage = 1.1 }},
		{"bad stone color", func(o *MeshColosseumOptions) { o.StoneColor = "stone" }},
		{"bad sand color", func(o *MeshColosseumOptions) { o.SandColor = "#12345" }},
		{"bad trim color", func(o *MeshColosseumOptions) { o.TrimColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshColosseumOptions) { o.AccentColor = "red" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshColosseumOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshColosseum(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshColosseumGLB("   ", DefaultMeshColosseumOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
