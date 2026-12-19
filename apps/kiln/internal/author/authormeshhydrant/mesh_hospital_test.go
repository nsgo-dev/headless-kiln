package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildHospitalAllPresets(t *testing.T) {
	presets := []string{"modern", "historic", "field", "asylum", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshHospitalOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshHospital(opts)
			if err != nil {
				t.Fatalf("BuildMeshHospital(%s): %v", preset, err)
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
			if rep.BoundsMax[1] <= 3.0 {
				t.Fatalf("%s unexpectedly low height: boundsMax=%v", preset, rep.BoundsMax)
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

func TestBuildHospitalFeatureTogglesAndParams(t *testing.T) {
	base := DefaultMeshHospitalOptions()
	base.Preset = "modern"
	base.Helipad = true
	base.Canopy = true
	_, repFull, err := BuildMeshHospital(base)
	if err != nil {
		t.Fatalf("full modern: %v", err)
	}

	noHeli := base
	noHeli.Helipad = false
	_, repNoHeli, err := BuildMeshHospital(noHeli)
	if err != nil {
		t.Fatalf("no helipad: %v", err)
	}
	if repFull.Triangles <= repNoHeli.Triangles {
		t.Fatalf("expected helipad to add triangles: full=%d noHeli=%d", repFull.Triangles, repNoHeli.Triangles)
	}

	noCanopy := base
	noCanopy.Canopy = false
	_, repNoCanopy, err := BuildMeshHospital(noCanopy)
	if err != nil {
		t.Fatalf("no canopy: %v", err)
	}
	if repFull.Triangles <= repNoCanopy.Triangles {
		t.Fatalf("expected canopy to add triangles: full=%d noCanopy=%d", repFull.Triangles, repNoCanopy.Triangles)
	}

	moreStories := base
	moreStories.Stories = 8
	moreStories.Height = 32.0
	_, repTall, err := BuildMeshHospital(moreStories)
	if err != nil {
		t.Fatalf("8-story modern: %v", err)
	}
	if repTall.Triangles <= repFull.Triangles || repTall.BoundsMax[1] <= repFull.BoundsMax[1] {
		t.Fatalf("expected more stories and height to grow model: tall=(tris=%d, maxY=%.2f) base=(tris=%d, maxY=%.2f)",
			repTall.Triangles, repTall.BoundsMax[1], repFull.Triangles, repFull.BoundsMax[1])
	}

	hiSeg := DefaultMeshHospitalOptions()
	hiSeg.Preset = "scifi"
	hiSeg.Segments = 32
	_, repHiSeg, err := BuildMeshHospital(hiSeg)
	if err != nil {
		t.Fatalf("scifi hiSeg: %v", err)
	}
	loSeg := hiSeg
	loSeg.Segments = 8
	_, repLoSeg, err := BuildMeshHospital(loSeg)
	if err != nil {
		t.Fatalf("scifi loSeg: %v", err)
	}
	if repHiSeg.Triangles <= repLoSeg.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg8=%d", repHiSeg.Triangles, repLoSeg.Triangles)
	}
}

func TestBuildHospitalDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "hospital_a.glb")
	outB := filepath.Join(dir, "hospital_b.glb")
	outC := filepath.Join(dir, "hospital_c.glb")

	opts := DefaultMeshHospitalOptions()
	opts.Preset = "modern"
	opts.WallColor = "#eef2f6"
	opts.GlassColor = "#2a6080"
	opts.CrossColor = "#e01e26"
	opts.RoofColor = "#687078"
	opts.LightColor = "#fff2cc"
	opts.Seed = 42

	repA, err := WriteMeshHospitalGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshHospitalGLB A: %v", err)
	}
	repB, err := WriteMeshHospitalGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshHospitalGLB B: %v", err)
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
	if _, err := WriteMeshHospitalGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshHospitalGLB C: %v", err)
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

func TestBuildHospitalValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshHospitalOptions)
	}{
		{"bad preset", func(o *MeshHospitalOptions) { o.Preset = "clinic" }},
		{"zero width", func(o *MeshHospitalOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshHospitalOptions) { o.Depth = -5 }},
		{"nan height", func(o *MeshHospitalOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshHospitalOptions) { o.Height = math.Inf(1) }},
		{"low stories", func(o *MeshHospitalOptions) { o.Stories = 0 }},
		{"high stories", func(o *MeshHospitalOptions) { o.Stories = 13 }},
		{"low segments", func(o *MeshHospitalOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshHospitalOptions) { o.Segments = 49 }},
		{"bad wall color", func(o *MeshHospitalOptions) { o.WallColor = "white" }},
		{"bad glass color", func(o *MeshHospitalOptions) { o.GlassColor = "#12345" }},
		{"bad cross color", func(o *MeshHospitalOptions) { o.CrossColor = "#zzzzzz" }},
		{"bad roof color", func(o *MeshHospitalOptions) { o.RoofColor = "gray" }},
		{"bad light color", func(o *MeshHospitalOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshHospitalOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshHospital(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshHospitalGLB("   ", DefaultMeshHospitalOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
