package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildBowlingAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		minSubmeshes int
		wantEmissive bool
	}{
		{"lane", 6, true},
		{"cosmic", 6, true},
		{"pinset", 5, false},
		{"ballrack", 5, true},
		{"skittles", 5, false},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBowlingOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshBowling(opts)
			if err != nil {
				t.Fatalf("BuildMeshBowling(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes < tc.minSubmeshes || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s expected >=%d submeshes, got %d", tc.name, tc.minSubmeshes, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s empty geometry: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("%s invalid height bounds: min=%v max=%v", tc.name, rep.BoundsMin, rep.BoundsMax)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid index count %d", tc.name, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.name, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", tc.name, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", tc.name, pi, i, uv)
					}
				}
				em := part.Material.Emissive
				if em.X > 0 || em.Y > 0 || em.Z > 0 {
					hasEmissive = true
				}
			}
			if hasEmissive != tc.wantEmissive {
				t.Fatalf("%s hasEmissive=%v, want %v", tc.name, hasEmissive, tc.wantEmissive)
			}
		})
	}
}

func TestBuildBowlingOptionsVariation(t *testing.T) {
	base := DefaultMeshBowlingOptions()
	base.Preset = "lane"
	_, repBase, err := BuildMeshBowling(base)
	if err != nil {
		t.Fatalf("base lane: %v", err)
	}

	noPins := base
	noPins.Pins = 0
	_, repNoPins, err := BuildMeshBowling(noPins)
	if err != nil {
		t.Fatalf("no pins: %v", err)
	}
	if repBase.Triangles <= repNoPins.Triangles {
		t.Fatalf("expected pins to add triangles: with=%d without=%d", repBase.Triangles, repNoPins.Triangles)
	}

	noBalls := base
	noBalls.Balls = 0
	_, repNoBalls, err := BuildMeshBowling(noBalls)
	if err != nil {
		t.Fatalf("no balls: %v", err)
	}
	if repBase.Triangles <= repNoBalls.Triangles {
		t.Fatalf("expected balls to add triangles: with=%d without=%d", repBase.Triangles, repNoBalls.Triangles)
	}

	noGutters := base
	noGutters.Gutters = false
	_, repNoGutters, err := BuildMeshBowling(noGutters)
	if err != nil {
		t.Fatalf("no gutters: %v", err)
	}
	if repBase.Triangles == repNoGutters.Triangles {
		t.Fatalf("expected gutters toggle to alter geometry: both=%d", repBase.Triangles)
	}

	highSeg := base
	highSeg.Segments = 32
	_, repHigh, err := BuildMeshBowling(highSeg)
	if err != nil {
		t.Fatalf("high segments: %v", err)
	}
	lowSeg := base
	lowSeg.Segments = 8
	_, repLow, err := BuildMeshBowling(lowSeg)
	if err != nil {
		t.Fatalf("low segments: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: seg32=%d seg8=%d", repHigh.Triangles, repLow.Triangles)
	}

	longer := base
	longer.Length = 18.3
	longer.Width = 2.0
	_, repLong, err := BuildMeshBowling(longer)
	if err != nil {
		t.Fatalf("longer lane: %v", err)
	}
	spanZBase := repBase.BoundsMax[2] - repBase.BoundsMin[2]
	spanZLong := repLong.BoundsMax[2] - repLong.BoundsMin[2]
	if spanZLong <= spanZBase+3.0 {
		t.Fatalf("expected longer length to increase Z span: base=%v long=%v", spanZBase, spanZLong)
	}
}

func TestBuildBowlingDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "cosmic_a.glb")
	outB := filepath.Join(dir, "cosmic_b.glb")
	outC := filepath.Join(dir, "cosmic_c.glb")

	opts := DefaultMeshBowlingOptions()
	opts.Preset = "cosmic"
	opts.WoodColor = "#2c2440"
	opts.GutterColor = "#14141c"
	opts.PinColor = "#f6f8ff"
	opts.StripeColor = "#ff22aa"
	opts.BallColor = "#0088ff"
	opts.NeonColor = "#00ffdd"
	opts.Seed = 42

	repA, err := WriteMeshBowlingGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBowlingGLB A: %v", err)
	}
	repB, err := WriteMeshBowlingGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBowlingGLB B: %v", err)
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
	if _, err := WriteMeshBowlingGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshBowlingGLB C: %v", err)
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

func TestBuildBowlingValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBowlingOptions)
	}{
		{"bad preset", func(o *MeshBowlingOptions) { o.Preset = "curling" }},
		{"zero length", func(o *MeshBowlingOptions) { o.Length = 0 }},
		{"neg length", func(o *MeshBowlingOptions) { o.Length = -2 }},
		{"nan length", func(o *MeshBowlingOptions) { o.Length = math.NaN() }},
		{"inf length", func(o *MeshBowlingOptions) { o.Length = math.Inf(1) }},
		{"zero width", func(o *MeshBowlingOptions) { o.Width = 0 }},
		{"neg width", func(o *MeshBowlingOptions) { o.Width = -1 }},
		{"neg pins", func(o *MeshBowlingOptions) { o.Pins = -1 }},
		{"too many pins", func(o *MeshBowlingOptions) { o.Pins = 11 }},
		{"neg balls", func(o *MeshBowlingOptions) { o.Balls = -1 }},
		{"too many balls", func(o *MeshBowlingOptions) { o.Balls = 13 }},
		{"low segments", func(o *MeshBowlingOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshBowlingOptions) { o.Segments = 65 }},
		{"bad wood color", func(o *MeshBowlingOptions) { o.WoodColor = "maple" }},
		{"bad gutter color", func(o *MeshBowlingOptions) { o.GutterColor = "#12345" }},
		{"bad pin color", func(o *MeshBowlingOptions) { o.PinColor = "#gggggg" }},
		{"bad stripe color", func(o *MeshBowlingOptions) { o.StripeColor = "red" }},
		{"bad ball color", func(o *MeshBowlingOptions) { o.BallColor = "#123" }},
		{"bad neon color", func(o *MeshBowlingOptions) { o.NeonColor = "cyan" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBowlingOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBowling(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBowlingGLB("   ", DefaultMeshBowlingOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
