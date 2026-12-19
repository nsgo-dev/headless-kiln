package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildSmithAllPresets(t *testing.T) {
	presets := []string{"medieval", "dwarven", "japanese", "frontier", "arcane"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshSmithOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshSmith(opts)
			if err != nil {
				t.Fatalf("BuildMeshSmith(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 PBR submeshes for %s, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height {
				t.Fatalf("%s height too small: boundsMax=%v, height=%v", preset, rep.BoundsMax, opts.Height)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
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
				em := part.Material.Emissive
				if em.X > 0 || em.Y > 0 || em.Z > 0 {
					hasEmissive = true
				}
			}
			if !hasEmissive {
				t.Fatalf("%s expected at least one emissive material for forge glow/runes", preset)
			}
		})
	}
}

func TestBuildSmithParametersAffectGeometry(t *testing.T) {
	// Porch toggle adds geometry and extends +Z bounds.
	withPorch := DefaultMeshSmithOptions()
	withPorch.Preset = "medieval"
	withPorch.Porch = true
	_, repWith, err := BuildMeshSmith(withPorch)
	if err != nil {
		t.Fatalf("with porch: %v", err)
	}

	noPorch := withPorch
	noPorch.Porch = false
	_, repNo, err := BuildMeshSmith(noPorch)
	if err != nil {
		t.Fatalf("without porch: %v", err)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected porch to add triangles: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}
	if repWith.BoundsMax[2] <= repNo.BoundsMax[2] {
		t.Fatalf("expected porch to extend +Z bounds: with=%v without=%v", repWith.BoundsMax[2], repNo.BoundsMax[2])
	}

	// Chimney height raises max Y.
	tallChim := DefaultMeshSmithOptions()
	tallChim.Preset = "dwarven"
	tallChim.ChimneyHeight = 7.5
	_, repTall, err := BuildMeshSmith(tallChim)
	if err != nil {
		t.Fatalf("tall chimney: %v", err)
	}
	if repTall.BoundsMax[1] < 7.4 {
		t.Fatalf("expected tall chimney boundsMax.Y >= 7.4, got %v", repTall.BoundsMax[1])
	}

	// Higher segments increases triangle count.
	fine := DefaultMeshSmithOptions()
	fine.Preset = "arcane"
	fine.Segments = 32
	_, repFine, err := BuildMeshSmith(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	coarse := fine
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshSmith(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to produce more triangles: seg32=%d seg8=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildSmithDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "smith_a.glb")
	outB := filepath.Join(dir, "smith_b.glb")
	outC := filepath.Join(dir, "smith_c.glb")

	opts := DefaultMeshSmithOptions()
	opts.Preset = "arcane"
	opts.Seed = 42
	opts.StoneColor = "#606478"
	opts.WoodColor = "#4C3828"
	opts.RoofColor = "#2E3A58"
	opts.IronColor = "#B88A44"
	opts.GlowColor = "#5566FF"

	repA, err := WriteMeshSmithGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSmithGLB A: %v", err)
	}
	repB, err := WriteMeshSmithGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSmithGLB B: %v", err)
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
		t.Fatalf("expected byte-identical deterministic GLB output for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch: %+v vs %+v", repA, repB)
	}

	// Valid GLB load round-trip.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Different seed yields distinct GLB bytes.
	opts.Seed = 99
	if _, err := WriteMeshSmithGLB(outC, opts); err != nil {
		t.Fatalf("WriteMeshSmithGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to vary ember/crystal placement")
	}
}

func TestBuildSmithValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshSmithOptions)
	}{
		{"bad preset", func(o *MeshSmithOptions) { o.Preset = "spaceship" }},
		{"zero length", func(o *MeshSmithOptions) { o.Length = 0 }},
		{"negative width", func(o *MeshSmithOptions) { o.Width = -2 }},
		{"zero height", func(o *MeshSmithOptions) { o.Height = 0 }},
		{"low roof pitch", func(o *MeshSmithOptions) { o.RoofPitch = 2 }},
		{"high roof pitch", func(o *MeshSmithOptions) { o.RoofPitch = 70 }},
		{"zero chimney", func(o *MeshSmithOptions) { o.ChimneyHeight = 0 }},
		{"low segments", func(o *MeshSmithOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshSmithOptions) { o.Segments = 65 }},
		{"bad stone color", func(o *MeshSmithOptions) { o.StoneColor = "nope" }},
		{"bad wood color", func(o *MeshSmithOptions) { o.WoodColor = "#12345" }},
		{"bad roof color", func(o *MeshSmithOptions) { o.RoofColor = "#ZZZZZZ" }},
		{"bad iron color", func(o *MeshSmithOptions) { o.IronColor = "bad" }},
		{"bad glow color", func(o *MeshSmithOptions) { o.GlowColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSmithOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshSmith(opts); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSmithGLB("", DefaultMeshSmithOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
