package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildSledAllPresets(t *testing.T) {
	presets := []string{"flyer", "toboggan", "skeleton", "snowracer", "pulk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshSledOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshSled(opts)
			if err != nil {
				t.Fatalf("BuildMeshSled(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 4 {
				t.Fatalf("expected 4 multi-material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0 || rep.BoundsMax[2] <= rep.BoundsMin[2] || rep.BoundsMax[0] <= rep.BoundsMin[0] {
				t.Fatalf("%s degenerate bounds: min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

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
			}
		})
	}
}

func TestBuildSledOptionsAffectGeometry(t *testing.T) {
	// Cargo toggle adds accessories/cargo geometry.
	for _, preset := range []string{"flyer", "toboggan", "skeleton", "snowracer", "pulk"} {
		withCargo := DefaultMeshSledOptions()
		withCargo.Preset = preset
		withCargo.Cargo = true
		_, repWith, err := BuildMeshSled(withCargo)
		if err != nil {
			t.Fatalf("%s with cargo: %v", preset, err)
		}

		noCargo := withCargo
		noCargo.Cargo = false
		_, repNo, err := BuildMeshSled(noCargo)
		if err != nil {
			t.Fatalf("%s without cargo: %v", preset, err)
		}
		if repWith.Triangles <= repNo.Triangles {
			t.Fatalf("%s expected cargo=true to add triangles: with=%d without=%d", preset, repWith.Triangles, repNo.Triangles)
		}
	}

	// More slats and higher segments produce more triangles.
	low := DefaultMeshSledOptions()
	low.Preset = "toboggan"
	low.Slats = 3
	low.Segments = 8
	_, repLow, err := BuildMeshSled(low)
	if err != nil {
		t.Fatalf("low toboggan: %v", err)
	}

	high := low
	high.Slats = 9
	high.Segments = 28
	_, repHigh, err := BuildMeshSled(high)
	if err != nil {
		t.Fatalf("high toboggan: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more slats/segments to yield more triangles: high=%d low=%d", repHigh.Triangles, repLow.Triangles)
	}
}

func TestBuildSledDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "sled_a.glb")
	outB := filepath.Join(dir, "sled_b.glb")
	outC := filepath.Join(dir, "sled_c.glb")

	opts := DefaultMeshSledOptions()
	opts.Preset = "pulk"
	opts.Length = 1.65
	opts.Width = 0.62
	opts.Height = 0.30
	opts.WoodColor = "#d95b26"
	opts.SteelColor = "#b5c0cc"
	opts.RopeColor = "#2a2e33"
	opts.AccentColor = "#e0b422"
	opts.Seed = 42

	repA, err := WriteMeshSledGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSledGLB A: %v", err)
	}
	repB, err := WriteMeshSledGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSledGLB B: %v", err)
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
	if _, err := WriteMeshSledGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSledGLB C: %v", err)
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

func TestBuildSledValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshSledOptions)
	}{
		{"bad preset", func(o *MeshSledOptions) { o.Preset = "bobsled" }},
		{"zero length", func(o *MeshSledOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshSledOptions) { o.Width = -0.4 }},
		{"nan height", func(o *MeshSledOptions) { o.Height = math.NaN() }},
		{"inf curl", func(o *MeshSledOptions) { o.CurlRadius = math.Inf(1) }},
		{"low slats", func(o *MeshSledOptions) { o.Slats = 2 }},
		{"high slats", func(o *MeshSledOptions) { o.Slats = 13 }},
		{"low segments", func(o *MeshSledOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshSledOptions) { o.Segments = 49 }},
		{"bad wood color", func(o *MeshSledOptions) { o.WoodColor = "oak" }},
		{"bad steel color", func(o *MeshSledOptions) { o.SteelColor = "#12345" }},
		{"bad rope color", func(o *MeshSledOptions) { o.RopeColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshSledOptions) { o.AccentColor = "red" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSledOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshSled(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSledGLB("   ", DefaultMeshSledOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
