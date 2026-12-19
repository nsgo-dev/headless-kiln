package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildLighthouseAllPresets(t *testing.T) {
	presets := []string{"coastal", "stone", "harbor", "pharos", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshLighthouseOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshLighthouse(opts)
			if err != nil {
				t.Fatalf("BuildMeshLighthouse(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true for %s", preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-2 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], opts.Height)
			}

			emissiveParts := 0
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid index count %d", preset, pi, len(m.Indices))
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
					emissiveParts++
				}
			}
			if emissiveParts == 0 {
				t.Fatalf("%s expected at least one emissive material", preset)
			}
		})
	}
}

func TestBuildLighthouseParameters(t *testing.T) {
	fine := DefaultMeshLighthouseOptions()
	fine.Preset = "coastal"
	fine.Height = 30.0
	fine.BaseRadius = 4.0
	fine.TopRadius = 2.2
	fine.GalleryRadius = 3.0
	fine.Stripes = 7
	fine.Segments = 36
	_, repFine, err := BuildMeshLighthouse(fine)
	if err != nil {
		t.Fatalf("fine coastal: %v", err)
	}
	if math.Abs(repFine.BoundsMin[1]) > 1e-4 || math.Abs(repFine.BoundsMax[1]-30.0) > 1e-2 {
		t.Fatalf("tall bounds mismatch: min=%v max=%v", repFine.BoundsMin, repFine.BoundsMax)
	}

	coarse := fine
	coarse.Segments = 12
	coarse.Stripes = 0
	_, repCoarse, err := BuildMeshLighthouse(coarse)
	if err != nil {
		t.Fatalf("coarse coastal: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments/stripes to yield more triangles: fine=%d coarse=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
	if repCoarse.Submeshes != 5 {
		t.Fatalf("expected 5 submeshes even with stripes=0, got %d", repCoarse.Submeshes)
	}
}

func TestBuildLighthouseDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "lighthouse_a.glb")
	outB := filepath.Join(dir, "lighthouse_b.glb")
	outC := filepath.Join(dir, "lighthouse_c.glb")

	opts := DefaultMeshLighthouseOptions()
	opts.Preset = "scifi"
	opts.TowerColor = "#d8dce4"
	opts.StripeColor = "#2478d0"
	opts.RoofColor = "#1f242c"
	opts.LightColor = "#42f5e6"
	opts.StoneColor = "#4a4f59"
	opts.Seed = 42

	repA, err := WriteMeshLighthouseGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshLighthouseGLB A: %v", err)
	}
	repB, err := WriteMeshLighthouseGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshLighthouseGLB B: %v", err)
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
	if _, err := WriteMeshLighthouseGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshLighthouseGLB C: %v", err)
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
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildLighthouseValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshLighthouseOptions)
	}{
		{"bad preset", func(o *MeshLighthouseOptions) { o.Preset = "windmill" }},
		{"zero height", func(o *MeshLighthouseOptions) { o.Height = 0 }},
		{"neg height", func(o *MeshLighthouseOptions) { o.Height = -5 }},
		{"nan height", func(o *MeshLighthouseOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshLighthouseOptions) { o.Height = math.Inf(1) }},
		{"zero base radius", func(o *MeshLighthouseOptions) { o.BaseRadius = 0 }},
		{"zero top radius", func(o *MeshLighthouseOptions) { o.TopRadius = 0 }},
		{"zero gallery radius", func(o *MeshLighthouseOptions) { o.GalleryRadius = 0 }},
		{"neg stripes", func(o *MeshLighthouseOptions) { o.Stripes = -1 }},
		{"high stripes", func(o *MeshLighthouseOptions) { o.Stripes = 25 }},
		{"low segments", func(o *MeshLighthouseOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshLighthouseOptions) { o.Segments = 65 }},
		{"bad tower color", func(o *MeshLighthouseOptions) { o.TowerColor = "white" }},
		{"bad stripe color", func(o *MeshLighthouseOptions) { o.StripeColor = "#12345" }},
		{"bad roof color", func(o *MeshLighthouseOptions) { o.RoofColor = "#zzzzzz" }},
		{"bad light color", func(o *MeshLighthouseOptions) { o.LightColor = "glow" }},
		{"bad stone color", func(o *MeshLighthouseOptions) { o.StoneColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshLighthouseOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshLighthouse(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshLighthouseGLB("   ", DefaultMeshLighthouseOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
