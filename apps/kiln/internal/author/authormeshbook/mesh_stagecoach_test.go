package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildStagecoachAllPresets(t *testing.T) {
	presets := []string{
		MeshStagecoachPresetWestern,
		MeshStagecoachPresetRoyal,
		MeshStagecoachPresetGothic,
		MeshStagecoachPresetArmored,
		MeshStagecoachPresetMail,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshStagecoachOptions()
			opts.Preset = preset
			built, rep, err := BuildStagecoach(opts)
			if err != nil {
				t.Fatalf("BuildStagecoach(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 7 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 7 {
				t.Fatalf("expected 7 submeshes for %s, got %d (materials=%v)", preset, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.Height*0.80 || rep.BoundsMax[1] > rep.Height*1.20 {
				t.Fatalf("%s height out of expected range: boundsMax.Y=%v, height=%v", preset, rep.BoundsMax[1], rep.Height)
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if part.Material.Name == "stagecoach_light" {
					e := part.Material.Emissive
					if e.X > 0 || e.Y > 0 || e.Z > 0 {
						foundEmissive = true
					}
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
			if !foundEmissive {
				t.Fatalf("%s expected emissive stagecoach_light material", preset)
			}
		})
	}
}

func TestBuildStagecoachOptionsAndToggles(t *testing.T) {
	base := DefaultMeshStagecoachOptions()
	base.Preset = MeshStagecoachPresetWestern
	_, repBase, err := BuildStagecoach(base)
	if err != nil {
		t.Fatalf("base western: %v", err)
	}

	noLanterns := base
	noLanterns.Lanterns = false
	_, repNoLanterns, err := BuildStagecoach(noLanterns)
	if err != nil {
		t.Fatalf("no lanterns: %v", err)
	}
	if repNoLanterns.Submeshes != 6 {
		t.Fatalf("expected 6 submeshes without lanterns, got %d (%v)", repNoLanterns.Submeshes, repNoLanterns.Materials)
	}
	if repNoLanterns.Triangles >= repBase.Triangles {
		t.Fatalf("expected fewer triangles without lanterns: with=%d without=%d", repBase.Triangles, repNoLanterns.Triangles)
	}

	noLuggage := base
	noLuggage.Luggage = false
	_, repNoLuggage, err := BuildStagecoach(noLuggage)
	if err != nil {
		t.Fatalf("no luggage: %v", err)
	}
	if repNoLuggage.Triangles >= repBase.Triangles {
		t.Fatalf("expected fewer triangles without luggage: with=%d without=%d", repBase.Triangles, repNoLuggage.Triangles)
	}

	custom := DefaultMeshStagecoachOptions()
	custom.Preset = MeshStagecoachPresetMail
	custom.Length = 5.4
	custom.Width = 2.6
	custom.Height = 3.1
	custom.RearWheelRadius = 0.85
	custom.FrontWheelRadius = 0.62
	custom.Spokes = 20
	custom.Segments = 32
	_, repCustom, err := BuildStagecoach(custom)
	if err != nil {
		t.Fatalf("custom mail: %v", err)
	}
	if repCustom.Length != 5.4 || repCustom.Width != 2.6 || repCustom.Height != 3.1 ||
		repCustom.RearWheelRadius != 0.85 || repCustom.FrontWheelRadius != 0.62 ||
		repCustom.Spokes != 20 || repCustom.Segments != 32 {
		t.Fatalf("custom report mismatch: %+v", repCustom)
	}
	if math.Abs(repCustom.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom coach not grounded: boundsMin=%v", repCustom.BoundsMin)
	}

	coarse := custom
	coarse.Spokes = 8
	coarse.Segments = 10
	_, repCoarse, err := BuildStagecoach(coarse)
	if err != nil {
		t.Fatalf("coarse mail: %v", err)
	}
	if repCustom.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected higher spokes/segments to produce more triangles: high=%d low=%d",
			repCustom.Triangles, repCoarse.Triangles)
	}
}

func TestBuildStagecoachDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "coach_a.glb")
	outB := filepath.Join(dir, "coach_b.glb")
	outC := filepath.Join(dir, "coach_c.glb")

	opts := DefaultMeshStagecoachOptions()
	opts.Preset = MeshStagecoachPresetGothic
	opts.BodyColor = "#141418"
	opts.TrimColor = "#b0a27c"
	opts.WoodColor = "#2a1e18"
	opts.IronColor = "#202226"
	opts.GlassColor = "#1a1016"
	opts.LightColor = "#5ce6a0"
	opts.Seed = 42

	repA, err := WriteStagecoachGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteStagecoachGLB A: %v", err)
	}
	repB, err := WriteStagecoachGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteStagecoachGLB B: %v", err)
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
	if _, err := WriteStagecoachGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteStagecoachGLB C: %v", err)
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

func TestBuildStagecoachValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshStagecoachOptions)
	}{
		{"bad preset", func(o *MeshStagecoachOptions) { o.Preset = "spaceship" }},
		{"neg length", func(o *MeshStagecoachOptions) { o.Length = -1 }},
		{"tiny length", func(o *MeshStagecoachOptions) { o.Length = 0.5 }},
		{"huge length", func(o *MeshStagecoachOptions) { o.Length = 20 }},
		{"nan length", func(o *MeshStagecoachOptions) { o.Length = math.NaN() }},
		{"tiny width", func(o *MeshStagecoachOptions) { o.Width = 0.5 }},
		{"huge width", func(o *MeshStagecoachOptions) { o.Width = 10 }},
		{"tiny height", func(o *MeshStagecoachOptions) { o.Height = 0.5 }},
		{"huge height", func(o *MeshStagecoachOptions) { o.Height = 10 }},
		{"tiny rear wheel", func(o *MeshStagecoachOptions) { o.RearWheelRadius = 0.1 }},
		{"huge rear wheel", func(o *MeshStagecoachOptions) { o.RearWheelRadius = 2.0 }},
		{"tiny front wheel", func(o *MeshStagecoachOptions) { o.FrontWheelRadius = 0.1 }},
		{"huge front wheel", func(o *MeshStagecoachOptions) { o.FrontWheelRadius = 2.0 }},
		{"low spokes", func(o *MeshStagecoachOptions) { o.Spokes = 4 }},
		{"high spokes", func(o *MeshStagecoachOptions) { o.Spokes = 30 }},
		{"low segments", func(o *MeshStagecoachOptions) { o.Segments = 6 }},
		{"high segments", func(o *MeshStagecoachOptions) { o.Segments = 64 }},
		{"bad body color", func(o *MeshStagecoachOptions) { o.BodyColor = "crimson" }},
		{"bad trim color", func(o *MeshStagecoachOptions) { o.TrimColor = "#12345" }},
		{"bad wood color", func(o *MeshStagecoachOptions) { o.WoodColor = "xyz" }},
		{"bad iron color", func(o *MeshStagecoachOptions) { o.IronColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshStagecoachOptions) { o.GlassColor = "blue" }},
		{"bad light color", func(o *MeshStagecoachOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshStagecoachOptions()
			tc.mod(&opts)
			if _, _, err := BuildStagecoach(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteStagecoachGLB("   ", DefaultMeshStagecoachOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
