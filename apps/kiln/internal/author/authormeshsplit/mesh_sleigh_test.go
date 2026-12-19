package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildSleighAllPresets(t *testing.T) {
	for _, preset := range MeshSleighPresets() {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshSleighOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshSleigh(opts)
			if err != nil {
				t.Fatalf("BuildMeshSleigh(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 material submeshes for %s, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			spanY := rep.BoundsMax[1] - rep.BoundsMin[1]
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if spanX <= 0.3 || spanY <= 0.3 || spanZ <= 0.8 {
				t.Fatalf("%s degenerate bounds: span=(%.3f, %.3f, %.3f)", preset, spanX, spanY, spanZ)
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

func TestBuildSleighOptionsBehavior(t *testing.T) {
	base := DefaultMeshSleighOptions()
	base.Preset = MeshSleighPresetHoliday
	_, repBase, err := BuildMeshSleigh(base)
	if err != nil {
		t.Fatalf("base holiday: %v", err)
	}

	noCargo := base
	noCargo.Cargo = false
	_, repNoCargo, err := BuildMeshSleigh(noCargo)
	if err != nil {
		t.Fatalf("no cargo: %v", err)
	}
	if repNoCargo.Triangles >= repBase.Triangles || repNoCargo.Submeshes >= repBase.Submeshes {
		t.Fatalf("expected cargo=false to reduce tris and submeshes: base=(%d,%d) noCargo=(%d,%d)",
			repBase.Triangles, repBase.Submeshes, repNoCargo.Triangles, repNoCargo.Submeshes)
	}

	noLanterns := base
	noLanterns.Lanterns = false
	_, repNoLanterns, err := BuildMeshSleigh(noLanterns)
	if err != nil {
		t.Fatalf("no lanterns: %v", err)
	}
	if repNoLanterns.Triangles >= repBase.Triangles || repNoLanterns.Submeshes >= repBase.Submeshes {
		t.Fatalf("expected lanterns=false to reduce tris and submeshes: base=(%d,%d) noLanterns=(%d,%d)",
			repBase.Triangles, repBase.Submeshes, repNoLanterns.Triangles, repNoLanterns.Submeshes)
	}

	flatCurl := base
	flatCurl.RunnerCurl = 0.0
	_, repFlat, err := BuildMeshSleigh(flatCurl)
	if err != nil {
		t.Fatalf("flat runner curl: %v", err)
	}
	if repFlat.Triangles >= repBase.Triangles {
		t.Fatalf("expected runnerCurl=0 to use fewer runner triangles than curl=1: flat=%d curled=%d",
			repFlat.Triangles, repBase.Triangles)
	}

	fine := base
	fine.Segments = 36
	coarse := base
	coarse.Segments = 10
	_, repFine, err := BuildMeshSleigh(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	_, repCoarse, err := BuildMeshSleigh(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: fine=%d coarse=%d",
			repFine.Triangles, repCoarse.Triangles)
	}

	scaled := base
	scaled.Length = 4.2
	scaled.Width = 1.9
	scaled.Height = 1.8
	_, repScaled, err := BuildMeshSleigh(scaled)
	if err != nil {
		t.Fatalf("scaled sleigh: %v", err)
	}
	if repScaled.BoundsMax[2]-repScaled.BoundsMin[2] <= repBase.BoundsMax[2]-repBase.BoundsMin[2] {
		t.Fatalf("expected larger length to increase Z span: scaled=%v base=%v", repScaled.BoundsMax, repBase.BoundsMax)
	}
}

func TestBuildSleighDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "sleigh_a.glb")
	outB := filepath.Join(dir, "sleigh_b.glb")
	outC := filepath.Join(dir, "sleigh_c.glb")

	opts := DefaultMeshSleighOptions()
	opts.Preset = MeshSleighPresetIceQueen
	opts.BodyColor = "#7ad4ff"
	opts.TrimColor = "#e0eef8"
	opts.RunnerColor = "#c8dcf0"
	opts.SeatColor = "#243f70"
	opts.LightColor = "#38f5ff"
	opts.Seed = 42

	repA, err := WriteMeshSleighGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSleighGLB A: %v", err)
	}
	repB, err := WriteMeshSleighGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSleighGLB B: %v", err)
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
	if _, err := WriteMeshSleighGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSleighGLB C: %v", err)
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
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildSleighValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshSleighOptions)
	}{
		{"bad preset", func(o *MeshSleighOptions) { o.Preset = "toboggan" }},
		{"low length", func(o *MeshSleighOptions) { o.Length = 0.5 }},
		{"high length", func(o *MeshSleighOptions) { o.Length = 9.0 }},
		{"nan length", func(o *MeshSleighOptions) { o.Length = math.NaN() }},
		{"low width", func(o *MeshSleighOptions) { o.Width = 0.2 }},
		{"high width", func(o *MeshSleighOptions) { o.Width = 4.0 }},
		{"low height", func(o *MeshSleighOptions) { o.Height = 0.1 }},
		{"high height", func(o *MeshSleighOptions) { o.Height = 5.0 }},
		{"neg runner curl", func(o *MeshSleighOptions) { o.RunnerCurl = -0.1 }},
		{"high runner curl", func(o *MeshSleighOptions) { o.RunnerCurl = 2.0 }},
		{"low segments", func(o *MeshSleighOptions) { o.Segments = 4 }},
		{"high segments", func(o *MeshSleighOptions) { o.Segments = 64 }},
		{"bad body color", func(o *MeshSleighOptions) { o.BodyColor = "crimson" }},
		{"bad trim color", func(o *MeshSleighOptions) { o.TrimColor = "#12345" }},
		{"bad runner color", func(o *MeshSleighOptions) { o.RunnerColor = "zzzzzz" }},
		{"bad seat color", func(o *MeshSleighOptions) { o.SeatColor = "#12" }},
		{"bad light color", func(o *MeshSleighOptions) { o.LightColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSleighOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshSleigh(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSleighGLB("   ", DefaultMeshSleighOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
