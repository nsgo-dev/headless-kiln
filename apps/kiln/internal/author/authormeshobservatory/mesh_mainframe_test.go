package authormeshobservatory

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildMainframeAllPresets(t *testing.T) {
	presets := []string{"ibm360", "bunker", "vaulttec", "pdp", "cyberpunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshMainframeOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshMainframe(opts)
			if err != nil {
				t.Fatalf("BuildMeshMainframe(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=5 multi-material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.08 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.Height)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if math.Abs(spanX-opts.Width) > 0.08 {
				t.Fatalf("%s width mismatch: spanX=%v, want ~%v", preset, spanX, opts.Width)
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

func TestBuildMainframeParameterSensitivity(t *testing.T) {
	base := DefaultMeshMainframeOptions()
	base.Preset = "ibm360"
	_, repBase, err := BuildMeshMainframe(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	moreBays := base
	moreBays.Bays = 5
	_, repBays, err := BuildMeshMainframe(moreBays)
	if err != nil {
		t.Fatalf("more bays: %v", err)
	}
	if repBays.Triangles <= repBase.Triangles {
		t.Fatalf("expected more bays to add triangles: bays5=%d bays3=%d", repBays.Triangles, repBase.Triangles)
	}

	noReels := base
	noReels.Reels = 0
	_, repNoReels, err := BuildMeshMainframe(noReels)
	if err != nil {
		t.Fatalf("no reels: %v", err)
	}
	if repBase.Triangles <= repNoReels.Triangles {
		t.Fatalf("expected reels to add triangles: reels2=%d reels0=%d", repBase.Triangles, repNoReels.Triangles)
	}

	noLights := base
	noLights.Lights = 0
	_, repNoLights, err := BuildMeshMainframe(noLights)
	if err != nil {
		t.Fatalf("no lights: %v", err)
	}
	if repBase.Triangles <= repNoLights.Triangles {
		t.Fatalf("expected lights to add triangles: lights16=%d lights0=%d", repBase.Triangles, repNoLights.Triangles)
	}

	hiSegs := base
	hiSegs.Segments = 36
	_, repHiSegs, err := BuildMeshMainframe(hiSegs)
	if err != nil {
		t.Fatalf("high segments: %v", err)
	}
	if repHiSegs.Triangles <= repBase.Triangles {
		t.Fatalf("expected higher segments to add triangles: seg36=%d seg20=%d", repHiSegs.Triangles, repBase.Triangles)
	}
}

func TestBuildMainframeDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "mainframe_a.glb")
	outB := filepath.Join(dir, "mainframe_b.glb")
	outC := filepath.Join(dir, "mainframe_c.glb")

	opts := DefaultMeshMainframeOptions()
	opts.Preset = "cyberpunk"
	opts.ChassisColor = "#141824"
	opts.AccentColor = "#242c3c"
	opts.MetalColor = "#7a889c"
	opts.GlassColor = "#40b8d8"
	opts.LedAColor = "#00f0ff"
	opts.LedBColor = "#ff2080"
	opts.Seed = 42

	repA, err := WriteMeshMainframeGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshMainframeGLB A: %v", err)
	}
	repB, err := WriteMeshMainframeGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshMainframeGLB B: %v", err)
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
	if _, err := WriteMeshMainframeGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshMainframeGLB C: %v", err)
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

func TestBuildMainframeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshMainframeOptions)
	}{
		{"bad preset", func(o *MeshMainframeOptions) { o.Preset = "enigma" }},
		{"zero width", func(o *MeshMainframeOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshMainframeOptions) { o.Depth = -1 }},
		{"nan height", func(o *MeshMainframeOptions) { o.Height = math.NaN() }},
		{"inf width", func(o *MeshMainframeOptions) { o.Width = math.Inf(1) }},
		{"low bays", func(o *MeshMainframeOptions) { o.Bays = 0 }},
		{"high bays", func(o *MeshMainframeOptions) { o.Bays = 9 }},
		{"neg reels", func(o *MeshMainframeOptions) { o.Reels = -1 }},
		{"high reels", func(o *MeshMainframeOptions) { o.Reels = 9 }},
		{"neg lights", func(o *MeshMainframeOptions) { o.Lights = -1 }},
		{"high lights", func(o *MeshMainframeOptions) { o.Lights = 65 }},
		{"low segments", func(o *MeshMainframeOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshMainframeOptions) { o.Segments = 65 }},
		{"bad chassis color", func(o *MeshMainframeOptions) { o.ChassisColor = "blue" }},
		{"bad accent color", func(o *MeshMainframeOptions) { o.AccentColor = "#12345" }},
		{"bad metal color", func(o *MeshMainframeOptions) { o.MetalColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshMainframeOptions) { o.GlassColor = "nope" }},
		{"bad led-a color", func(o *MeshMainframeOptions) { o.LedAColor = "#12" }},
		{"bad led-b color", func(o *MeshMainframeOptions) { o.LedBColor = "bad" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshMainframeOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshMainframe(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshMainframeGLB("   ", DefaultMeshMainframeOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
