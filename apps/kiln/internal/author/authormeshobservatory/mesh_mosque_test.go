package authormeshobservatory

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildMosqueAllPresets(t *testing.T) {
	presets := []string{"ottoman", "persian", "moorish", "mughal", "sahel"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshMosqueOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshMosque(opts)
			if err != nil {
				t.Fatalf("BuildMeshMosque(%s): %v", preset, err)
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
			if rep.BoundsMax[1] <= opts.HallHeight {
				t.Fatalf("%s height too small: boundsMax.Y=%v, hallHeight=%v", preset, rep.BoundsMax[1], opts.HallHeight)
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
				for i, p := range m.Positions {
					if !mmsqIsFinite(float64(p.X)) || !mmsqIsFinite(float64(p.Y)) || !mmsqIsFinite(float64(p.Z)) {
						t.Fatalf("%s part %d position[%d] non-finite: %v", preset, pi, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if !mmsqIsFinite(float64(uv.X)) || !mmsqIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestBuildMosqueMinaretsAndSegmentsOptions(t *testing.T) {
	four := DefaultMeshMosqueOptions()
	four.Preset = "ottoman"
	four.Minarets = 4
	_, repFour, err := BuildMeshMosque(four)
	if err != nil {
		t.Fatalf("4 minarets: %v", err)
	}

	none := four
	none.Minarets = 0
	_, repNone, err := BuildMeshMosque(none)
	if err != nil {
		t.Fatalf("0 minarets: %v", err)
	}
	if repFour.Triangles <= repNone.Triangles || repFour.Vertices <= repNone.Vertices {
		t.Fatalf("expected minarets to add geometry: 4=(%d,%d) 0=(%d,%d)",
			repFour.Vertices, repFour.Triangles, repNone.Vertices, repNone.Triangles)
	}

	fine := DefaultMeshMosqueOptions()
	fine.Preset = "mughal"
	fine.Segments = 32
	_, repFine, err := BuildMeshMosque(fine)
	if err != nil {
		t.Fatalf("fine mughal: %v", err)
	}

	coarse := fine
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshMosque(coarse)
	if err != nil {
		t.Fatalf("coarse mughal: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildMosqueDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "mosque_a.glb")
	outB := filepath.Join(dir, "mosque_b.glb")
	outC := filepath.Join(dir, "mosque_c.glb")

	opts := DefaultMeshMosqueOptions()
	opts.Preset = "persian"
	opts.Width = 18.0
	opts.Depth = 16.0
	opts.HallHeight = 9.0
	opts.DomeRadius = 5.0
	opts.Minarets = 2
	opts.MinaretHeight = 24.0
	opts.WallColor = "#d8c098"
	opts.DomeColor = "#1ca2ac"
	opts.TileColor = "#1a4a8a"
	opts.GoldColor = "#e0b034"
	opts.TrimColor = "#5a3c26"
	opts.Seed = 42

	repA, err := WriteMeshMosqueGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshMosqueGLB A: %v", err)
	}
	repB, err := WriteMeshMosqueGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshMosqueGLB B: %v", err)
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
	if _, err := WriteMeshMosqueGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshMosqueGLB C: %v", err)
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

func TestBuildMosqueValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshMosqueOptions)
	}{
		{"bad preset", func(o *MeshMosqueOptions) { o.Preset = "cathedral" }},
		{"zero width", func(o *MeshMosqueOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshMosqueOptions) { o.Depth = -4 }},
		{"nan hall height", func(o *MeshMosqueOptions) { o.HallHeight = math.NaN() }},
		{"inf dome radius", func(o *MeshMosqueOptions) { o.DomeRadius = math.Inf(1) }},
		{"neg minarets", func(o *MeshMosqueOptions) { o.Minarets = -1 }},
		{"too many minarets", func(o *MeshMosqueOptions) { o.Minarets = 5 }},
		{"zero minaret height", func(o *MeshMosqueOptions) { o.MinaretHeight = 0 }},
		{"low segments", func(o *MeshMosqueOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshMosqueOptions) { o.Segments = 49 }},
		{"bad wall color", func(o *MeshMosqueOptions) { o.WallColor = "beige" }},
		{"bad dome color", func(o *MeshMosqueOptions) { o.DomeColor = "#12345" }},
		{"bad tile color", func(o *MeshMosqueOptions) { o.TileColor = "#zzzzzz" }},
		{"bad gold color", func(o *MeshMosqueOptions) { o.GoldColor = "gold" }},
		{"bad trim color", func(o *MeshMosqueOptions) { o.TrimColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshMosqueOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshMosque(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshMosqueGLB("   ", DefaultMeshMosqueOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
