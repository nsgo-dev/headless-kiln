package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildDrumkitAllPresets(t *testing.T) {
	presets := []string{"rock", "metal", "jazz", "electronic", "taiko"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshDrumkitOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshDrumkit(opts)
			if err != nil {
				t.Fatalf("BuildMeshDrumkit(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 multi-material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.6 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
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

func TestBuildDrumkitOptionsAndScaling(t *testing.T) {
	base := DefaultMeshDrumkitOptions()
	base.Preset = "rock"
	base.Throne = true
	_, repBase, err := BuildMeshDrumkit(base)
	if err != nil {
		t.Fatalf("base rock: %v", err)
	}

	noThrone := base
	noThrone.Throne = false
	_, repNoThrone, err := BuildMeshDrumkit(noThrone)
	if err != nil {
		t.Fatalf("no throne: %v", err)
	}
	if repBase.Triangles <= repNoThrone.Triangles {
		t.Fatalf("expected throne to add geometry: with=%d without=%d", repBase.Triangles, repNoThrone.Triangles)
	}

	morePieces := base
	morePieces.Toms = 5
	morePieces.Cymbals = 6
	_, repMore, err := BuildMeshDrumkit(morePieces)
	if err != nil {
		t.Fatalf("more pieces: %v", err)
	}
	if repMore.Triangles <= repBase.Triangles || repMore.Toms != 5 || repMore.Cymbals != 6 {
		t.Fatalf("expected more toms/cymbals to add geometry: more=%+v base=%+v", repMore, repBase)
	}

	scaled := base
	scaled.Scale = 1.5
	_, repScaled, err := BuildMeshDrumkit(scaled)
	if err != nil {
		t.Fatalf("scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repBase.BoundsMax[1]*1.5) > 1e-3 {
		t.Fatalf("scale mismatch: scaledY=%v want=%v", repScaled.BoundsMax[1], repBase.BoundsMax[1]*1.5)
	}

	coarse := base
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshDrumkit(coarse)
	if err != nil {
		t.Fatalf("coarse: %v", err)
	}
	if repBase.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg24=%d seg10=%d", repBase.Triangles, repCoarse.Triangles)
	}
}

func TestBuildDrumkitDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "kit_a.glb")
	outB := filepath.Join(dir, "kit_b.glb")
	outC := filepath.Join(dir, "kit_c.glb")

	opts := DefaultMeshDrumkitOptions()
	opts.Preset = "metal"
	opts.ShellColor = "#241838"
	opts.HeadColor = "#eceae2"
	opts.ChromeColor = "#d0d6dc"
	opts.CymbalColor = "#e0b648"
	opts.SeatColor = "#141418"
	opts.Seed = 42

	repA, err := WriteMeshDrumkitGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshDrumkitGLB A: %v", err)
	}
	repB, err := WriteMeshDrumkitGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshDrumkitGLB B: %v", err)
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
	if _, err := WriteMeshDrumkitGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshDrumkitGLB C: %v", err)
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

func TestBuildDrumkitValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshDrumkitOptions)
	}{
		{"bad preset", func(o *MeshDrumkitOptions) { o.Preset = "orchestra" }},
		{"zero scale", func(o *MeshDrumkitOptions) { o.Scale = 0 }},
		{"neg scale", func(o *MeshDrumkitOptions) { o.Scale = -1 }},
		{"nan scale", func(o *MeshDrumkitOptions) { o.Scale = math.NaN() }},
		{"neg bass radius", func(o *MeshDrumkitOptions) { o.BassRadius = -0.2 }},
		{"tiny bass radius", func(o *MeshDrumkitOptions) { o.BassRadius = 0.02 }},
		{"huge bass radius", func(o *MeshDrumkitOptions) { o.BassRadius = 1.5 }},
		{"neg toms", func(o *MeshDrumkitOptions) { o.Toms = -1 }},
		{"too many toms", func(o *MeshDrumkitOptions) { o.Toms = 9 }},
		{"neg cymbals", func(o *MeshDrumkitOptions) { o.Cymbals = -1 }},
		{"too many cymbals", func(o *MeshDrumkitOptions) { o.Cymbals = 9 }},
		{"low segments", func(o *MeshDrumkitOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshDrumkitOptions) { o.Segments = 49 }},
		{"bad shell color", func(o *MeshDrumkitOptions) { o.ShellColor = "crimson" }},
		{"bad head color", func(o *MeshDrumkitOptions) { o.HeadColor = "#12345" }},
		{"bad chrome color", func(o *MeshDrumkitOptions) { o.ChromeColor = "#zzzzzz" }},
		{"bad cymbal color", func(o *MeshDrumkitOptions) { o.CymbalColor = "gold" }},
		{"bad seat color", func(o *MeshDrumkitOptions) { o.SeatColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDrumkitOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshDrumkit(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshDrumkitGLB("   ", DefaultMeshDrumkitOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
