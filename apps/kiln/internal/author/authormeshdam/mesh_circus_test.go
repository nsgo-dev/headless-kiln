package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCircusAllPresets(t *testing.T) {
	presets := []string{"bigtop", "twinpole", "royal", "haunted", "bazaar"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCircusOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCircus(opts)
			if err != nil {
				t.Fatalf("BuildMeshCircus(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.PeakHeight {
				t.Fatalf("%s expected king-pole/spire above peakHeight (%v), got boundsMax.Y=%v",
					preset, opts.PeakHeight, rep.BoundsMax[1])
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "circus_lights" {
					if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
						foundEmissive = true
					}
				}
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
			if !foundEmissive {
				t.Fatalf("%s missing emissive circus_lights material", preset)
			}
		})
	}
}

func TestBuildCircusOptionsAndGeometry(t *testing.T) {
	// Guy ropes toggle adds geometry and widens footprint.
	withRopes := DefaultMeshCircusOptions()
	withRopes.Preset = "bigtop"
	withRopes.GuyRopes = true
	_, repWith, err := BuildMeshCircus(withRopes)
	if err != nil {
		t.Fatalf("with guy ropes: %v", err)
	}

	noRopes := withRopes
	noRopes.GuyRopes = false
	_, repNo, err := BuildMeshCircus(noRopes)
	if err != nil {
		t.Fatalf("without guy ropes: %v", err)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected guy-ropes=true to add triangles: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}

	// Twinpole preset is elongated along X compared to Z.
	twin := DefaultMeshCircusOptions()
	twin.Preset = "twinpole"
	_, repTwin, err := BuildMeshCircus(twin)
	if err != nil {
		t.Fatalf("twinpole: %v", err)
	}
	spanX := repTwin.BoundsMax[0] - repTwin.BoundsMin[0]
	spanZ := repTwin.BoundsMax[2] - repTwin.BoundsMin[2]
	if spanX <= spanZ*1.3 {
		t.Fatalf("expected twinpole to be elongated along X: spanX=%.2f spanZ=%.2f", spanX, spanZ)
	}

	// Higher segments produce more triangles.
	hi := DefaultMeshCircusOptions()
	hi.Preset = "bazaar"
	hi.Segments = 48
	_, repHi, err := BuildMeshCircus(hi)
	if err != nil {
		t.Fatalf("bazaar hi segments: %v", err)
	}
	lo := hi
	lo.Segments = 12
	_, repLo, err := BuildMeshCircus(lo)
	if err != nil {
		t.Fatalf("bazaar lo segments: %v", err)
	}
	if repHi.Triangles <= repLo.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg48=%d seg12=%d", repHi.Triangles, repLo.Triangles)
	}
}

func TestBuildCircusDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "circus_a.glb")
	outB := filepath.Join(dir, "circus_b.glb")
	outC := filepath.Join(dir, "circus_c.glb")

	opts := DefaultMeshCircusOptions()
	opts.Preset = "haunted"
	opts.StripeAColor = "#552266"
	opts.StripeBColor = "#222026"
	opts.PoleColor = "#3d2f28"
	opts.RopeColor = "#60584c"
	opts.LightColor = "#66ffaa"
	opts.Seed = 42

	repA, err := WriteMeshCircusGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCircusGLB A: %v", err)
	}
	repB, err := WriteMeshCircusGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCircusGLB B: %v", err)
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
	if _, err := WriteMeshCircusGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCircusGLB C: %v", err)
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

func TestBuildCircusValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCircusOptions)
	}{
		{"bad preset", func(o *MeshCircusOptions) { o.Preset = "igloo" }},
		{"zero radius", func(o *MeshCircusOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshCircusOptions) { o.Radius = -2 }},
		{"nan radius", func(o *MeshCircusOptions) { o.Radius = math.NaN() }},
		{"zero wall height", func(o *MeshCircusOptions) { o.WallHeight = 0 }},
		{"peak <= wall", func(o *MeshCircusOptions) { o.PeakHeight = o.WallHeight }},
		{"inf peak", func(o *MeshCircusOptions) { o.PeakHeight = math.Inf(1) }},
		{"low stripes", func(o *MeshCircusOptions) { o.Stripes = 3 }},
		{"high stripes", func(o *MeshCircusOptions) { o.Stripes = 65 }},
		{"low poles", func(o *MeshCircusOptions) { o.Poles = 3 }},
		{"high poles", func(o *MeshCircusOptions) { o.Poles = 33 }},
		{"low segments", func(o *MeshCircusOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshCircusOptions) { o.Segments = 65 }},
		{"bad stripe-a color", func(o *MeshCircusOptions) { o.StripeAColor = "red" }},
		{"bad stripe-b color", func(o *MeshCircusOptions) { o.StripeBColor = "#12345" }},
		{"bad pole color", func(o *MeshCircusOptions) { o.PoleColor = "brown" }},
		{"bad rope color", func(o *MeshCircusOptions) { o.RopeColor = "#zzzzzz" }},
		{"bad light color", func(o *MeshCircusOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCircusOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCircus(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCircusGLB("   ", DefaultMeshCircusOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
