package authormeshchest

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCathedralAllPresets(t *testing.T) {
	presets := []string{"gothic", "romanesque", "byzantine", "ruined", "sanctum"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCathedralOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCathedral(opts)
			if err != nil {
				t.Fatalf("BuildMeshCathedral(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 4 {
				t.Fatalf("expected 4 material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.SpireHeight*0.85 || rep.BoundsMax[1] > opts.SpireHeight*1.15 {
				t.Fatalf("%s height out of expected range around spireHeight=%.2f: boundsMax=%v", preset, opts.SpireHeight, rep.BoundsMax)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid triangle index count %d", preset, pi, len(m.Indices))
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

			if preset == "sanctum" {
				glassMat := built.Drawables[0].Parts[2].Material
				if glassMat.Emissive.X <= 0 && glassMat.Emissive.Y <= 0 && glassMat.Emissive.Z <= 0 {
					t.Fatalf("expected sanctum stained glass to be emissive, got %+v", glassMat.Emissive)
				}
			}
		})
	}
}

func TestBuildCathedralParameters(t *testing.T) {
	base := DefaultMeshCathedralOptions()
	base.Preset = "gothic"
	base.Buttresses = true
	base.Bays = 6
	base.Segments = 24
	_, repBase, err := BuildMeshCathedral(base)
	if err != nil {
		t.Fatalf("base gothic: %v", err)
	}

	noButt := base
	noButt.Buttresses = false
	_, repNoButt, err := BuildMeshCathedral(noButt)
	if err != nil {
		t.Fatalf("no buttresses: %v", err)
	}
	if repBase.Triangles <= repNoButt.Triangles {
		t.Fatalf("expected buttresses to add triangles: with=%d without=%d", repBase.Triangles, repNoButt.Triangles)
	}

	fewBays := base
	fewBays.Bays = 3
	_, repFewBays, err := BuildMeshCathedral(fewBays)
	if err != nil {
		t.Fatalf("few bays: %v", err)
	}
	if repBase.Triangles <= repFewBays.Triangles {
		t.Fatalf("expected more bays to add triangles: bays6=%d bays3=%d", repBase.Triangles, repFewBays.Triangles)
	}

	coarse := base
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshCathedral(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	if repBase.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to add triangles: seg24=%d seg8=%d", repBase.Triangles, repCoarse.Triangles)
	}
}

func TestBuildCathedralDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "cathedral_a.glb")
	outB := filepath.Join(dir, "cathedral_b.glb")
	outC := filepath.Join(dir, "cathedral_c.glb")

	opts := DefaultMeshCathedralOptions()
	opts.Preset = "ruined"
	opts.StoneColor = "#9a958b"
	opts.RoofColor = "#424a46"
	opts.GlassColor = "#4b7aa8"
	opts.TrimColor = "#332c26"
	opts.Seed = 17

	repA, err := WriteMeshCathedralGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCathedralGLB A: %v", err)
	}
	repB, err := WriteMeshCathedralGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCathedralGLB B: %v", err)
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
	if _, err := WriteMeshCathedralGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCathedralGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed on ruined preset to produce distinct GLB bytes")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildCathedralValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCathedralOptions)
	}{
		{"bad preset", func(o *MeshCathedralOptions) { o.Preset = "baroque" }},
		{"zero length", func(o *MeshCathedralOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshCathedralOptions) { o.Width = -5 }},
		{"nan nave height", func(o *MeshCathedralOptions) { o.NaveHeight = math.NaN() }},
		{"inf spire height", func(o *MeshCathedralOptions) { o.SpireHeight = math.Inf(1) }},
		{"spire shorter than nave", func(o *MeshCathedralOptions) { o.NaveHeight = 20; o.SpireHeight = 15 }},
		{"low bays", func(o *MeshCathedralOptions) { o.Bays = 1 }},
		{"high bays", func(o *MeshCathedralOptions) { o.Bays = 13 }},
		{"low segments", func(o *MeshCathedralOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshCathedralOptions) { o.Segments = 49 }},
		{"bad stone color", func(o *MeshCathedralOptions) { o.StoneColor = "gray" }},
		{"bad roof color", func(o *MeshCathedralOptions) { o.RoofColor = "#12345" }},
		{"bad glass color", func(o *MeshCathedralOptions) { o.GlassColor = "#zzzzzz" }},
		{"bad trim color", func(o *MeshCathedralOptions) { o.TrimColor = "iron" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCathedralOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCathedral(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCathedralGLB("   ", DefaultMeshCathedralOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
