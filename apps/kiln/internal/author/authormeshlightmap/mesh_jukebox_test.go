package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildJukeboxAllPresets(t *testing.T) {
	presets := []string{"wurlitzer", "chrome", "wallbox", "cyberpunk", "steampunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshJukeboxOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshJukebox(opts)
			if err != nil {
				t.Fatalf("BuildMeshJukebox(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 7 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 7 {
				t.Fatalf("expected 7 multi-material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-rep.Height) > 1e-3 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], rep.Height)
			}

			emissiveCount := 0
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
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					emissiveCount++
				}
			}
			if emissiveCount < 2 {
				t.Fatalf("%s expected at least 2 emissive neon material groups, got %d", preset, emissiveCount)
			}
		})
	}
}

func TestBuildJukeboxOptionsAndScaling(t *testing.T) {
	base := DefaultMeshJukeboxOptions()
	base.Preset = "chrome"
	base.Buttons = 8
	base.Records = 4
	base.Segments = 12
	_, repLow, err := BuildMeshJukebox(base)
	if err != nil {
		t.Fatalf("low detail build: %v", err)
	}

	high := base
	high.Buttons = 32
	high.Records = 20
	high.Segments = 32
	high.Width = 1.15
	high.Depth = 0.85
	high.Height = 1.85
	_, repHigh, err := BuildMeshJukebox(high)
	if err != nil {
		t.Fatalf("high detail build: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles || repHigh.Vertices <= repLow.Vertices {
		t.Fatalf("expected more buttons/records/segments to increase geometry: high=(%d,%d) low=(%d,%d)",
			repHigh.Vertices, repHigh.Triangles, repLow.Vertices, repLow.Triangles)
	}
	if math.Abs(repHigh.BoundsMin[1]) > 1e-4 || math.Abs(repHigh.BoundsMax[1]-1.85) > 1e-3 {
		t.Fatalf("scaled height mismatch: boundsMin=%v boundsMax=%v", repHigh.BoundsMin, repHigh.BoundsMax)
	}
}

func TestBuildJukeboxDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "jukebox_a.glb")
	outB := filepath.Join(dir, "jukebox_b.glb")
	outC := filepath.Join(dir, "jukebox_c.glb")

	opts := DefaultMeshJukeboxOptions()
	opts.Preset = "cyberpunk"
	opts.WoodColor = "#141824"
	opts.ChromeColor = "#687890"
	opts.GrilleColor = "#0e1118"
	opts.NeonAColor = "#ff22cc"
	opts.NeonBColor = "#00f0ff"
	opts.Seed = 42

	repA, err := WriteMeshJukeboxGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshJukeboxGLB A: %v", err)
	}
	repB, err := WriteMeshJukeboxGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshJukeboxGLB B: %v", err)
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
	if _, err := WriteMeshJukeboxGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshJukeboxGLB C: %v", err)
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
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildJukeboxValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshJukeboxOptions)
	}{
		{"bad preset", func(o *MeshJukeboxOptions) { o.Preset = "gramophone" }},
		{"neg width", func(o *MeshJukeboxOptions) { o.Width = -0.5 }},
		{"nan depth", func(o *MeshJukeboxOptions) { o.Depth = math.NaN() }},
		{"inf height", func(o *MeshJukeboxOptions) { o.Height = math.Inf(1) }},
		{"low buttons", func(o *MeshJukeboxOptions) { o.Buttons = 2 }},
		{"high buttons", func(o *MeshJukeboxOptions) { o.Buttons = 99 }},
		{"neg records", func(o *MeshJukeboxOptions) { o.Records = -1 }},
		{"high records", func(o *MeshJukeboxOptions) { o.Records = 50 }},
		{"low segments", func(o *MeshJukeboxOptions) { o.Segments = 4 }},
		{"high segments", func(o *MeshJukeboxOptions) { o.Segments = 100 }},
		{"bad wood color", func(o *MeshJukeboxOptions) { o.WoodColor = "brown" }},
		{"bad chrome color", func(o *MeshJukeboxOptions) { o.ChromeColor = "#12345" }},
		{"bad grille color", func(o *MeshJukeboxOptions) { o.GrilleColor = "#zzzzzz" }},
		{"bad neon a color", func(o *MeshJukeboxOptions) { o.NeonAColor = "amber" }},
		{"bad neon b color", func(o *MeshJukeboxOptions) { o.NeonBColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshJukeboxOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshJukebox(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshJukeboxGLB("   ", DefaultMeshJukeboxOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
