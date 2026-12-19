package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildTractorAllPresets(t *testing.T) {
	cases := []struct {
		preset       string
		minSubmeshes int
	}{
		{"farm", 6},
		{"vintage", 4},
		{"articulated", 6},
		{"tracked", 6},
		{"loader", 6},
	}
	for _, tc := range cases {
		t.Run(tc.preset, func(t *testing.T) {
			opts := DefaultMeshTractorOptions()
			opts.Preset = tc.preset
			built, rep, err := BuildMeshTractor(opts)
			if err != nil {
				t.Fatalf("BuildMeshTractor(%s): %v", tc.preset, err)
			}
			if rep.Preset != tc.preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.preset)
			}
			if rep.Submeshes < tc.minSubmeshes || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s: expected >=%d submeshes, got %d", tc.preset, tc.minSubmeshes, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: empty geometry verts=%d tris=%d", tc.preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", tc.preset, rep.BoundsMax)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", tc.preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", tc.preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", tc.preset, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestBuildTractorCabAndLoaderLift(t *testing.T) {
	// Toggle cab on farm preset: cab=true has glass + beacon, cab=false uses open ROPS station.
	withCab := DefaultMeshTractorOptions()
	withCab.Preset = "farm"
	withCab.Cab = true
	_, repCab, err := BuildMeshTractor(withCab)
	if err != nil {
		t.Fatalf("farm cab=true: %v", err)
	}

	noCab := withCab
	noCab.Cab = false
	_, repOpen, err := BuildMeshTractor(noCab)
	if err != nil {
		t.Fatalf("farm cab=false: %v", err)
	}
	if repCab.Submeshes <= repOpen.Submeshes {
		t.Fatalf("expected cab=true to add glass/beacon submeshes: cab=%d open=%d", repCab.Submeshes, repOpen.Submeshes)
	}

	// Loader lift raises bucket max Y.
	lowLoader := DefaultMeshTractorOptions()
	lowLoader.Preset = "loader"
	lowLoader.LoaderLift = 0.0
	_, repLow, err := BuildMeshTractor(lowLoader)
	if err != nil {
		t.Fatalf("loader lift=0: %v", err)
	}

	highLoader := lowLoader
	highLoader.LoaderLift = 1.0
	_, repHigh, err := BuildMeshTractor(highLoader)
	if err != nil {
		t.Fatalf("loader lift=1: %v", err)
	}
	if repHigh.BoundsMax[1] <= repLow.BoundsMax[1] {
		t.Fatalf("expected loaderLift=1 to raise max Y: low=%v high=%v", repLow.BoundsMax[1], repHigh.BoundsMax[1])
	}
}

func TestBuildTractorDimensionsAndSegments(t *testing.T) {
	coarse := DefaultMeshTractorOptions()
	coarse.Preset = "articulated"
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshTractor(coarse)
	if err != nil {
		t.Fatalf("coarse articulated: %v", err)
	}

	fine := coarse
	fine.Segments = 32
	_, repFine, err := BuildMeshTractor(fine)
	if err != nil {
		t.Fatalf("fine articulated: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}

	custom := DefaultMeshTractorOptions()
	custom.Preset = "farm"
	custom.Length = 5.5
	custom.Width = 2.8
	custom.Height = 3.2
	custom.RearWheelRadius = 1.0
	custom.FrontWheelRadius = 0.6
	_, repCustom, err := BuildMeshTractor(custom)
	if err != nil {
		t.Fatalf("custom dimensions: %v", err)
	}
	if repCustom.Length != 5.5 || repCustom.Width != 2.8 || repCustom.Height != 3.2 ||
		repCustom.RearWheelRadius != 1.0 || repCustom.FrontWheelRadius != 0.6 {
		t.Fatalf("custom dimensions not reflected in report: %+v", repCustom)
	}
}

func TestBuildTractorDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "tractor_a.glb")
	outB := filepath.Join(dir, "tractor_b.glb")
	outC := filepath.Join(dir, "tractor_c.glb")

	opts := DefaultMeshTractorOptions()
	opts.Preset = "farm"
	opts.PaintColor = "#c42820"
	opts.RimColor = "#e5b822"
	opts.TireColor = "#1a1c1e"
	opts.GlassColor = "#142630"
	opts.LightColor = "#fff4cc"
	opts.Seed = 42

	repA, err := WriteMeshTractorGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTractorGLB A: %v", err)
	}
	repB, err := WriteMeshTractorGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTractorGLB B: %v", err)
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
	if _, err := WriteMeshTractorGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshTractorGLB C: %v", err)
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

func TestBuildTractorValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTractorOptions)
	}{
		{"bad preset", func(o *MeshTractorOptions) { o.Preset = "combine" }},
		{"neg length", func(o *MeshTractorOptions) { o.Length = -1 }},
		{"nan length", func(o *MeshTractorOptions) { o.Length = math.NaN() }},
		{"neg width", func(o *MeshTractorOptions) { o.Width = -0.5 }},
		{"neg height", func(o *MeshTractorOptions) { o.Height = -2 }},
		{"neg rear wheel", func(o *MeshTractorOptions) { o.RearWheelRadius = -0.2 }},
		{"neg front wheel", func(o *MeshTractorOptions) { o.FrontWheelRadius = -0.2 }},
		{"low loader lift", func(o *MeshTractorOptions) { o.LoaderLift = -0.1 }},
		{"high loader lift", func(o *MeshTractorOptions) { o.LoaderLift = 1.2 }},
		{"nan loader lift", func(o *MeshTractorOptions) { o.LoaderLift = math.NaN() }},
		{"low segments", func(o *MeshTractorOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshTractorOptions) { o.Segments = 65 }},
		{"bad paint color", func(o *MeshTractorOptions) { o.PaintColor = "green" }},
		{"bad rim color", func(o *MeshTractorOptions) { o.RimColor = "#12345" }},
		{"bad tire color", func(o *MeshTractorOptions) { o.TireColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshTractorOptions) { o.GlassColor = "blue" }},
		{"bad light color", func(o *MeshTractorOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTractorOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshTractor(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTractorGLB("   ", DefaultMeshTractorOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
