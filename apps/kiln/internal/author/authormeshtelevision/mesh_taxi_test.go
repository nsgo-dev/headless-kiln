package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildTaxiAllPresets(t *testing.T) {
	presets := []string{"nyc", "london", "tokyo", "tuktuk", "hovercab"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshTaxiOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshTaxi(opts)
			if err != nil {
				t.Fatalf("BuildMeshTaxi(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if len(built.Drawables) != 1 || rep.Submeshes < 6 {
				t.Fatalf("expected >= 6 multi-material submeshes for %s, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.8*rep.Height || rep.BoundsMax[1] > 1.35*rep.Height {
				t.Fatalf("%s height out of expected range: boundsMax.Y=%v, height=%v", preset, rep.BoundsMax[1], rep.Height)
			}

			hasEmissive := false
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
				if part.Material.Emissive != (math3d.Vec3{}) {
					hasEmissive = true
				}
			}
			if !hasEmissive {
				t.Fatalf("%s expected at least one emissive material for taxi lights/sign", preset)
			}
		})
	}
}

func TestBuildTaxiOptionsAndToggles(t *testing.T) {
	base := DefaultMeshTaxiOptions()
	base.Preset = "nyc"
	_, repBase, err := BuildMeshTaxi(base)
	if err != nil {
		t.Fatalf("base nyc: %v", err)
	}

	noSign := base
	noSign.RoofSign = false
	_, repNoSign, err := BuildMeshTaxi(noSign)
	if err != nil {
		t.Fatalf("no roof sign: %v", err)
	}
	if repBase.Triangles <= repNoSign.Triangles {
		t.Fatalf("expected roofSign=true to add triangles: with=%d without=%d", repBase.Triangles, repNoSign.Triangles)
	}

	noCheck := base
	noCheck.Checkered = false
	_, repNoCheck, err := BuildMeshTaxi(noCheck)
	if err != nil {
		t.Fatalf("no checkered: %v", err)
	}
	if repBase.Triangles <= repNoCheck.Triangles {
		t.Fatalf("expected checkered=true to add triangles: with=%d without=%d", repBase.Triangles, repNoCheck.Triangles)
	}

	fine := base
	fine.Segments = 32
	_, repFine, err := BuildMeshTaxi(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	coarse := base
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshTaxi(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}

	custom := DefaultMeshTaxiOptions()
	custom.Preset = "tokyo"
	custom.Length = 5.10
	custom.Width = 1.92
	custom.Height = 1.65
	custom.WheelRadius = 0.35
	_, repCustom, err := BuildMeshTaxi(custom)
	if err != nil {
		t.Fatalf("custom dimensions: %v", err)
	}
	if repCustom.Length != 5.10 || repCustom.Width != 1.92 || repCustom.Height != 1.65 || repCustom.WheelRadius != 0.35 {
		t.Fatalf("unexpected custom report dims: %+v", repCustom)
	}
}

func TestBuildTaxiDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "taxi_a.glb")
	outB := filepath.Join(dir, "taxi_b.glb")
	outC := filepath.Join(dir, "taxi_c.glb")

	opts := DefaultMeshTaxiOptions()
	opts.Preset = "hovercab"
	opts.PaintColor = "#ffcc00"
	opts.TrimColor = "#141820"
	opts.ChromeColor = "#c0ccd8"
	opts.TireColor = "#1f242c"
	opts.LightColor = "#00f0ff"
	opts.Seed = 42

	repA, err := WriteMeshTaxiGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTaxiGLB A: %v", err)
	}
	repB, err := WriteMeshTaxiGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTaxiGLB B: %v", err)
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
	if _, err := WriteMeshTaxiGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshTaxiGLB C: %v", err)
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
	if len(g.Materials) != repA.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", repA.Submeshes, len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildTaxiValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTaxiOptions)
	}{
		{"bad preset", func(o *MeshTaxiOptions) { o.Preset = "rickshaw" }},
		{"neg length", func(o *MeshTaxiOptions) { o.Length = -4.0 }},
		{"nan length", func(o *MeshTaxiOptions) { o.Length = math.NaN() }},
		{"neg width", func(o *MeshTaxiOptions) { o.Width = -1.5 }},
		{"inf height", func(o *MeshTaxiOptions) { o.Height = math.Inf(1) }},
		{"neg wheel radius", func(o *MeshTaxiOptions) { o.WheelRadius = -0.2 }},
		{"huge wheel radius", func(o *MeshTaxiOptions) { o.WheelRadius = 2.0 }},
		{"low segments", func(o *MeshTaxiOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshTaxiOptions) { o.Segments = 49 }},
		{"bad paint color", func(o *MeshTaxiOptions) { o.PaintColor = "yellow" }},
		{"bad trim color", func(o *MeshTaxiOptions) { o.TrimColor = "#12345" }},
		{"bad chrome color", func(o *MeshTaxiOptions) { o.ChromeColor = "zzz" }},
		{"bad tire color", func(o *MeshTaxiOptions) { o.TireColor = "#12345g" }},
		{"bad light color", func(o *MeshTaxiOptions) { o.LightColor = "#" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTaxiOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshTaxi(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTaxiGLB("   ", DefaultMeshTaxiOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
