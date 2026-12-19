package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildPolicecarAllPresets(t *testing.T) {
	presets := []string{"cruiser", "suv", "swat", "pursuit", "spinner"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshPolicecarOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshPolicecar(opts)
			if err != nil {
				t.Fatalf("BuildMeshPolicecar(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 8 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 8 {
				t.Fatalf("expected 8 multi-material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.Height*0.95 {
				t.Fatalf("%s height too small: boundsMax.Y=%v, want >= %v", preset, rep.BoundsMax[1], rep.Height*0.95)
			}
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if spanZ < rep.Length*0.85 {
				t.Fatalf("%s length span too small: spanZ=%v, want >= %v", preset, spanZ, rep.Length*0.85)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if spanX < rep.Width*0.85 {
				t.Fatalf("%s width span too small: spanX=%v, want >= %v", preset, spanX, rep.Width*0.85)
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

func TestBuildPolicecarOptionsEffect(t *testing.T) {
	base := DefaultMeshPolicecarOptions()
	base.Preset = "cruiser"
	base.PushBar = true
	base.Antennas = 2
	_, repWith, err := BuildMeshPolicecar(base)
	if err != nil {
		t.Fatalf("with push-bar and antennas: %v", err)
	}

	noPush := base
	noPush.PushBar = false
	_, repNoPush, err := BuildMeshPolicecar(noPush)
	if err != nil {
		t.Fatalf("without push-bar: %v", err)
	}
	if repWith.Triangles <= repNoPush.Triangles {
		t.Fatalf("expected push-bar to add triangles: with=%d without=%d", repWith.Triangles, repNoPush.Triangles)
	}

	noAnt := base
	noAnt.Antennas = 0
	_, repNoAnt, err := BuildMeshPolicecar(noAnt)
	if err != nil {
		t.Fatalf("without antennas: %v", err)
	}
	if repWith.Triangles <= repNoAnt.Triangles {
		t.Fatalf("expected antennas to add triangles: with=%d without=%d", repWith.Triangles, repNoAnt.Triangles)
	}

	hiSeg := base
	hiSeg.Segments = 36
	_, repHi, err := BuildMeshPolicecar(hiSeg)
	if err != nil {
		t.Fatalf("high segments: %v", err)
	}
	loSeg := base
	loSeg.Segments = 10
	_, repLo, err := BuildMeshPolicecar(loSeg)
	if err != nil {
		t.Fatalf("low segments: %v", err)
	}
	if repHi.Triangles <= repLo.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: seg36=%d seg10=%d", repHi.Triangles, repLo.Triangles)
	}

	// Custom dimensions override preset defaults.
	custom := DefaultMeshPolicecarOptions()
	custom.Preset = "suv"
	custom.Length = 5.60
	custom.Width = 2.20
	custom.Height = 2.10
	custom.WheelRadius = 0.45
	_, repCustom, err := BuildMeshPolicecar(custom)
	if err != nil {
		t.Fatalf("custom dimensions: %v", err)
	}
	if repCustom.Length != 5.60 || repCustom.Width != 2.20 || repCustom.Height != 2.10 || repCustom.WheelRadius != 0.45 {
		t.Fatalf("custom dimensions not preserved: %+v", repCustom)
	}
}

func TestBuildPolicecarDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "police_a.glb")
	outB := filepath.Join(dir, "police_b.glb")
	outC := filepath.Join(dir, "police_c.glb")

	opts := DefaultMeshPolicecarOptions()
	opts.Preset = "swat"
	opts.PrimaryColor = "#1a2840"
	opts.SecondaryColor = "#34445a"
	opts.TrimColor = "#20242a"
	opts.TireColor = "#121316"
	opts.RedLightColor = "#ff2028"
	opts.BlueLightColor = "#1474ff"
	opts.Seed = 42

	repA, err := WriteMeshPolicecarGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshPolicecarGLB A: %v", err)
	}
	repB, err := WriteMeshPolicecarGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshPolicecarGLB B: %v", err)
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
	if _, err := WriteMeshPolicecarGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshPolicecarGLB C: %v", err)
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
	if len(g.Materials) != 8 {
		t.Fatalf("expected 8 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildPolicecarValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshPolicecarOptions)
	}{
		{"bad preset", func(o *MeshPolicecarOptions) { o.Preset = "firetruck" }},
		{"neg length", func(o *MeshPolicecarOptions) { o.Length = -1 }},
		{"nan length", func(o *MeshPolicecarOptions) { o.Length = math.NaN() }},
		{"neg width", func(o *MeshPolicecarOptions) { o.Width = -0.5 }},
		{"inf height", func(o *MeshPolicecarOptions) { o.Height = math.Inf(1) }},
		{"neg wheel radius", func(o *MeshPolicecarOptions) { o.WheelRadius = -0.2 }},
		{"oversized wheel radius", func(o *MeshPolicecarOptions) { o.WheelRadius = 1.2 }},
		{"neg antennas", func(o *MeshPolicecarOptions) { o.Antennas = -1 }},
		{"too many antennas", func(o *MeshPolicecarOptions) { o.Antennas = 7 }},
		{"low segments", func(o *MeshPolicecarOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshPolicecarOptions) { o.Segments = 65 }},
		{"bad primary color", func(o *MeshPolicecarOptions) { o.PrimaryColor = "black" }},
		{"bad secondary color", func(o *MeshPolicecarOptions) { o.SecondaryColor = "#12345" }},
		{"bad trim color", func(o *MeshPolicecarOptions) { o.TrimColor = "#zzzzzz" }},
		{"bad tire color", func(o *MeshPolicecarOptions) { o.TireColor = "#12" }},
		{"bad red light color", func(o *MeshPolicecarOptions) { o.RedLightColor = "red" }},
		{"bad blue light color", func(o *MeshPolicecarOptions) { o.BlueLightColor = "blue" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPolicecarOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshPolicecar(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPolicecarGLB("   ", DefaultMeshPolicecarOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
