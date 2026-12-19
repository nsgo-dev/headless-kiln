package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildLibraryAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		minSubmeshes int
	}{
		{"classical", 5},
		{"gothic", 6},
		{"arcane", 6},
		{"modern", 6},
		{"readingroom", 8},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			l, w, h := MeshLibraryPresetDefaults(tc.name)
			opts := DefaultMeshLibraryOptions()
			opts.Preset = tc.name
			opts.Length = l
			opts.Width = w
			opts.Height = h

			built, rep, err := BuildMeshLibrary(opts)
			if err != nil {
				t.Fatalf("BuildMeshLibrary(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("%s expected at least %d submeshes, got %d", tc.name, tc.minSubmeshes, rep.Submeshes)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s drawables/parts mismatch: drawables=%d parts=%d rep=%d",
					tc.name, len(built.Drawables), len(built.Drawables[0].Parts), rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s empty geometry: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < h*0.95 {
				t.Fatalf("%s unexpectedly short: boundsMax.Y=%v, height=%v", tc.name, rep.BoundsMax[1], h)
			}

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
			}
		})
	}
}

func TestBuildLibraryParameters(t *testing.T) {
	// More columns and segments increase classical geometry.
	base := DefaultMeshLibraryOptions()
	base.Preset = "classical"
	base.Columns = 4
	base.Steps = 3
	base.Segments = 12
	_, repBase, err := BuildMeshLibrary(base)
	if err != nil {
		t.Fatalf("classical base: %v", err)
	}

	rich := base
	rich.Columns = 10
	rich.Steps = 10
	rich.Segments = 28
	_, repRich, err := BuildMeshLibrary(rich)
	if err != nil {
		t.Fatalf("classical rich: %v", err)
	}
	if repRich.Triangles <= repBase.Triangles {
		t.Fatalf("expected more columns/steps/segments to yield more triangles: rich=%d base=%d",
			repRich.Triangles, repBase.Triangles)
	}

	// More shelves increase readingroom books/shelving geometry.
	rrLow := DefaultMeshLibraryOptions()
	rrLow.Preset = "readingroom"
	rrLow.Shelves = 3
	_, repRRLow, err := BuildMeshLibrary(rrLow)
	if err != nil {
		t.Fatalf("readingroom low shelves: %v", err)
	}
	rrHigh := rrLow
	rrHigh.Shelves = 8
	_, repRRHigh, err := BuildMeshLibrary(rrHigh)
	if err != nil {
		t.Fatalf("readingroom high shelves: %v", err)
	}
	if repRRHigh.Triangles <= repRRLow.Triangles {
		t.Fatalf("expected more shelves to increase readingroom triangles: high=%d low=%d",
			repRRHigh.Triangles, repRRLow.Triangles)
	}
}

func TestBuildLibraryDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "lib_a.glb")
	outB := filepath.Join(dir, "lib_b.glb")
	outC := filepath.Join(dir, "lib_c.glb")

	opts := DefaultMeshLibraryOptions()
	opts.Preset = "arcane"
	opts.StoneColor = "#706e82"
	opts.RoofColor = "#344b66"
	opts.WoodColor = "#4e3326"
	opts.GlassColor = "#66c2f0"
	opts.AccentColor = "#55eeff"
	opts.Seed = 42

	repA, err := WriteMeshLibraryGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshLibraryGLB A: %v", err)
	}
	repB, err := WriteMeshLibraryGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshLibraryGLB B: %v", err)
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
	optsDiff.Seed = 101
	if _, err := WriteMeshLibraryGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshLibraryGLB C: %v", err)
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

func TestBuildLibraryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshLibraryOptions)
	}{
		{"bad preset", func(o *MeshLibraryOptions) { o.Preset = "barn" }},
		{"zero length", func(o *MeshLibraryOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshLibraryOptions) { o.Width = -4 }},
		{"nan height", func(o *MeshLibraryOptions) { o.Height = math.NaN() }},
		{"inf length", func(o *MeshLibraryOptions) { o.Length = math.Inf(1) }},
		{"low columns", func(o *MeshLibraryOptions) { o.Columns = 1 }},
		{"high columns", func(o *MeshLibraryOptions) { o.Columns = 17 }},
		{"low steps", func(o *MeshLibraryOptions) { o.Steps = 0 }},
		{"high steps", func(o *MeshLibraryOptions) { o.Steps = 21 }},
		{"low shelves", func(o *MeshLibraryOptions) { o.Shelves = 1 }},
		{"high shelves", func(o *MeshLibraryOptions) { o.Shelves = 13 }},
		{"low segments", func(o *MeshLibraryOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshLibraryOptions) { o.Segments = 65 }},
		{"bad stone color", func(o *MeshLibraryOptions) { o.StoneColor = "beige" }},
		{"bad roof color", func(o *MeshLibraryOptions) { o.RoofColor = "#12345" }},
		{"bad wood color", func(o *MeshLibraryOptions) { o.WoodColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshLibraryOptions) { o.GlassColor = "blue" }},
		{"bad accent color", func(o *MeshLibraryOptions) { o.AccentColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshLibraryOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshLibrary(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshLibraryGLB("   ", DefaultMeshLibraryOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
