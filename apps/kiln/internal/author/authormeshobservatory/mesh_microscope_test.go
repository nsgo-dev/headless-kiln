package authormeshobservatory

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildMicroscopeAllPresets(t *testing.T) {
	presets := []MeshMicroscopePreset{
		MeshMicroscopeLab,
		MeshMicroscopeAntique,
		MeshMicroscopeStereo,
		MeshMicroscopeElectron,
		MeshMicroscopeSciFi,
	}
	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultMeshMicroscopeOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshMicroscope(opts)
			if err != nil {
				t.Fatalf("BuildMeshMicroscope(%s): %v", preset, err)
			}
			if rep.Preset != string(preset) {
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
			if math.Abs(rep.BoundsMax[1]-rep.Height) > 1e-3 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], rep.Height)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid index count %d", preset, pi, len(m.Indices))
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

func TestBuildMicroscopeOptions(t *testing.T) {
	// Slide toggle adds geometry.
	withSlide := DefaultMeshMicroscopeOptions()
	withSlide.Preset = MeshMicroscopeLab
	withSlide.Slide = true
	_, repWith, err := BuildMeshMicroscope(withSlide)
	if err != nil {
		t.Fatalf("with slide: %v", err)
	}
	noSlide := withSlide
	noSlide.Slide = false
	_, repNo, err := BuildMeshMicroscope(noSlide)
	if err != nil {
		t.Fatalf("without slide: %v", err)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected slide=true to add triangles: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}

	// More objectives adds geometry.
	obj2 := DefaultMeshMicroscopeOptions()
	obj2.Objectives = 2
	_, repObj2, err := BuildMeshMicroscope(obj2)
	if err != nil {
		t.Fatalf("objectives=2: %v", err)
	}
	obj6 := obj2
	obj6.Objectives = 6
	_, repObj6, err := BuildMeshMicroscope(obj6)
	if err != nil {
		t.Fatalf("objectives=6: %v", err)
	}
	if repObj6.Triangles <= repObj2.Triangles {
		t.Fatalf("expected 6 objectives > 2 objectives: tri6=%d tri2=%d", repObj6.Triangles, repObj2.Triangles)
	}

	// Height * Scale determines final vertical extent.
	scaled := DefaultMeshMicroscopeOptions()
	scaled.Preset = MeshMicroscopeStereo
	scaled.Height = 0.50
	scaled.Scale = 1.5
	scaled.ArmAngle = 18
	scaled.Segments = 32
	_, repScaled, err := BuildMeshMicroscope(scaled)
	if err != nil {
		t.Fatalf("scaled stereo: %v", err)
	}
	if math.Abs(repScaled.Height-0.75) > 1e-6 || math.Abs(repScaled.BoundsMax[1]-0.75) > 1e-3 {
		t.Fatalf("scaled height mismatch: rep.Height=%v boundsMax=%v", repScaled.Height, repScaled.BoundsMax)
	}

	coarse := scaled
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshMicroscope(coarse)
	if err != nil {
		t.Fatalf("coarse stereo: %v", err)
	}
	if repScaled.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d", repScaled.Triangles, repCoarse.Triangles)
	}
}

func TestBuildMicroscopeDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "micro_a.glb")
	outB := filepath.Join(dir, "micro_b.glb")
	outC := filepath.Join(dir, "micro_c.glb")

	opts := DefaultMeshMicroscopeOptions()
	opts.Preset = MeshMicroscopeLab
	opts.BodyColor = "#E6ECF2"
	opts.MetalColor = "#D0D8E0"
	opts.StageColor = "#1C2026"
	opts.GlassColor = "#9ED8F0"
	opts.LightColor = "#FFE8A8"
	opts.Seed = 42

	repA, err := WriteMeshMicroscopeGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshMicroscopeGLB A: %v", err)
	}
	repB, err := WriteMeshMicroscopeGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshMicroscopeGLB B: %v", err)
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
	if _, err := WriteMeshMicroscopeGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshMicroscopeGLB C: %v", err)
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

func TestBuildMicroscopeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshMicroscopeOptions)
	}{
		{"bad preset", func(o *MeshMicroscopeOptions) { o.Preset = "quantum" }},
		{"neg scale", func(o *MeshMicroscopeOptions) { o.Scale = -1 }},
		{"nan scale", func(o *MeshMicroscopeOptions) { o.Scale = math.NaN() }},
		{"neg height", func(o *MeshMicroscopeOptions) { o.Height = -0.2 }},
		{"inf height", func(o *MeshMicroscopeOptions) { o.Height = math.Inf(1) }},
		{"too many objectives", func(o *MeshMicroscopeOptions) { o.Objectives = 7 }},
		{"neg objectives", func(o *MeshMicroscopeOptions) { o.Objectives = -1 }},
		{"arm angle too high", func(o *MeshMicroscopeOptions) { o.ArmAngle = 45 }},
		{"arm angle too low", func(o *MeshMicroscopeOptions) { o.ArmAngle = -45 }},
		{"low segments", func(o *MeshMicroscopeOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshMicroscopeOptions) { o.Segments = 65 }},
		{"bad body color", func(o *MeshMicroscopeOptions) { o.BodyColor = "white" }},
		{"bad metal color", func(o *MeshMicroscopeOptions) { o.MetalColor = "#12345" }},
		{"bad stage color", func(o *MeshMicroscopeOptions) { o.StageColor = "#GGGGGG" }},
		{"bad glass color", func(o *MeshMicroscopeOptions) { o.GlassColor = "blue" }},
		{"bad light color", func(o *MeshMicroscopeOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshMicroscopeOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshMicroscope(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshMicroscopeGLB("   ", DefaultMeshMicroscopeOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
