package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildHarvesterAllPresets(t *testing.T) {
	presets := []string{"combine", "corn", "forestry", "spice", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshHarvesterOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshHarvester(opts)
			if err != nil {
				t.Fatalf("BuildMeshHarvester(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5*opts.Height {
				t.Fatalf("%s unexpectedly short: boundsMax.Y=%v, height=%v", preset, rep.BoundsMax[1], opts.Height)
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

func TestBuildHarvesterParametersAndGeometryResponse(t *testing.T) {
	wide := DefaultMeshHarvesterOptions()
	wide.Preset = "combine"
	wide.HeaderWidth = 10.5
	wide.Segments = 28
	_, repWide, err := BuildMeshHarvester(wide)
	if err != nil {
		t.Fatalf("wide combine: %v", err)
	}

	narrow := wide
	narrow.HeaderWidth = 5.0
	narrow.Segments = 10
	_, repNarrow, err := BuildMeshHarvester(narrow)
	if err != nil {
		t.Fatalf("narrow combine: %v", err)
	}

	wideSpanX := repWide.BoundsMax[0] - repWide.BoundsMin[0]
	narrowSpanX := repNarrow.BoundsMax[0] - repNarrow.BoundsMin[0]
	if wideSpanX <= narrowSpanX+3.0 {
		t.Fatalf("expected wider headerWidth to widen X bounds: wide=%.3f narrow=%.3f", wideSpanX, narrowSpanX)
	}
	if repWide.Triangles <= repNarrow.Triangles {
		t.Fatalf("expected more segments and wider header to yield more triangles: wide=%d narrow=%d",
			repWide.Triangles, repNarrow.Triangles)
	}

	// Verify augerAngle and reelAngle change geometry bounds/bytes.
	a0 := DefaultMeshHarvesterOptions()
	a0.Preset = "combine"
	a0.AugerAngle = 0
	a0.ReelAngle = 0
	_, repA0, err := BuildMeshHarvester(a0)
	if err != nil {
		t.Fatalf("auger 0: %v", err)
	}
	a90 := a0
	a90.AugerAngle = 90
	a90.ReelAngle = 45
	_, repA90, err := BuildMeshHarvester(a90)
	if err != nil {
		t.Fatalf("auger 90: %v", err)
	}
	if repA90.BoundsMin[0] >= repA0.BoundsMin[0]-0.5 {
		t.Fatalf("expected augerAngle=90 to swing unloading chute further -X: a0=%v a90=%v",
			repA0.BoundsMin, repA90.BoundsMin)
	}
}

func TestBuildHarvesterDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "harvester_a.glb")
	outB := filepath.Join(dir, "harvester_b.glb")
	outC := filepath.Join(dir, "harvester_c.glb")

	opts := DefaultMeshHarvesterOptions()
	opts.Preset = "scifi"
	opts.PaintColor = "#2f4052"
	opts.HeaderColor = "#e0701e"
	opts.SteelColor = "#9aa6b2"
	opts.TireColor = "#1a1e24"
	opts.GlassColor = "#0e2838"
	opts.LightColor = "#33e0ff"
	opts.Seed = 42

	repA, err := WriteMeshHarvesterGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshHarvesterGLB A: %v", err)
	}
	repB, err := WriteMeshHarvesterGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshHarvesterGLB B: %v", err)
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
	optsDiff.Seed = 105
	if _, err := WriteMeshHarvesterGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshHarvesterGLB C: %v", err)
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

func TestBuildHarvesterValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshHarvesterOptions)
	}{
		{"bad preset", func(o *MeshHarvesterOptions) { o.Preset = "tractor" }},
		{"zero length", func(o *MeshHarvesterOptions) { o.Length = 0 }},
		{"neg length", func(o *MeshHarvesterOptions) { o.Length = -2 }},
		{"nan length", func(o *MeshHarvesterOptions) { o.Length = math.NaN() }},
		{"zero width", func(o *MeshHarvesterOptions) { o.Width = 0 }},
		{"zero height", func(o *MeshHarvesterOptions) { o.Height = 0 }},
		{"zero headerWidth", func(o *MeshHarvesterOptions) { o.HeaderWidth = 0 }},
		{"inf augerAngle", func(o *MeshHarvesterOptions) { o.AugerAngle = math.Inf(1) }},
		{"nan reelAngle", func(o *MeshHarvesterOptions) { o.ReelAngle = math.NaN() }},
		{"low segments", func(o *MeshHarvesterOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshHarvesterOptions) { o.Segments = 65 }},
		{"bad paint color", func(o *MeshHarvesterOptions) { o.PaintColor = "green" }},
		{"bad header color", func(o *MeshHarvesterOptions) { o.HeaderColor = "#12345" }},
		{"bad steel color", func(o *MeshHarvesterOptions) { o.SteelColor = "#zzzzzz" }},
		{"bad tire color", func(o *MeshHarvesterOptions) { o.TireColor = "#12" }},
		{"bad glass color", func(o *MeshHarvesterOptions) { o.GlassColor = "nope" }},
		{"bad light color", func(o *MeshHarvesterOptions) { o.LightColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshHarvesterOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshHarvester(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshHarvesterGLB("   ", DefaultMeshHarvesterOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
