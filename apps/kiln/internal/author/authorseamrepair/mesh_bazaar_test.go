package authorseamrepair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildBazaarAllPresets(t *testing.T) {
	presets := []string{"souk", "medieval", "nightmarket", "moroccan", "cyberpunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshBazaarOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshBazaar(opts)
			if err != nil {
				t.Fatalf("BuildMeshBazaar(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=4 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height*0.75 || rep.BoundsMax[1] > opts.Height*1.35 {
				t.Fatalf("%s height out of expected range: boundsMax.Y=%v, height=%v", preset, rep.BoundsMax[1], opts.Height)
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					foundEmissive = true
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
				t.Fatalf("%s expected an emissive light material when lanterns=true", preset)
			}
		})
	}
}

func TestBuildBazaarOptionsAndFlags(t *testing.T) {
	base := DefaultMeshBazaarOptions()
	base.Preset = "souk"
	_, repBase, err := BuildMeshBazaar(base)
	if err != nil {
		t.Fatalf("base souk: %v", err)
	}

	noLanterns := base
	noLanterns.Lanterns = false
	builtNoLanterns, repNoLanterns, err := BuildMeshBazaar(noLanterns)
	if err != nil {
		t.Fatalf("no lanterns: %v", err)
	}
	if repNoLanterns.Triangles >= repBase.Triangles {
		t.Fatalf("expected lanterns=false to reduce triangles: base=%d noLanterns=%d", repBase.Triangles, repNoLanterns.Triangles)
	}
	for _, p := range builtNoLanterns.Drawables[0].Parts {
		if p.Material.Name == "bazaar_light" {
			t.Fatalf("expected no bazaar_light submesh when lanterns=false")
		}
	}

	noAwnings := base
	noAwnings.Awnings = false
	_, repNoAwnings, err := BuildMeshBazaar(noAwnings)
	if err != nil {
		t.Fatalf("no awnings: %v", err)
	}
	if repNoAwnings.Triangles >= repBase.Triangles {
		t.Fatalf("expected awnings=false to reduce triangles: base=%d noAwnings=%d", repBase.Triangles, repNoAwnings.Triangles)
	}

	moreStalls := base
	moreStalls.Stalls = 7
	_, repMoreStalls, err := BuildMeshBazaar(moreStalls)
	if err != nil {
		t.Fatalf("more stalls: %v", err)
	}
	if repMoreStalls.Triangles <= repBase.Triangles {
		t.Fatalf("expected more stalls to yield more triangles: base=%d stalls7=%d", repBase.Triangles, repMoreStalls.Triangles)
	}

	hiSegs := base
	hiSegs.Segments = 24
	_, repHiSegs, err := BuildMeshBazaar(hiSegs)
	if err != nil {
		t.Fatalf("hi segs: %v", err)
	}
	if repHiSegs.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to yield more triangles: base=%d seg24=%d", repBase.Triangles, repHiSegs.Triangles)
	}
}

func TestBuildBazaarDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "bazaar_a.glb")
	outB := filepath.Join(dir, "bazaar_b.glb")
	outC := filepath.Join(dir, "bazaar_c.glb")

	opts := DefaultMeshBazaarOptions()
	opts.Preset = "nightmarket"
	opts.WallColor = "#3d424b"
	opts.AwningAColor = "#d02c28"
	opts.AwningBColor = "#ebb02d"
	opts.WoodColor = "#5a3925"
	opts.LightColor = "#ff6d3b"
	opts.Seed = 42

	repA, err := WriteMeshBazaarGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBazaarGLB A: %v", err)
	}
	repB, err := WriteMeshBazaarGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBazaarGLB B: %v", err)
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
	if _, err := WriteMeshBazaarGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshBazaarGLB C: %v", err)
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
	if len(g.Materials) < 5 {
		t.Fatalf("expected >=5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildBazaarValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBazaarOptions)
	}{
		{"bad preset", func(o *MeshBazaarOptions) { o.Preset = "mall" }},
		{"zero length", func(o *MeshBazaarOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshBazaarOptions) { o.Width = -2 }},
		{"nan height", func(o *MeshBazaarOptions) { o.Height = math.NaN() }},
		{"inf length", func(o *MeshBazaarOptions) { o.Length = math.Inf(1) }},
		{"low stalls", func(o *MeshBazaarOptions) { o.Stalls = 0 }},
		{"high stalls", func(o *MeshBazaarOptions) { o.Stalls = 13 }},
		{"low segments", func(o *MeshBazaarOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshBazaarOptions) { o.Segments = 33 }},
		{"bad wall color", func(o *MeshBazaarOptions) { o.WallColor = "sand" }},
		{"bad awning-a color", func(o *MeshBazaarOptions) { o.AwningAColor = "#12345" }},
		{"bad awning-b color", func(o *MeshBazaarOptions) { o.AwningBColor = "#zzzzzz" }},
		{"bad wood color", func(o *MeshBazaarOptions) { o.WoodColor = "oak" }},
		{"bad light color", func(o *MeshBazaarOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBazaarOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBazaar(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBazaarGLB("   ", DefaultMeshBazaarOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
