package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildConsoleAllPresets(t *testing.T) {
	presets := []string{"bridge", "nuclear", "studio", "radar", "retro"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshConsoleOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshConsole(opts)
			if err != nil {
				t.Fatalf("BuildMeshConsole(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 PBR submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-3 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], opts.Height)
			}

			emissiveCount := 0
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Emissive != (math3d.Vec3{}) {
					emissiveCount++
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
			if emissiveCount < 3 {
				t.Fatalf("%s expected at least 3 emissive materials (screen, ledA, ledB), got %d", preset, emissiveCount)
			}
		})
	}
}

func TestBuildConsoleParameters(t *testing.T) {
	base := DefaultMeshConsoleOptions()
	base.Preset = "studio"
	base.Screens = 2
	base.Buttons = 16
	base.Faders = 8
	base.Segments = 12
	_, repBase, err := BuildMeshConsole(base)
	if err != nil {
		t.Fatalf("base studio: %v", err)
	}

	more := base
	more.Screens = 4
	more.Buttons = 48
	more.Faders = 16
	more.Segments = 28
	more.Width = 2.40
	more.Depth = 1.10
	more.Height = 1.35
	_, repMore, err := BuildMeshConsole(more)
	if err != nil {
		t.Fatalf("expanded studio: %v", err)
	}
	if repMore.Triangles <= repBase.Triangles || repMore.Vertices <= repBase.Vertices {
		t.Fatalf("expected more controls/segments to increase geometry: base=(%d,%d) more=(%d,%d)",
			repBase.Vertices, repBase.Triangles, repMore.Vertices, repMore.Triangles)
	}
	if math.Abs(repMore.BoundsMax[1]-1.35) > 1e-3 {
		t.Fatalf("expanded height mismatch: boundsMax=%v", repMore.BoundsMax)
	}
	widthSpan := repMore.BoundsMax[0] - repMore.BoundsMin[0]
	if math.Abs(widthSpan-2.40) > 0.12 {
		t.Fatalf("expanded width span mismatch: got %.3f, want ~2.40", widthSpan)
	}

	// Zero screens/buttons/faders should still produce valid chassis + trim geometry.
	minimal := DefaultMeshConsoleOptions()
	minimal.Preset = "bridge"
	minimal.Screens = 0
	minimal.Buttons = 0
	minimal.Faders = 0
	_, repMin, err := BuildMeshConsole(minimal)
	if err != nil {
		t.Fatalf("minimal bridge: %v", err)
	}
	if repMin.Vertices <= 0 || repMin.Triangles <= 0 {
		t.Fatalf("minimal bridge produced empty geometry: %+v", repMin)
	}
}

func TestBuildConsoleDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "console_a.glb")
	outB := filepath.Join(dir, "console_b.glb")
	outC := filepath.Join(dir, "console_c.glb")

	opts := DefaultMeshConsoleOptions()
	opts.Preset = "nuclear"
	opts.ChassisColor = "#3c4640"
	opts.TrimColor = "#c0c5cc"
	opts.ScreenColor = "#b8f299"
	opts.LedAColor = "#f02424"
	opts.LedBColor = "#f5a623"
	opts.Seed = 42

	repA, err := WriteMeshConsoleGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshConsoleGLB A: %v", err)
	}
	repB, err := WriteMeshConsoleGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshConsoleGLB B: %v", err)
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
	if _, err := WriteMeshConsoleGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshConsoleGLB C: %v", err)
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

func TestBuildConsoleValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshConsoleOptions)
	}{
		{"bad preset", func(o *MeshConsoleOptions) { o.Preset = "arcade" }},
		{"zero width", func(o *MeshConsoleOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshConsoleOptions) { o.Depth = -0.5 }},
		{"nan height", func(o *MeshConsoleOptions) { o.Height = math.NaN() }},
		{"inf width", func(o *MeshConsoleOptions) { o.Width = math.Inf(1) }},
		{"neg screens", func(o *MeshConsoleOptions) { o.Screens = -1 }},
		{"high screens", func(o *MeshConsoleOptions) { o.Screens = 7 }},
		{"neg buttons", func(o *MeshConsoleOptions) { o.Buttons = -1 }},
		{"high buttons", func(o *MeshConsoleOptions) { o.Buttons = 97 }},
		{"neg faders", func(o *MeshConsoleOptions) { o.Faders = -1 }},
		{"high faders", func(o *MeshConsoleOptions) { o.Faders = 33 }},
		{"low segments", func(o *MeshConsoleOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshConsoleOptions) { o.Segments = 65 }},
		{"bad chassis color", func(o *MeshConsoleOptions) { o.ChassisColor = "gray" }},
		{"bad trim color", func(o *MeshConsoleOptions) { o.TrimColor = "#12345" }},
		{"bad screen color", func(o *MeshConsoleOptions) { o.ScreenColor = "#zzzzzz" }},
		{"bad led-a color", func(o *MeshConsoleOptions) { o.LedAColor = "red" }},
		{"bad led-b color", func(o *MeshConsoleOptions) { o.LedBColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshConsoleOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshConsole(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshConsoleGLB("   ", DefaultMeshConsoleOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
