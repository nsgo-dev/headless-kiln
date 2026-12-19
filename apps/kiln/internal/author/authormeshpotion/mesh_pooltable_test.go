package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildPooltableAllPresets(t *testing.T) {
	presets := []string{"classic", "snooker", "barbox", "modern", "carom"}
	lengths := map[string]float64{}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshPooltableOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshPooltable(opts)
			if err != nil {
				t.Fatalf("BuildMeshPooltable(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >= 4 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.Height-1e-3 {
				t.Fatalf("%s height too low: boundsMax.Y=%v, want >= %v", preset, rep.BoundsMax[1], rep.Height)
			}
			lengths[preset] = rep.Length

			hasPocketMat := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "pooltable_pocket" {
					hasPocketMat = true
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

			if preset == "carom" && hasPocketMat {
				t.Fatalf("carom preset must be pocketless, but found pooltable_pocket material")
			}
			if preset != "carom" && !hasPocketMat {
				t.Fatalf("%s preset expected pooltable_pocket material", preset)
			}
		})
	}

	if lengths["snooker"] <= lengths["classic"] {
		t.Fatalf("expected snooker table (%.2fm) to be longer than classic (%.2fm)", lengths["snooker"], lengths["classic"])
	}
	if lengths["barbox"] >= lengths["classic"] {
		t.Fatalf("expected barbox table (%.2fm) to be shorter than classic (%.2fm)", lengths["barbox"], lengths["classic"])
	}
}

func TestBuildPooltableOptions(t *testing.T) {
	full := DefaultMeshPooltableOptions()
	full.Preset = "classic"
	_, repFull, err := BuildMeshPooltable(full)
	if err != nil {
		t.Fatalf("full classic: %v", err)
	}

	noBalls := full
	noBalls.Balls = false
	_, repNoBalls, err := BuildMeshPooltable(noBalls)
	if err != nil {
		t.Fatalf("no balls: %v", err)
	}
	if repFull.Triangles <= repNoBalls.Triangles {
		t.Fatalf("expected balls to add triangles: with=%d without=%d", repFull.Triangles, repNoBalls.Triangles)
	}

	noCues := full
	noCues.Cues = false
	_, repNoCues, err := BuildMeshPooltable(noCues)
	if err != nil {
		t.Fatalf("no cues: %v", err)
	}
	if repFull.Triangles <= repNoCues.Triangles {
		t.Fatalf("expected cues to add triangles: with=%d without=%d", repFull.Triangles, repNoCues.Triangles)
	}

	noRack := full
	noRack.Rack = false
	_, repNoRack, err := BuildMeshPooltable(noRack)
	if err != nil {
		t.Fatalf("no rack: %v", err)
	}
	if repFull.Triangles <= repNoRack.Triangles {
		t.Fatalf("expected rack to add triangles: with=%d without=%d", repFull.Triangles, repNoRack.Triangles)
	}

	custom := DefaultMeshPooltableOptions()
	custom.Preset = "modern"
	custom.Length = 3.10
	custom.Width = 1.65
	custom.Height = 0.84
	custom.Segments = 28
	_, repCustom, err := BuildMeshPooltable(custom)
	if err != nil {
		t.Fatalf("custom modern: %v", err)
	}
	if math.Abs(repCustom.Length-3.10) > 1e-6 || math.Abs(repCustom.Width-1.65) > 1e-6 || math.Abs(repCustom.Height-0.84) > 1e-6 {
		t.Fatalf("custom dimensions mismatch: %+v", repCustom)
	}

	coarse := custom
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshPooltable(coarse)
	if err != nil {
		t.Fatalf("coarse modern: %v", err)
	}
	if repCustom.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg28=%d seg8=%d", repCustom.Triangles, repCoarse.Triangles)
	}
}

func TestBuildPooltableDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "pool_a.glb")
	outB := filepath.Join(dir, "pool_b.glb")
	outC := filepath.Join(dir, "pool_c.glb")

	opts := DefaultMeshPooltableOptions()
	opts.Preset = "barbox"
	opts.WoodColor = "#3d2419"
	opts.FeltColor = "#1a6e3c"
	opts.BrassColor = "#ccd4dc"
	opts.CueColor = "#d9b484"
	opts.PocketColor = "#1b1d22"
	opts.Seed = 42

	repA, err := WriteMeshPooltableGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshPooltableGLB A: %v", err)
	}
	repB, err := WriteMeshPooltableGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshPooltableGLB B: %v", err)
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
	if _, err := WriteMeshPooltableGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshPooltableGLB C: %v", err)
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

func TestBuildPooltableValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshPooltableOptions)
	}{
		{"bad preset", func(o *MeshPooltableOptions) { o.Preset = "airhockey" }},
		{"neg length", func(o *MeshPooltableOptions) { o.Length = -1.0 }},
		{"nan length", func(o *MeshPooltableOptions) { o.Length = math.NaN() }},
		{"neg width", func(o *MeshPooltableOptions) { o.Width = -0.5 }},
		{"inf width", func(o *MeshPooltableOptions) { o.Width = math.Inf(1) }},
		{"neg height", func(o *MeshPooltableOptions) { o.Height = -0.2 }},
		{"low segments", func(o *MeshPooltableOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshPooltableOptions) { o.Segments = 49 }},
		{"bad wood color", func(o *MeshPooltableOptions) { o.WoodColor = "mahogany" }},
		{"bad felt color", func(o *MeshPooltableOptions) { o.FeltColor = "#12345" }},
		{"bad brass color", func(o *MeshPooltableOptions) { o.BrassColor = "#zzzzzz" }},
		{"bad cue color", func(o *MeshPooltableOptions) { o.CueColor = "tan" }},
		{"bad pocket color", func(o *MeshPooltableOptions) { o.PocketColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPooltableOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshPooltable(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPooltableGLB("   ", DefaultMeshPooltableOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
