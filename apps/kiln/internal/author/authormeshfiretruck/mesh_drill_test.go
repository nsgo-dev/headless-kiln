package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildDrillAllPresets(t *testing.T) {
	presets := []string{"tbm", "mole", "press", "handheld", "steampunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshDrillOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshDrill(opts)
			if err != nil {
				t.Fatalf("BuildMeshDrill(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected emissive light material for %s", preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0 {
				t.Fatalf("%s invalid height bounds: boundsMax=%v", preset, rep.BoundsMax)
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

func TestBuildDrillParameterScaling(t *testing.T) {
	base := DefaultMeshDrillOptions()
	base.Preset = "mole"
	base.Segments = 12
	base.Flutes = 3
	_, repBase, err := BuildMeshDrill(base)
	if err != nil {
		t.Fatalf("base mole: %v", err)
	}

	hiRes := base
	hiRes.Segments = 36
	hiRes.Flutes = 6
	hiRes.BitTwist = 4.5
	hiRes.Radius = 2.2
	hiRes.Length = 8.5
	_, repHi, err := BuildMeshDrill(hiRes)
	if err != nil {
		t.Fatalf("hiRes mole: %v", err)
	}
	if repHi.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments/flutes to increase triangles: hi=%d base=%d", repHi.Triangles, repBase.Triangles)
	}
	if (repHi.BoundsMax[2] - repHi.BoundsMin[2]) <= (repBase.BoundsMax[2] - repBase.BoundsMin[2]) {
		t.Fatalf("expected larger length to increase Z span: hi=%v..%v base=%v..%v",
			repHi.BoundsMin[2], repHi.BoundsMax[2], repBase.BoundsMin[2], repBase.BoundsMax[2])
	}
}

func TestBuildDrillDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "drill_a.glb")
	outB := filepath.Join(dir, "drill_b.glb")
	outC := filepath.Join(dir, "drill_c.glb")

	opts := DefaultMeshDrillOptions()
	opts.Preset = "steampunk"
	opts.PaintColor = "#342d2a"
	opts.SteelColor = "#cfd6de"
	opts.BrassColor = "#d49a3a"
	opts.RubberColor = "#1a1a1d"
	opts.LightColor = "#ff7820"
	opts.Seed = 42

	repA, err := WriteMeshDrillGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshDrillGLB A: %v", err)
	}
	repB, err := WriteMeshDrillGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshDrillGLB B: %v", err)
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
	if _, err := WriteMeshDrillGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshDrillGLB C: %v", err)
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

func TestBuildDrillValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshDrillOptions)
	}{
		{"bad preset", func(o *MeshDrillOptions) { o.Preset = "jackhammer" }},
		{"neg radius", func(o *MeshDrillOptions) { o.Radius = -1 }},
		{"nan radius", func(o *MeshDrillOptions) { o.Radius = math.NaN() }},
		{"neg length", func(o *MeshDrillOptions) { o.Length = -2 }},
		{"inf length", func(o *MeshDrillOptions) { o.Length = math.Inf(1) }},
		{"neg height", func(o *MeshDrillOptions) { o.Height = -0.5 }},
		{"low flutes", func(o *MeshDrillOptions) { o.Flutes = 1 }},
		{"high flutes", func(o *MeshDrillOptions) { o.Flutes = 13 }},
		{"low bitTwist", func(o *MeshDrillOptions) { o.BitTwist = 0.2 }},
		{"high bitTwist", func(o *MeshDrillOptions) { o.BitTwist = 9.0 }},
		{"low segments", func(o *MeshDrillOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshDrillOptions) { o.Segments = 65 }},
		{"bad paint color", func(o *MeshDrillOptions) { o.PaintColor = "yellow" }},
		{"bad steel color", func(o *MeshDrillOptions) { o.SteelColor = "#12345" }},
		{"bad brass color", func(o *MeshDrillOptions) { o.BrassColor = "xyz" }},
		{"bad rubber color", func(o *MeshDrillOptions) { o.RubberColor = "#gg0000" }},
		{"bad light color", func(o *MeshDrillOptions) { o.LightColor = "#fff" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDrillOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshDrill(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshDrillGLB("   ", DefaultMeshDrillOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
