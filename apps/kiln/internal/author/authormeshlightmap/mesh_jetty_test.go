package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildJettyAllPresets(t *testing.T) {
	presets := []string{"breakwater", "marsh", "tetrapod", "tropical", "pontoon"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshJettyOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshJetty(opts)
			if err != nil {
				t.Fatalf("BuildMeshJetty(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 3 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >= 3 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height-1e-3 {
				t.Fatalf("%s height too short: boundsMax.Y=%v, want >= %v", preset, rep.BoundsMax[1], opts.Height)
			}
			if rep.BoundsMax[2]-rep.BoundsMin[2] < opts.Length*0.95 {
				t.Fatalf("%s length span too short: z=[%v, %v], want >= %v", preset, rep.BoundsMin[2], rep.BoundsMax[2], opts.Length*0.95)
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
				t.Fatalf("%s expected emissive light material when lanterns=%d", preset, opts.Lanterns)
			}
		})
	}
}

func TestBuildJettyParameters(t *testing.T) {
	// ArmorCount scales geometry on breakwater and tetrapod.
	for _, preset := range []string{"breakwater", "tetrapod"} {
		low := DefaultMeshJettyOptions()
		low.Preset = preset
		low.ArmorCount = 4
		_, repLow, err := BuildMeshJetty(low)
		if err != nil {
			t.Fatalf("%s low armor: %v", preset, err)
		}

		high := low
		high.ArmorCount = 32
		_, repHigh, err := BuildMeshJetty(high)
		if err != nil {
			t.Fatalf("%s high armor: %v", preset, err)
		}
		if repHigh.Triangles <= repLow.Triangles {
			t.Fatalf("%s expected more armor to yield more triangles: high=%d low=%d", preset, repHigh.Triangles, repLow.Triangles)
		}
	}

	// Lanterns=0 removes emissive light submesh.
	noLights := DefaultMeshJettyOptions()
	noLights.Preset = "tropical"
	noLights.Lanterns = 0
	builtNo, repNo, err := BuildMeshJetty(noLights)
	if err != nil {
		t.Fatalf("tropical no lanterns: %v", err)
	}
	for _, p := range builtNo.Drawables[0].Parts {
		if p.Material.Name == "jetty_light" {
			t.Fatalf("expected no jetty_light submesh when lanterns=0")
		}
	}

	withLights := noLights
	withLights.Lanterns = 6
	_, repWith, err := BuildMeshJetty(withLights)
	if err != nil {
		t.Fatalf("tropical with lanterns: %v", err)
	}
	if repWith.Submeshes <= repNo.Submeshes || repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected lanterns to add submesh and triangles: with=(%d,%d) no=(%d,%d)",
			repWith.Submeshes, repWith.Triangles, repNo.Submeshes, repNo.Triangles)
	}

	// Segments increases radial smoothness / triangle count.
	coarse := DefaultMeshJettyOptions()
	coarse.Preset = "pontoon"
	coarse.Segments = 6
	_, repCoarse, err := BuildMeshJetty(coarse)
	if err != nil {
		t.Fatalf("coarse pontoon: %v", err)
	}
	fine := coarse
	fine.Segments = 24
	_, repFine, err := BuildMeshJetty(fine)
	if err != nil {
		t.Fatalf("fine pontoon: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: fine=%d coarse=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildJettyDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "jetty_a.glb")
	outB := filepath.Join(dir, "jetty_b.glb")
	outC := filepath.Join(dir, "jetty_c.glb")

	opts := DefaultMeshJettyOptions()
	opts.Preset = "breakwater"
	opts.Length = 22.0
	opts.Width = 4.2
	opts.Height = 2.6
	opts.ArmorCount = 28
	opts.Lanterns = 5
	opts.StoneColor = "#6f736e"
	opts.ConcreteColor = "#a8a49c"
	opts.MetalColor = "#3f464c"
	opts.LightColor = "#ffaa44"
	opts.Seed = 42

	repA, err := WriteMeshJettyGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshJettyGLB A: %v", err)
	}
	repB, err := WriteMeshJettyGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshJettyGLB B: %v", err)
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
	if _, err := WriteMeshJettyGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshJettyGLB C: %v", err)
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

func TestBuildJettyValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshJettyOptions)
	}{
		{"bad preset", func(o *MeshJettyOptions) { o.Preset = "marina" }},
		{"short length", func(o *MeshJettyOptions) { o.Length = 2.0 }},
		{"huge length", func(o *MeshJettyOptions) { o.Length = 200.0 }},
		{"nan length", func(o *MeshJettyOptions) { o.Length = math.NaN() }},
		{"narrow width", func(o *MeshJettyOptions) { o.Width = 0.5 }},
		{"wide width", func(o *MeshJettyOptions) { o.Width = 30.0 }},
		{"low height", func(o *MeshJettyOptions) { o.Height = 0.2 }},
		{"tall height", func(o *MeshJettyOptions) { o.Height = 20.0 }},
		{"neg armor", func(o *MeshJettyOptions) { o.ArmorCount = -1 }},
		{"high armor", func(o *MeshJettyOptions) { o.ArmorCount = 201 }},
		{"neg lanterns", func(o *MeshJettyOptions) { o.Lanterns = -1 }},
		{"high lanterns", func(o *MeshJettyOptions) { o.Lanterns = 41 }},
		{"low segments", func(o *MeshJettyOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshJettyOptions) { o.Segments = 33 }},
		{"bad stone color", func(o *MeshJettyOptions) { o.StoneColor = "gray" }},
		{"bad wood color", func(o *MeshJettyOptions) { o.WoodColor = "#12345" }},
		{"bad concrete color", func(o *MeshJettyOptions) { o.ConcreteColor = "#zzzzzz" }},
		{"bad metal color", func(o *MeshJettyOptions) { o.MetalColor = "123456" }},
		{"bad light color", func(o *MeshJettyOptions) { o.LightColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshJettyOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshJetty(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshJettyGLB("   ", DefaultMeshJettyOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
