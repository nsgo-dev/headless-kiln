package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildSnowplowAllPresets(t *testing.T) {
	presets := []string{"highway", "snowcat", "blower", "pickup", "arctic"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshSnowplowOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshSnowplow(opts)
			if err != nil {
				t.Fatalf("BuildMeshSnowplow(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}

			foundEmissive := false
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
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					foundEmissive = true
				}
			}
			if !foundEmissive {
				t.Fatalf("%s expected emissive light material", preset)
			}
		})
	}
}

func TestBuildSnowplowParameters(t *testing.T) {
	base := DefaultMeshSnowplowOptions()
	base.Preset = "highway"
	base.Segments = 12
	_, repBase, err := BuildMeshSnowplow(base)
	if err != nil {
		t.Fatalf("base highway: %v", err)
	}

	detailed := base
	detailed.Segments = 32
	detailed.Length = 10.0
	detailed.Width = 3.2
	detailed.Height = 4.0
	detailed.BladeWidth = 4.6
	detailed.BladeAngle = -25.0
	detailed.BladeLift = 0.55
	_, repDetailed, err := BuildMeshSnowplow(detailed)
	if err != nil {
		t.Fatalf("detailed highway: %v", err)
	}
	if repDetailed.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg12=%d",
			repDetailed.Triangles, repBase.Triangles)
	}
	if repDetailed.BoundsMax[1] <= repBase.BoundsMax[1] {
		t.Fatalf("expected taller height to increase boundsMax.Y: detailed=%v base=%v",
			repDetailed.BoundsMax[1], repBase.BoundsMax[1])
	}
	if math.Abs(repDetailed.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled highway not grounded at Y=0: boundsMin=%v", repDetailed.BoundsMin)
	}
}

func TestBuildSnowplowDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "snowplow_a.glb")
	outB := filepath.Join(dir, "snowplow_b.glb")
	outC := filepath.Join(dir, "snowplow_c.glb")

	opts := DefaultMeshSnowplowOptions()
	opts.Preset = "arctic"
	opts.PaintColor = "#cc2211"
	opts.BladeColor = "#ffaa00"
	opts.SteelColor = "#55606e"
	opts.TireColor = "#1a1a1a"
	opts.GlassColor = "#102030"
	opts.LightColor = "#ff8800"
	opts.Seed = 42

	repA, err := WriteMeshSnowplowGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSnowplowGLB A: %v", err)
	}
	repB, err := WriteMeshSnowplowGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSnowplowGLB B: %v", err)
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

	// Different seed produces distinct deterministic geometry.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshSnowplowGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSnowplowGLB C: %v", err)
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

func TestBuildSnowplowValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshSnowplowOptions)
	}{
		{"bad preset", func(o *MeshSnowplowOptions) { o.Preset = "zamboni" }},
		{"neg length", func(o *MeshSnowplowOptions) { o.Length = -1 }},
		{"nan width", func(o *MeshSnowplowOptions) { o.Width = math.NaN() }},
		{"inf height", func(o *MeshSnowplowOptions) { o.Height = math.Inf(1) }},
		{"neg blade width", func(o *MeshSnowplowOptions) { o.BladeWidth = -0.5 }},
		{"blade angle low", func(o *MeshSnowplowOptions) { o.BladeAngle = -50 }},
		{"blade angle high", func(o *MeshSnowplowOptions) { o.BladeAngle = 50 }},
		{"blade lift neg", func(o *MeshSnowplowOptions) { o.BladeLift = -0.1 }},
		{"blade lift high", func(o *MeshSnowplowOptions) { o.BladeLift = 2.0 }},
		{"low segments", func(o *MeshSnowplowOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshSnowplowOptions) { o.Segments = 49 }},
		{"bad paint color", func(o *MeshSnowplowOptions) { o.PaintColor = "orange" }},
		{"bad blade color", func(o *MeshSnowplowOptions) { o.BladeColor = "#12345" }},
		{"bad steel color", func(o *MeshSnowplowOptions) { o.SteelColor = "#zzzzzz" }},
		{"bad tire color", func(o *MeshSnowplowOptions) { o.TireColor = "black" }},
		{"bad glass color", func(o *MeshSnowplowOptions) { o.GlassColor = "#12" }},
		{"bad light color", func(o *MeshSnowplowOptions) { o.LightColor = "amber" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSnowplowOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshSnowplow(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSnowplowGLB("   ", DefaultMeshSnowplowOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
