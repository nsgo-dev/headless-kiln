package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildRadioAllPresets(t *testing.T) {
	presets := []string{"cathedral", "boombox", "military", "bakelite", "ham"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshRadioOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshRadio(opts)
			if err != nil {
				t.Fatalf("BuildMeshRadio(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}

			// Verify dial material has positive emissive when dialGlow > 0.
			var dialEmissive float32
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "radio_dial" {
					dialEmissive = part.Material.Emissive.X + part.Material.Emissive.Y + part.Material.Emissive.Z
				}
				m := part.Mesh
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
			if dialEmissive <= 0 {
				t.Fatalf("%s expected glowing dial emissive > 0, got %v", preset, dialEmissive)
			}
		})
	}
}

func TestBuildRadioOptionsAndDialGlow(t *testing.T) {
	// DialGlow == 0 disables emissive glow.
	opts := DefaultMeshRadioOptions()
	opts.Preset = "boombox"
	opts.DialGlow = 0
	built, _, err := BuildMeshRadio(opts)
	if err != nil {
		t.Fatalf("BuildMeshRadio unlit: %v", err)
	}
	for _, part := range built.Drawables[0].Parts {
		if part.Material.Name == "radio_dial" {
			em := part.Material.Emissive
			if em.X != 0 || em.Y != 0 || em.Z != 0 {
				t.Fatalf("expected zero emissive when dialGlow=0, got %+v", em)
			}
		}
	}

	// Higher segments and more knobs increase geometry count.
	coarse := DefaultMeshRadioOptions()
	coarse.Preset = "cathedral"
	coarse.Segments = 10
	coarse.Knobs = 2
	_, repCoarse, err := BuildMeshRadio(coarse)
	if err != nil {
		t.Fatalf("coarse cathedral: %v", err)
	}

	fine := coarse
	fine.Segments = 32
	fine.Knobs = 5
	fine.AntennaLength = 0.40
	_, repFine, err := BuildMeshRadio(fine)
	if err != nil {
		t.Fatalf("fine cathedral: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles || repFine.Vertices <= repCoarse.Vertices {
		t.Fatalf("expected more segments/knobs/antenna to increase geometry: fine=(%d,%d) coarse=(%d,%d)",
			repFine.Vertices, repFine.Triangles, repCoarse.Vertices, repCoarse.Triangles)
	}
	if repFine.BoundsMax[1] <= repCoarse.BoundsMax[1] {
		t.Fatalf("expected antenna to raise max Y: fine=%v coarse=%v", repFine.BoundsMax[1], repCoarse.BoundsMax[1])
	}
}

func TestBuildRadioDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "radio_a.glb")
	outB := filepath.Join(dir, "radio_b.glb")
	outC := filepath.Join(dir, "radio_c.glb")

	opts := DefaultMeshRadioOptions()
	opts.Preset = "military"
	opts.Width = 0.30
	opts.Depth = 0.16
	opts.Height = 0.36
	opts.AntennaLength = 0.72
	opts.Knobs = 5
	opts.DialGlow = 1.5
	opts.BodyColor = "#425033"
	opts.GrilleColor = "#242820"
	opts.ChromeColor = "#889088"
	opts.DialColor = "#66f258"
	opts.AccentColor = "#1a1c18"
	opts.Seed = 42

	repA, err := WriteMeshRadioGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshRadioGLB A: %v", err)
	}
	repB, err := WriteMeshRadioGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshRadioGLB B: %v", err)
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

	// Different seed produces distinct deterministic geometry.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshRadioGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshRadioGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildRadioValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshRadioOptions)
	}{
		{"bad preset", func(o *MeshRadioOptions) { o.Preset = "phonograph" }},
		{"neg width", func(o *MeshRadioOptions) { o.Width = -0.1 }},
		{"nan width", func(o *MeshRadioOptions) { o.Width = math.NaN() }},
		{"neg depth", func(o *MeshRadioOptions) { o.Depth = -0.1 }},
		{"neg height", func(o *MeshRadioOptions) { o.Height = -0.1 }},
		{"neg antenna", func(o *MeshRadioOptions) { o.AntennaLength = -0.2 }},
		{"neg knobs", func(o *MeshRadioOptions) { o.Knobs = -1 }},
		{"too many knobs", func(o *MeshRadioOptions) { o.Knobs = 13 }},
		{"neg dial glow", func(o *MeshRadioOptions) { o.DialGlow = -0.1 }},
		{"high dial glow", func(o *MeshRadioOptions) { o.DialGlow = 4.5 }},
		{"low segments", func(o *MeshRadioOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshRadioOptions) { o.Segments = 65 }},
		{"bad body color", func(o *MeshRadioOptions) { o.BodyColor = "walnut" }},
		{"bad grille color", func(o *MeshRadioOptions) { o.GrilleColor = "#12345" }},
		{"bad chrome color", func(o *MeshRadioOptions) { o.ChromeColor = "chrome" }},
		{"bad dial color", func(o *MeshRadioOptions) { o.DialColor = "#gggggg" }},
		{"bad accent color", func(o *MeshRadioOptions) { o.AccentColor = "123456" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshRadioOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshRadio(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshRadioGLB("   ", DefaultMeshRadioOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
