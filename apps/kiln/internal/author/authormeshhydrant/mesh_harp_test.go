package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildHarpAllPresets(t *testing.T) {
	presets := []struct {
		name     string
		wantGlow bool
		minMats  int
	}{
		{"concert", false, 5},
		{"celtic", false, 5},
		{"lyre", false, 5},
		{"elven", true, 6},
		{"laser", true, 6},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshHarpOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshHarp(opts)
			if err != nil {
				t.Fatalf("BuildMeshHarp(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes < tc.minMats || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected at least %d submeshes for %s, got %d", tc.minMats, tc.name, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-rep.Height) > 0.03*rep.Height {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", tc.name, rep.BoundsMax[1], rep.Height)
			}

			foundStringEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", tc.name, pi, len(m.Indices))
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
				if part.Material.Name == "harp_strings" {
					em := part.Material.Emissive
					if em.X > 0 || em.Y > 0 || em.Z > 0 {
						foundStringEmissive = true
					}
				}
			}
			if tc.wantGlow && !foundStringEmissive {
				t.Fatalf("%s expected emissive harp_strings material", tc.name)
			}
			if !tc.wantGlow && foundStringEmissive {
				t.Fatalf("%s expected non-emissive harp_strings material by default", tc.name)
			}
		})
	}
}

func TestBuildHarpOptionsAndScaling(t *testing.T) {
	// Pedals toggle on concert harp.
	withPedals := DefaultMeshHarpOptions()
	withPedals.Preset = "concert"
	withPedals.Pedals = 7
	_, repWith, err := BuildMeshHarp(withPedals)
	if err != nil {
		t.Fatalf("with pedals: %v", err)
	}

	noPedals := withPedals
	noPedals.Pedals = 0
	_, repNo, err := BuildMeshHarp(noPedals)
	if err != nil {
		t.Fatalf("without pedals: %v", err)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected pedals to add triangles: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}

	// String count increases geometry.
	moreStrings := DefaultMeshHarpOptions()
	moreStrings.Preset = "celtic"
	moreStrings.Strings = 36
	_, repMore, err := BuildMeshHarp(moreStrings)
	if err != nil {
		t.Fatalf("more strings: %v", err)
	}
	fewerStrings := moreStrings
	fewerStrings.Strings = 10
	_, repFewer, err := BuildMeshHarp(fewerStrings)
	if err != nil {
		t.Fatalf("fewer strings: %v", err)
	}
	if repMore.Triangles <= repFewer.Triangles {
		t.Fatalf("expected more strings to yield more triangles: 36=%d 10=%d", repMore.Triangles, repFewer.Triangles)
	}

	// Custom dimensions and segments.
	custom := DefaultMeshHarpOptions()
	custom.Preset = "elven"
	custom.Height = 2.10
	custom.Width = 1.05
	custom.Depth = 0.42
	custom.Segments = 28
	_, repCustom, err := BuildMeshHarp(custom)
	if err != nil {
		t.Fatalf("custom elven: %v", err)
	}
	if repCustom.Height != 2.10 || repCustom.Width != 1.05 || repCustom.Depth != 0.42 {
		t.Fatalf("unexpected custom dimensions: %+v", repCustom)
	}
	coarse := custom
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshHarp(coarse)
	if err != nil {
		t.Fatalf("coarse elven: %v", err)
	}
	if repCustom.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg28=%d seg8=%d", repCustom.Triangles, repCoarse.Triangles)
	}
}

func TestBuildHarpDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "harp_a.glb")
	outB := filepath.Join(dir, "harp_b.glb")
	outC := filepath.Join(dir, "harp_c.glb")

	opts := DefaultMeshHarpOptions()
	opts.Preset = "concert"
	opts.WoodColor = "#3a1e12"
	opts.GoldColor = "#e5be52"
	opts.StringColor = "#f0ead8"
	opts.SoundboardColor = "#d6b078"
	opts.GlowColor = "#44f0ff"
	opts.Seed = 42

	repA, err := WriteMeshHarpGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshHarpGLB A: %v", err)
	}
	repB, err := WriteMeshHarpGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshHarpGLB B: %v", err)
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
	if _, err := WriteMeshHarpGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshHarpGLB C: %v", err)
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

func TestBuildHarpValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshHarpOptions)
	}{
		{"bad preset", func(o *MeshHarpOptions) { o.Preset = "banjo" }},
		{"neg height", func(o *MeshHarpOptions) { o.Height = -1 }},
		{"nan height", func(o *MeshHarpOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshHarpOptions) { o.Height = math.Inf(1) }},
		{"neg width", func(o *MeshHarpOptions) { o.Width = -0.5 }},
		{"neg depth", func(o *MeshHarpOptions) { o.Depth = -0.2 }},
		{"low strings", func(o *MeshHarpOptions) { o.Strings = 3 }},
		{"high strings", func(o *MeshHarpOptions) { o.Strings = 65 }},
		{"low pedals", func(o *MeshHarpOptions) { o.Pedals = -2 }},
		{"high pedals", func(o *MeshHarpOptions) { o.Pedals = 10 }},
		{"low segments", func(o *MeshHarpOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshHarpOptions) { o.Segments = 65 }},
		{"bad wood color", func(o *MeshHarpOptions) { o.WoodColor = "walnut" }},
		{"bad gold color", func(o *MeshHarpOptions) { o.GoldColor = "#12345" }},
		{"bad string color", func(o *MeshHarpOptions) { o.StringColor = "#zzzzzz" }},
		{"bad soundboard color", func(o *MeshHarpOptions) { o.SoundboardColor = "spruce" }},
		{"bad glow color", func(o *MeshHarpOptions) { o.GlowColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshHarpOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshHarp(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshHarpGLB("   ", DefaultMeshHarpOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
