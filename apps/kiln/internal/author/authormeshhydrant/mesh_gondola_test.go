package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestBuildGondolaAllPresets(t *testing.T) {
	presets := []string{"alpine", "venetian", "tramway", "vintage", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshGondolaOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshGondola(opts)
			if err != nil {
				t.Fatalf("BuildMeshGondola(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}

			hasGlass := false
			hasEmissive := false
			hasMetal := false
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
				if part.Material.AlphaMode == render3d.AlphaBlend {
					hasGlass = true
				}
				if part.Material.Emissive != (math3d.Vec3{}) {
					hasEmissive = true
				}
				if part.Material.Metallic >= 0.8 {
					hasMetal = true
				}
			}
			if !hasGlass {
				t.Fatalf("%s missing translucent glass material", preset)
			}
			if !hasEmissive {
				t.Fatalf("%s missing emissive accent material", preset)
			}
			if !hasMetal {
				t.Fatalf("%s missing metallic hardware material", preset)
			}
		})
	}
}

func TestBuildGondolaOptionsAndDimensions(t *testing.T) {
	base := DefaultMeshGondolaOptions()
	base.Preset = "alpine"
	base.Segments = 12
	base.Seats = 4
	_, repLow, err := BuildMeshGondola(base)
	if err != nil {
		t.Fatalf("low alpine: %v", err)
	}

	high := base
	high.Segments = 32
	high.Seats = 12
	high.HangerHeight = 2.2
	high.CableLength = 9.0
	_, repHigh, err := BuildMeshGondola(high)
	if err != nil {
		t.Fatalf("high alpine: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more segments/seats to yield more triangles: high=%d low=%d", repHigh.Triangles, repLow.Triangles)
	}
	if repHigh.BoundsMax[1] <= repLow.BoundsMax[1] {
		t.Fatalf("expected taller hanger to increase max Y: high=%v low=%v", repHigh.BoundsMax[1], repLow.BoundsMax[1])
	}
	if repHigh.BoundsMax[0]-repHigh.BoundsMin[0] < 8.9 {
		t.Fatalf("expected cableLength=9.0 to span ~9m along X, got [%v, %v]", repHigh.BoundsMin[0], repHigh.BoundsMax[0])
	}
}

func TestBuildGondolaDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "gondola_a.glb")
	outB := filepath.Join(dir, "gondola_b.glb")
	outC := filepath.Join(dir, "gondola_c.glb")

	opts := DefaultMeshGondolaOptions()
	opts.Preset = "venetian"
	opts.BodyColor = "#111216"
	opts.TrimColor = "#a81822"
	opts.MetalColor = "#d8e0e8"
	opts.AccentColor = "#ffca60"
	opts.Seed = 42

	repA, err := WriteMeshGondolaGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshGondolaGLB A: %v", err)
	}
	repB, err := WriteMeshGondolaGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshGondolaGLB B: %v", err)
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
	if _, err := WriteMeshGondolaGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshGondolaGLB C: %v", err)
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
	if len(g.Materials) < 5 {
		t.Fatalf("expected >=5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildGondolaValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshGondolaOptions)
	}{
		{"bad preset", func(o *MeshGondolaOptions) { o.Preset = "zeppelin" }},
		{"neg length", func(o *MeshGondolaOptions) { o.Length = -1 }},
		{"nan width", func(o *MeshGondolaOptions) { o.Width = math.NaN() }},
		{"inf height", func(o *MeshGondolaOptions) { o.Height = math.Inf(1) }},
		{"neg hanger", func(o *MeshGondolaOptions) { o.HangerHeight = -0.2 }},
		{"neg cable", func(o *MeshGondolaOptions) { o.CableLength = -1 }},
		{"low seats", func(o *MeshGondolaOptions) { o.Seats = 1 }},
		{"high seats", func(o *MeshGondolaOptions) { o.Seats = 33 }},
		{"low segments", func(o *MeshGondolaOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshGondolaOptions) { o.Segments = 65 }},
		{"bad body color", func(o *MeshGondolaOptions) { o.BodyColor = "red" }},
		{"bad trim color", func(o *MeshGondolaOptions) { o.TrimColor = "#12345" }},
		{"bad glass color", func(o *MeshGondolaOptions) { o.GlassColor = "zzzzzz" }},
		{"bad metal color", func(o *MeshGondolaOptions) { o.MetalColor = "#1234567" }},
		{"bad accent color", func(o *MeshGondolaOptions) { o.AccentColor = "cyan" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGondolaOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshGondola(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshGondolaGLB("   ", DefaultMeshGondolaOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
