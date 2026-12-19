package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildBoxingAllPresets(t *testing.T) {
	cases := []struct {
		preset       string
		wantEmissive bool
		minSubmeshes int
	}{
		{"ring", false, 6},
		{"octagon", false, 6},
		{"gymbag", false, 6},
		{"vintage", true, 6},
		{"cyber", true, 5},
	}

	for _, tc := range cases {
		t.Run(tc.preset, func(t *testing.T) {
			opts := DefaultMeshBoxingOptions()
			opts.Preset = tc.preset
			built, rep, err := BuildMeshBoxing(opts)
			if err != nil {
				t.Fatalf("BuildMeshBoxing(%s): %v", tc.preset, err)
			}
			if rep.Preset != tc.preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.preset)
			}
			if rep.Submeshes < tc.minSubmeshes || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("unexpected submeshes for %s: got %d, want >= %d", tc.preset, rep.Submeshes, tc.minSubmeshes)
			}
			if rep.HasEmissive != tc.wantEmissive {
				t.Fatalf("%s HasEmissive=%v, want %v", tc.preset, rep.HasEmissive, tc.wantEmissive)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.DeckHeight {
				t.Fatalf("%s too short: boundsMax=%v", tc.preset, rep.BoundsMax)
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

func TestBuildBoxingOptionsAndToggles(t *testing.T) {
	base := DefaultMeshBoxingOptions()
	base.Preset = "ring"
	_, repBase, err := BuildMeshBoxing(base)
	if err != nil {
		t.Fatalf("base ring: %v", err)
	}

	noStairs := base
	noStairs.Stairs = false
	_, repNoStairs, err := BuildMeshBoxing(noStairs)
	if err != nil {
		t.Fatalf("no stairs: %v", err)
	}
	if repBase.Triangles <= repNoStairs.Triangles {
		t.Fatalf("expected stairs to add triangles: with=%d without=%d", repBase.Triangles, repNoStairs.Triangles)
	}

	noStools := base
	noStools.Stools = false
	_, repNoStools, err := BuildMeshBoxing(noStools)
	if err != nil {
		t.Fatalf("no stools: %v", err)
	}
	if repBase.Triangles <= repNoStools.Triangles {
		t.Fatalf("expected stools to add triangles: with=%d without=%d", repBase.Triangles, repNoStools.Triangles)
	}

	moreRopes := base
	moreRopes.Ropes = 6
	_, repMoreRopes, err := BuildMeshBoxing(moreRopes)
	if err != nil {
		t.Fatalf("more ropes: %v", err)
	}
	if repMoreRopes.Triangles <= repBase.Triangles {
		t.Fatalf("expected 6 ropes to add triangles over 4: 6=%d 4=%d", repMoreRopes.Triangles, repBase.Triangles)
	}

	hiSegs := base
	hiSegs.Segments = 28
	_, repHiSegs, err := BuildMeshBoxing(hiSegs)
	if err != nil {
		t.Fatalf("hi segments: %v", err)
	}
	if repHiSegs.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg28=%d seg16=%d", repHiSegs.Triangles, repBase.Triangles)
	}

	larger := base
	larger.Size = 8.0
	larger.DeckHeight = 1.4
	larger.PostHeight = 1.9
	_, repLarger, err := BuildMeshBoxing(larger)
	if err != nil {
		t.Fatalf("larger ring: %v", err)
	}
	if repLarger.BoundsMax[1] <= repBase.BoundsMax[1]+0.5 {
		t.Fatalf("expected larger ring to be taller: larger=%v base=%v", repLarger.BoundsMax, repBase.BoundsMax)
	}
}

func TestBuildBoxingDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "boxing_a.glb")
	outB := filepath.Join(dir, "boxing_b.glb")
	outC := filepath.Join(dir, "boxing_c.glb")

	opts := DefaultMeshBoxingOptions()
	opts.Preset = "cyber"
	opts.CanvasColor = "#141824"
	opts.SkirtColor = "#1f2638"
	opts.RedColor = "#ff2a8a"
	opts.BlueColor = "#18e0ff"
	opts.WhiteColor = "#e6f0ff"
	opts.MetalColor = "#6e7a8a"
	opts.Seed = 42

	repA, err := WriteMeshBoxingGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBoxingGLB A: %v", err)
	}
	repB, err := WriteMeshBoxingGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBoxingGLB B: %v", err)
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
	if _, err := WriteMeshBoxingGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshBoxingGLB C: %v", err)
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

func TestBuildBoxingValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBoxingOptions)
	}{
		{"bad preset", func(o *MeshBoxingOptions) { o.Preset = "sumo" }},
		{"zero size", func(o *MeshBoxingOptions) { o.Size = 0 }},
		{"neg size", func(o *MeshBoxingOptions) { o.Size = -4 }},
		{"nan size", func(o *MeshBoxingOptions) { o.Size = math.NaN() }},
		{"inf size", func(o *MeshBoxingOptions) { o.Size = math.Inf(1) }},
		{"zero deck height", func(o *MeshBoxingOptions) { o.DeckHeight = 0 }},
		{"neg post height", func(o *MeshBoxingOptions) { o.PostHeight = -1 }},
		{"low ropes", func(o *MeshBoxingOptions) { o.Ropes = 1 }},
		{"high ropes", func(o *MeshBoxingOptions) { o.Ropes = 9 }},
		{"low segments", func(o *MeshBoxingOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshBoxingOptions) { o.Segments = 49 }},
		{"bad canvas color", func(o *MeshBoxingOptions) { o.CanvasColor = "beige" }},
		{"bad skirt color", func(o *MeshBoxingOptions) { o.SkirtColor = "#123" }},
		{"bad red color", func(o *MeshBoxingOptions) { o.RedColor = "#zzzzzz" }},
		{"bad blue color", func(o *MeshBoxingOptions) { o.BlueColor = "blue" }},
		{"bad white color", func(o *MeshBoxingOptions) { o.WhiteColor = "#12345" }},
		{"bad metal color", func(o *MeshBoxingOptions) { o.MetalColor = "steel" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBoxingOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBoxing(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBoxingGLB("   ", DefaultMeshBoxingOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
