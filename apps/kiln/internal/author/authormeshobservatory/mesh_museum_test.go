package authormeshobservatory

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildMuseumAllPresets(t *testing.T) {
	presets := []string{"pyramid", "classical", "spiral", "victorian", "gallery"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshMuseumOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshMuseum(opts)
			if err != nil {
				t.Fatalf("BuildMeshMuseum(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.15 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.Height)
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

func TestBuildMuseumParameters(t *testing.T) {
	// Columns & banners increase geometry on classical preset.
	base := DefaultMeshMuseumOptions()
	base.Preset = "classical"
	base.Columns = 4
	base.Banners = 0
	base.Pedestals = 0
	_, repBase, err := BuildMeshMuseum(base)
	if err != nil {
		t.Fatalf("base classical: %v", err)
	}

	rich := base
	rich.Columns = 12
	rich.Banners = 6
	rich.Pedestals = 4
	_, repRich, err := BuildMeshMuseum(rich)
	if err != nil {
		t.Fatalf("rich classical: %v", err)
	}
	if repRich.Triangles <= repBase.Triangles || repRich.Vertices <= repBase.Vertices {
		t.Fatalf("expected more columns/banners/pedestals to add geometry: rich=(%d,%d) base=(%d,%d)",
			repRich.Vertices, repRich.Triangles, repBase.Vertices, repBase.Triangles)
	}

	// Gallery pedestals & segments scale geometry.
	galCoarse := DefaultMeshMuseumOptions()
	galCoarse.Preset = "gallery"
	galCoarse.Length = 24
	galCoarse.Width = 18
	galCoarse.Height = 9
	galCoarse.Pedestals = 2
	galCoarse.Segments = 10
	_, repCoarse, err := BuildMeshMuseum(galCoarse)
	if err != nil {
		t.Fatalf("coarse gallery: %v", err)
	}

	galDense := galCoarse
	galDense.Pedestals = 8
	galDense.Segments = 32
	_, repDense, err := BuildMeshMuseum(galDense)
	if err != nil {
		t.Fatalf("dense gallery: %v", err)
	}
	if repDense.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more pedestals/segments to yield more triangles: dense=%d coarse=%d",
			repDense.Triangles, repCoarse.Triangles)
	}
	if math.Abs(repDense.BoundsMax[1]-9.0) > 1e-3 {
		t.Fatalf("gallery height mismatch: got %v, want 9.0", repDense.BoundsMax[1])
	}
}

func TestBuildMuseumDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "museum_a.glb")
	outB := filepath.Join(dir, "museum_b.glb")
	outC := filepath.Join(dir, "museum_c.glb")

	opts := DefaultMeshMuseumOptions()
	opts.Preset = "gallery"
	opts.StoneColor = "#e8e3d9"
	opts.GlassColor = "#9ad0e6"
	opts.MetalColor = "#c8a962"
	opts.BannerColor = "#7c1d24"
	opts.AccentColor = "#ffd97d"
	opts.Seed = 42

	repA, err := WriteMeshMuseumGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshMuseumGLB A: %v", err)
	}
	repB, err := WriteMeshMuseumGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshMuseumGLB B: %v", err)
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
	if _, err := WriteMeshMuseumGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshMuseumGLB C: %v", err)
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

func TestBuildMuseumValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshMuseumOptions)
	}{
		{"bad preset", func(o *MeshMuseumOptions) { o.Preset = "aquarium" }},
		{"zero length", func(o *MeshMuseumOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshMuseumOptions) { o.Width = -5 }},
		{"nan height", func(o *MeshMuseumOptions) { o.Height = math.NaN() }},
		{"inf length", func(o *MeshMuseumOptions) { o.Length = math.Inf(1) }},
		{"low columns", func(o *MeshMuseumOptions) { o.Columns = 1 }},
		{"high columns", func(o *MeshMuseumOptions) { o.Columns = 25 }},
		{"neg banners", func(o *MeshMuseumOptions) { o.Banners = -1 }},
		{"high banners", func(o *MeshMuseumOptions) { o.Banners = 17 }},
		{"neg pedestals", func(o *MeshMuseumOptions) { o.Pedestals = -1 }},
		{"high pedestals", func(o *MeshMuseumOptions) { o.Pedestals = 17 }},
		{"low segments", func(o *MeshMuseumOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshMuseumOptions) { o.Segments = 65 }},
		{"bad stone color", func(o *MeshMuseumOptions) { o.StoneColor = "marble" }},
		{"bad glass color", func(o *MeshMuseumOptions) { o.GlassColor = "#12345" }},
		{"bad metal color", func(o *MeshMuseumOptions) { o.MetalColor = "#zzzzzz" }},
		{"bad banner color", func(o *MeshMuseumOptions) { o.BannerColor = "red" }},
		{"bad accent color", func(o *MeshMuseumOptions) { o.AccentColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshMuseumOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshMuseum(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshMuseumGLB("   ", DefaultMeshMuseumOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
