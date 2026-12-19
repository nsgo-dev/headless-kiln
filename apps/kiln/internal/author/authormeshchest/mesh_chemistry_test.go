package authormeshchest

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildChemistryAllPresets(t *testing.T) {
	presets := []string{"distillation", "alchemist", "madlab", "rack", "bioreactor"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshChemistryOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshChemistry(opts)
			if err != nil {
				t.Fatalf("BuildMeshChemistry(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			wantH := opts.Height * opts.Scale
			if math.Abs(rep.BoundsMax[1]-wantH) > 1e-2 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], wantH)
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

func TestBuildChemistryParameterEffects(t *testing.T) {
	base := DefaultMeshChemistryOptions()
	base.Preset = "rack"
	base.Tubes = 4
	base.Flasks = 1
	base.Segments = 12
	_, repBase, err := BuildMeshChemistry(base)
	if err != nil {
		t.Fatalf("base rack: %v", err)
	}

	moreTubes := base
	moreTubes.Tubes = 10
	_, repTubes, err := BuildMeshChemistry(moreTubes)
	if err != nil {
		t.Fatalf("more tubes: %v", err)
	}
	if repTubes.Triangles <= repBase.Triangles {
		t.Fatalf("expected more tubes to increase triangles: 10=%d vs 4=%d", repTubes.Triangles, repBase.Triangles)
	}

	moreFlasks := base
	moreFlasks.Flasks = 4
	_, repFlasks, err := BuildMeshChemistry(moreFlasks)
	if err != nil {
		t.Fatalf("more flasks: %v", err)
	}
	if repFlasks.Triangles <= repBase.Triangles {
		t.Fatalf("expected more flasks to increase triangles: 4=%d vs 1=%d", repFlasks.Triangles, repBase.Triangles)
	}

	scaled := DefaultMeshChemistryOptions()
	scaled.Preset = "bioreactor"
	scaled.Scale = 1.5
	scaled.Width = 0.90
	scaled.Height = 0.60
	scaled.StandColor = ""
	scaled.GlassColor = ""
	scaled.FluidAColor = ""
	scaled.FluidBColor = ""
	scaled.FlameColor = ""
	_, repScaled, err := BuildMeshChemistry(scaled)
	if err != nil {
		t.Fatalf("scaled bioreactor: %v", err)
	}
	wantH := scaled.Height * scaled.Scale
	if math.Abs(repScaled.BoundsMax[1]-wantH) > 1e-2 {
		t.Fatalf("scaled height mismatch: got %v, want %v", repScaled.BoundsMax[1], wantH)
	}
}

func TestBuildChemistryDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "chem_a.glb")
	outB := filepath.Join(dir, "chem_b.glb")
	outC := filepath.Join(dir, "chem_c.glb")

	opts := DefaultMeshChemistryOptions()
	opts.Preset = "madlab"
	opts.Seed = 42

	repA, err := WriteMeshChemistryGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshChemistryGLB A: %v", err)
	}
	repB, err := WriteMeshChemistryGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshChemistryGLB B: %v", err)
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
	if _, err := WriteMeshChemistryGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshChemistryGLB C: %v", err)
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
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildChemistryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshChemistryOptions)
	}{
		{"bad preset", func(o *MeshChemistryOptions) { o.Preset = "cauldron" }},
		{"zero scale", func(o *MeshChemistryOptions) { o.Scale = 0 }},
		{"neg scale", func(o *MeshChemistryOptions) { o.Scale = -1 }},
		{"nan scale", func(o *MeshChemistryOptions) { o.Scale = math.NaN() }},
		{"zero width", func(o *MeshChemistryOptions) { o.Width = 0 }},
		{"inf width", func(o *MeshChemistryOptions) { o.Width = math.Inf(1) }},
		{"zero height", func(o *MeshChemistryOptions) { o.Height = 0 }},
		{"neg height", func(o *MeshChemistryOptions) { o.Height = -0.2 }},
		{"low tubes", func(o *MeshChemistryOptions) { o.Tubes = 1 }},
		{"high tubes", func(o *MeshChemistryOptions) { o.Tubes = 17 }},
		{"low flasks", func(o *MeshChemistryOptions) { o.Flasks = 0 }},
		{"high flasks", func(o *MeshChemistryOptions) { o.Flasks = 7 }},
		{"low segments", func(o *MeshChemistryOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshChemistryOptions) { o.Segments = 65 }},
		{"bad stand color", func(o *MeshChemistryOptions) { o.StandColor = "oak" }},
		{"bad glass color", func(o *MeshChemistryOptions) { o.GlassColor = "#12345" }},
		{"bad fluidA color", func(o *MeshChemistryOptions) { o.FluidAColor = "#gggggg" }},
		{"bad fluidB color", func(o *MeshChemistryOptions) { o.FluidBColor = "blue" }},
		{"bad flame color", func(o *MeshChemistryOptions) { o.FlameColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshChemistryOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshChemistry(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshChemistryGLB("   ", DefaultMeshChemistryOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
