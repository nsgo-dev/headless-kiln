package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildSatelliteAllPresets(t *testing.T) {
	presets := []string{"comms", "telescope", "cubesat", "relay", "weather"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshSatelliteOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshSatellite(opts)
			if err != nil {
				t.Fatalf("BuildMeshSatellite(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d (%s) is empty", preset, pi, part.Material.Name)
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
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %d pos[%d] non-finite: %v", preset, pi, i, p)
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
					hasEmissive = true
				}
			}
			if !hasEmissive {
				t.Fatalf("%s expected at least one emissive material", preset)
			}
		})
	}
}

func TestBuildSatelliteParameters(t *testing.T) {
	base := DefaultMeshSatelliteOptions()
	base.Preset = "comms"
	base.WingSpan = 5.0
	base.Segments = 12
	_, repBase, err := BuildMeshSatellite(base)
	if err != nil {
		t.Fatalf("base comms: %v", err)
	}

	wide := base
	wide.WingSpan = 9.0
	wide.Segments = 32
	wide.DeployAngle = 35.0
	_, repWide, err := BuildMeshSatellite(wide)
	if err != nil {
		t.Fatalf("wide comms: %v", err)
	}

	if repWide.BoundsMax[0]-repWide.BoundsMin[0] <= repBase.BoundsMax[0]-repBase.BoundsMin[0] {
		t.Fatalf("expected wider wing-span to enlarge X bounds: wide=[%v,%v] base=[%v,%v]",
			repWide.BoundsMin[0], repWide.BoundsMax[0], repBase.BoundsMin[0], repBase.BoundsMax[0])
	}
	if repWide.Triangles <= repBase.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: seg32=%d seg12=%d",
			repWide.Triangles, repBase.Triangles)
	}
}

func TestBuildSatelliteDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "sat_a.glb")
	outB := filepath.Join(dir, "sat_b.glb")
	outC := filepath.Join(dir, "sat_c.glb")

	opts := DefaultMeshSatelliteOptions()
	opts.Preset = "relay"
	opts.FoilColor = "#e0b040"
	opts.MetalColor = "#c4ccd4"
	opts.SolarColor = "#122448"
	opts.AccentColor = "#38f0ff"
	opts.DeployAngle = 25.0
	opts.Roughness = 0.30
	opts.Metallic = 0.85
	opts.Seed = 42

	repA, err := WriteMeshSatelliteGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSatelliteGLB A: %v", err)
	}
	repB, err := WriteMeshSatelliteGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSatelliteGLB B: %v", err)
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
	if _, err := WriteMeshSatelliteGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSatelliteGLB C: %v", err)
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

func TestBuildSatelliteValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshSatelliteOptions)
	}{
		{"bad preset", func(o *MeshSatelliteOptions) { o.Preset = "station" }},
		{"zero body radius", func(o *MeshSatelliteOptions) { o.BodyRadius = 0 }},
		{"neg body length", func(o *MeshSatelliteOptions) { o.BodyLength = -1 }},
		{"nan wing span", func(o *MeshSatelliteOptions) { o.WingSpan = math.NaN() }},
		{"inf dish radius", func(o *MeshSatelliteOptions) { o.DishRadius = math.Inf(1) }},
		{"low segments", func(o *MeshSatelliteOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshSatelliteOptions) { o.Segments = 65 }},
		{"deploy angle low", func(o *MeshSatelliteOptions) { o.DeployAngle = -95 }},
		{"deploy angle high", func(o *MeshSatelliteOptions) { o.DeployAngle = 95 }},
		{"roughness low", func(o *MeshSatelliteOptions) { o.Roughness = 0.01 }},
		{"roughness high", func(o *MeshSatelliteOptions) { o.Roughness = 1.2 }},
		{"metallic low", func(o *MeshSatelliteOptions) { o.Metallic = -0.1 }},
		{"metallic high", func(o *MeshSatelliteOptions) { o.Metallic = 1.1 }},
		{"bad foil color", func(o *MeshSatelliteOptions) { o.FoilColor = "gold" }},
		{"bad metal color", func(o *MeshSatelliteOptions) { o.MetalColor = "#12345" }},
		{"bad solar color", func(o *MeshSatelliteOptions) { o.SolarColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshSatelliteOptions) { o.AccentColor = "cyan" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSatelliteOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshSatellite(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSatelliteGLB("   ", DefaultMeshSatelliteOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
