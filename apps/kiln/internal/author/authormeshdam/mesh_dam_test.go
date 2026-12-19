package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildDamAllPresets(t *testing.T) {
	presets := []string{"arch", "gravity", "weir", "timber", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshDamOptions()
			opts.Preset = preset
			built, rep, err := BuildDam(opts)
			if err != nil {
				t.Fatalf("BuildDam(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 4 {
				t.Fatalf("expected 4 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded near Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height*0.95 {
				t.Fatalf("%s height too small: boundsMax.Y=%v, want >= %v", preset, rep.BoundsMax[1], opts.Height*0.95)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if spanX < opts.Width*0.95 {
				t.Fatalf("%s span too narrow: spanX=%v, want >= %v", preset, spanX, opts.Width*0.95)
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
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %d position[%d] non-finite: %v", preset, pi, i, p)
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

			if preset == "scifi" {
				foamMat := built.Drawables[0].Parts[3].Material
				if foamMat.Emissive.X <= 0 && foamMat.Emissive.Y <= 0 && foamMat.Emissive.Z <= 0 {
					t.Fatalf("expected scifi preset to have emissive turbine/plasma accent, got %+v", foamMat.Emissive)
				}
			}
		})
	}
}

func TestBuildDamParameters(t *testing.T) {
	base := DefaultMeshDamOptions()
	base.Preset = "arch"
	base.Spillways = 2
	base.Segments = 12
	base.Curvature = 0.05
	_, repBase, err := BuildDam(base)
	if err != nil {
		t.Fatalf("base arch: %v", err)
	}

	moreSpill := base
	moreSpill.Spillways = 5
	_, repSpill, err := BuildDam(moreSpill)
	if err != nil {
		t.Fatalf("more spillways: %v", err)
	}
	if repSpill.Triangles <= repBase.Triangles {
		t.Fatalf("expected more spillways to yield more triangles: spill5=%d spill2=%d", repSpill.Triangles, repBase.Triangles)
	}

	moreSegs := base
	moreSegs.Segments = 36
	_, repSegs, err := BuildDam(moreSegs)
	if err != nil {
		t.Fatalf("more segments: %v", err)
	}
	if repSegs.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg36=%d seg12=%d", repSegs.Triangles, repBase.Triangles)
	}

	moreCurve := base
	moreCurve.Curvature = 0.65
	_, repCurve, err := BuildDam(moreCurve)
	if err != nil {
		t.Fatalf("more curvature: %v", err)
	}
	if repCurve.BoundsMin[2] >= repBase.BoundsMin[2] {
		t.Fatalf("expected higher curvature to bow further upstream (-Z): curve0.65=%v curve0.05=%v",
			repCurve.BoundsMin[2], repBase.BoundsMin[2])
	}
}

func TestBuildDamDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "dam_a.glb")
	outB := filepath.Join(dir, "dam_b.glb")
	outC := filepath.Join(dir, "dam_c.glb")

	opts := DefaultMeshDamOptions()
	opts.Preset = "gravity"
	opts.Spillways = 4
	opts.ConcreteColor = "#8e8c84"
	opts.SteelColor = "#3d4650"
	opts.WaterColor = "#1a5570"
	opts.FoamColor = "#e4f2f8"
	opts.Seed = 42

	repA, err := WriteDamGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteDamGLB A: %v", err)
	}
	repB, err := WriteDamGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteDamGLB B: %v", err)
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
	if _, err := WriteDamGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteDamGLB C: %v", err)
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
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildDamValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshDamOptions)
	}{
		{"bad preset", func(o *MeshDamOptions) { o.Preset = "bridge" }},
		{"zero width", func(o *MeshDamOptions) { o.Width = 0 }},
		{"neg height", func(o *MeshDamOptions) { o.Height = -5 }},
		{"nan thickness", func(o *MeshDamOptions) { o.Thickness = math.NaN() }},
		{"neg curvature", func(o *MeshDamOptions) { o.Curvature = -0.1 }},
		{"high curvature", func(o *MeshDamOptions) { o.Curvature = 1.2 }},
		{"low spillways", func(o *MeshDamOptions) { o.Spillways = 0 }},
		{"high spillways", func(o *MeshDamOptions) { o.Spillways = 13 }},
		{"low water level", func(o *MeshDamOptions) { o.WaterLevel = 0.05 }},
		{"high water level", func(o *MeshDamOptions) { o.WaterLevel = 0.99 }},
		{"low segments", func(o *MeshDamOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshDamOptions) { o.Segments = 65 }},
		{"bad concrete color", func(o *MeshDamOptions) { o.ConcreteColor = "gray" }},
		{"bad steel color", func(o *MeshDamOptions) { o.SteelColor = "#12345" }},
		{"bad water color", func(o *MeshDamOptions) { o.WaterColor = "blue" }},
		{"bad foam color", func(o *MeshDamOptions) { o.FoamColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDamOptions()
			tc.mod(&opts)
			if _, _, err := BuildDam(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteDamGLB("   ", DefaultMeshDamOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
