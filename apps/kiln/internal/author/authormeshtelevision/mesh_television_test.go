package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildTelevisionAllPresets(t *testing.T) {
	presets := []string{"vintage", "crt80s", "oled", "spaceage", "stack"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshTelevisionOptions()
			opts.Preset = preset
			built, rep, err := BuildTelevision(opts)
			if err != nil {
				t.Fatalf("BuildTelevision(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true for %s with ScreenOn=true", preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("%s unexpected height: boundsMax=%v", preset, rep.BoundsMax)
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

func TestBuildTelevisionOptions(t *testing.T) {
	// ScreenOn=false disables emissive glow.
	offOpts := DefaultMeshTelevisionOptions()
	offOpts.Preset = "vintage"
	offOpts.ScreenOn = false
	_, repOff, err := BuildTelevision(offOpts)
	if err != nil {
		t.Fatalf("ScreenOn=false: %v", err)
	}
	if repOff.HasEmissive {
		t.Fatalf("expected HasEmissive=false when ScreenOn=false")
	}

	// Antenna=false reduces geometry.
	withAnt := DefaultMeshTelevisionOptions()
	withAnt.Preset = "vintage"
	withAnt.Antenna = true
	_, repWithAnt, err := BuildTelevision(withAnt)
	if err != nil {
		t.Fatalf("with antenna: %v", err)
	}
	noAnt := withAnt
	noAnt.Antenna = false
	_, repNoAnt, err := BuildTelevision(noAnt)
	if err != nil {
		t.Fatalf("without antenna: %v", err)
	}
	if repWithAnt.Triangles <= repNoAnt.Triangles {
		t.Fatalf("expected antenna to add triangles: with=%d without=%d", repWithAnt.Triangles, repNoAnt.Triangles)
	}

	// Legs=false reduces geometry and height on vintage console.
	noLegs := withAnt
	noLegs.Legs = false
	_, repNoLegs, err := BuildTelevision(noLegs)
	if err != nil {
		t.Fatalf("without legs: %v", err)
	}
	if repWithAnt.Triangles <= repNoLegs.Triangles {
		t.Fatalf("expected legs to add triangles: with=%d without=%d", repWithAnt.Triangles, repNoLegs.Triangles)
	}

	// Higher segments produce more triangles.
	fine := DefaultMeshTelevisionOptions()
	fine.Preset = "spaceage"
	fine.Segments = 32
	_, repFine, err := BuildTelevision(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	coarse := fine
	coarse.Segments = 8
	_, repCoarse, err := BuildTelevision(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg8=%d", repFine.Triangles, repCoarse.Triangles)
	}

	// Explicit width/height/depth overrides.
	custom := DefaultMeshTelevisionOptions()
	custom.Preset = "oled"
	custom.Width = 1.60
	custom.Height = 1.00
	custom.Depth = 0.30
	_, repCustom, err := BuildTelevision(custom)
	if err != nil {
		t.Fatalf("custom dimensions: %v", err)
	}
	spanX := repCustom.BoundsMax[0] - repCustom.BoundsMin[0]
	if math.Abs(spanX-1.60) > 0.05 {
		t.Fatalf("expected width near 1.60, got spanX=%v", spanX)
	}
}

func TestBuildTelevisionDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "tv_a.glb")
	outB := filepath.Join(dir, "tv_b.glb")
	outC := filepath.Join(dir, "tv_c.glb")

	opts := DefaultMeshTelevisionOptions()
	opts.Preset = "stack"
	opts.CabinetColor = "#404448"
	opts.BezelColor = "#1a1c20"
	opts.ChromeColor = "#b0b8c0"
	opts.ScreenColor = "#101818"
	opts.GlowColor = "#44ff88"
	opts.Seed = 42

	repA, err := WriteMeshTelevisionGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTelevisionGLB A: %v", err)
	}
	repB, err := WriteMeshTelevisionGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTelevisionGLB B: %v", err)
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
	if _, err := WriteMeshTelevisionGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshTelevisionGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load.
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

func TestBuildTelevisionValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTelevisionOptions)
	}{
		{"bad preset", func(o *MeshTelevisionOptions) { o.Preset = "projector" }},
		{"neg width", func(o *MeshTelevisionOptions) { o.Width = -1 }},
		{"tiny width", func(o *MeshTelevisionOptions) { o.Width = 0.01 }},
		{"huge width", func(o *MeshTelevisionOptions) { o.Width = 25 }},
		{"nan height", func(o *MeshTelevisionOptions) { o.Height = math.NaN() }},
		{"inf depth", func(o *MeshTelevisionOptions) { o.Depth = math.Inf(1) }},
		{"low segments", func(o *MeshTelevisionOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshTelevisionOptions) { o.Segments = 49 }},
		{"bad cabinet color", func(o *MeshTelevisionOptions) { o.CabinetColor = "walnut" }},
		{"bad bezel color", func(o *MeshTelevisionOptions) { o.BezelColor = "#123" }},
		{"bad chrome color", func(o *MeshTelevisionOptions) { o.ChromeColor = "silver" }},
		{"bad screen color", func(o *MeshTelevisionOptions) { o.ScreenColor = "#zzzzzz" }},
		{"bad glow color", func(o *MeshTelevisionOptions) { o.GlowColor = "blue" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTelevisionOptions()
			tc.mod(&opts)
			if _, _, err := BuildTelevision(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTelevisionGLB("   ", DefaultMeshTelevisionOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
