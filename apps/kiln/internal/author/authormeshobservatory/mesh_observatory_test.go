package authormeshobservatory

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildObservatoryAllPresets(t *testing.T) {
	presets := []string{"modern", "victorian", "radio", "arcane", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshObservatoryOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshObservatory(opts)
			if err != nil {
				t.Fatalf("BuildMeshObservatory(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 PBR submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.BaseHeight {
				t.Fatalf("%s boundsMax.Y=%v should exceed baseHeight=%v", preset, rep.BoundsMax[1], opts.BaseHeight)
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

func TestBuildObservatoryParameters(t *testing.T) {
	base := DefaultMeshObservatoryOptions()
	base.Preset = "modern"
	base.Segments = 16
	_, repBase, err := BuildMeshObservatory(base)
	if err != nil {
		t.Fatalf("base modern: %v", err)
	}

	dense := base
	dense.Segments = 36
	_, repDense, err := BuildMeshObservatory(dense)
	if err != nil {
		t.Fatalf("dense modern: %v", err)
	}
	if repDense.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to increase triangles: seg36=%d seg16=%d", repDense.Triangles, repBase.Triangles)
	}

	tall := base
	tall.BaseHeight = 9.0
	tall.DomeRadius = 5.5
	_, repTall, err := BuildMeshObservatory(tall)
	if err != nil {
		t.Fatalf("tall modern: %v", err)
	}
	if repTall.BoundsMax[1] <= repBase.BoundsMax[1]+3.0 {
		t.Fatalf("expected taller base+dome to increase maxY: tall=%v base=%v", repTall.BoundsMax[1], repBase.BoundsMax[1])
	}

	closedSlit := base
	closedSlit.SlitOpen = 0.0
	_, repClosed, err := BuildMeshObservatory(closedSlit)
	if err != nil {
		t.Fatalf("closed slit: %v", err)
	}
	if repClosed.Triangles <= repBase.Triangles {
		t.Fatalf("expected closed dome slit to have more dome triangles than open slit: closed=%d open=%d", repClosed.Triangles, repBase.Triangles)
	}
}

func TestBuildObservatoryDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "obs_a.glb")
	outB := filepath.Join(dir, "obs_b.glb")
	outC := filepath.Join(dir, "obs_c.glb")

	opts := DefaultMeshObservatoryOptions()
	opts.Preset = "arcane"
	opts.SlitOpen = 0.8
	opts.TelescopePitch = 45
	opts.DomeYaw = -30
	opts.WallColor = "#4a465c"
	opts.DomeColor = "#d4a644"
	opts.MetalColor = "#6f5830"
	opts.GlassColor = "#60d4ff"
	opts.AccentColor = "#b074ff"
	opts.Seed = 42

	repA, err := WriteMeshObservatoryGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshObservatoryGLB A: %v", err)
	}
	repB, err := WriteMeshObservatoryGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshObservatoryGLB B: %v", err)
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
	if _, err := WriteMeshObservatoryGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshObservatoryGLB C: %v", err)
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

func TestBuildObservatoryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshObservatoryOptions)
	}{
		{"bad preset", func(o *MeshObservatoryOptions) { o.Preset = "lighthouse" }},
		{"zero radius", func(o *MeshObservatoryOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshObservatoryOptions) { o.Radius = -2 }},
		{"nan radius", func(o *MeshObservatoryOptions) { o.Radius = math.NaN() }},
		{"zero baseHeight", func(o *MeshObservatoryOptions) { o.BaseHeight = 0 }},
		{"zero domeRadius", func(o *MeshObservatoryOptions) { o.DomeRadius = 0 }},
		{"slit too low", func(o *MeshObservatoryOptions) { o.SlitOpen = -0.1 }},
		{"slit too high", func(o *MeshObservatoryOptions) { o.SlitOpen = 1.1 }},
		{"pitch too low", func(o *MeshObservatoryOptions) { o.TelescopePitch = -1 }},
		{"pitch too high", func(o *MeshObservatoryOptions) { o.TelescopePitch = 86 }},
		{"yaw too low", func(o *MeshObservatoryOptions) { o.DomeYaw = -361 }},
		{"yaw too high", func(o *MeshObservatoryOptions) { o.DomeYaw = 361 }},
		{"low segments", func(o *MeshObservatoryOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshObservatoryOptions) { o.Segments = 65 }},
		{"bad wall color", func(o *MeshObservatoryOptions) { o.WallColor = "white" }},
		{"bad dome color", func(o *MeshObservatoryOptions) { o.DomeColor = "#12345" }},
		{"bad metal color", func(o *MeshObservatoryOptions) { o.MetalColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshObservatoryOptions) { o.GlassColor = "blue" }},
		{"bad accent color", func(o *MeshObservatoryOptions) { o.AccentColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshObservatoryOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshObservatory(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshObservatoryGLB("   ", DefaultMeshObservatoryOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
