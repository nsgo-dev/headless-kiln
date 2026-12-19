package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildPrisonAllPresets(t *testing.T) {
	presets := []string{"compound", "cellblock", "alcatraz", "sheriff", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshPrisonOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshPrison(opts)
			if err != nil {
				t.Fatalf("BuildMeshPrison(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-3 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], opts.Height)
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

func TestBuildPrisonParameterScaling(t *testing.T) {
	base := DefaultMeshPrisonOptions()
	base.Preset = "compound"
	base.Towers = 0
	_, repNoTowers, err := BuildMeshPrison(base)
	if err != nil {
		t.Fatalf("compound towers=0: %v", err)
	}

	withTowers := base
	withTowers.Towers = 4
	_, repWithTowers, err := BuildMeshPrison(withTowers)
	if err != nil {
		t.Fatalf("compound towers=4: %v", err)
	}
	if repWithTowers.Triangles <= repNoTowers.Triangles {
		t.Fatalf("expected towers to add triangles: towers4=%d towers0=%d", repWithTowers.Triangles, repNoTowers.Triangles)
	}

	cbSmall := DefaultMeshPrisonOptions()
	cbSmall.Preset = "cellblock"
	cbSmall.Cells = 3
	cbSmall.Tiers = 1
	_, repSmall, err := BuildMeshPrison(cbSmall)
	if err != nil {
		t.Fatalf("cellblock small: %v", err)
	}

	cbLarge := cbSmall
	cbLarge.Cells = 8
	cbLarge.Tiers = 3
	cbLarge.Height = 11.5
	_, repLarge, err := BuildMeshPrison(cbLarge)
	if err != nil {
		t.Fatalf("cellblock large: %v", err)
	}
	if repLarge.Triangles <= repSmall.Triangles {
		t.Fatalf("expected more cells/tiers to yield more triangles: large=%d small=%d", repLarge.Triangles, repSmall.Triangles)
	}
	if math.Abs(repLarge.BoundsMax[1]-11.5) > 1e-3 {
		t.Fatalf("cellblock height mismatch: maxY=%v want 11.5", repLarge.BoundsMax[1])
	}

	scifiCoarse := DefaultMeshPrisonOptions()
	scifiCoarse.Preset = "scifi"
	scifiCoarse.Segments = 8
	_, repCoarse, err := BuildMeshPrison(scifiCoarse)
	if err != nil {
		t.Fatalf("scifi coarse: %v", err)
	}
	scifiFine := scifiCoarse
	scifiFine.Segments = 24
	_, repFine, err := BuildMeshPrison(scifiFine)
	if err != nil {
		t.Fatalf("scifi fine: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg24=%d seg8=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildPrisonDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "prison_a.glb")
	outB := filepath.Join(dir, "prison_b.glb")
	outC := filepath.Join(dir, "prison_c.glb")

	opts := DefaultMeshPrisonOptions()
	opts.Preset = "compound"
	opts.ConcreteColor = "#7f827d"
	opts.SteelColor = "#2a2f35"
	opts.WireColor = "#9aa2aa"
	opts.GlassColor = "#29465a"
	opts.LightColor = "#ffaa44"
	opts.Seed = 42

	repA, err := WriteMeshPrisonGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshPrisonGLB A: %v", err)
	}
	repB, err := WriteMeshPrisonGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshPrisonGLB B: %v", err)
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
	if _, err := WriteMeshPrisonGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshPrisonGLB C: %v", err)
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

func TestBuildPrisonValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshPrisonOptions)
	}{
		{"bad preset", func(o *MeshPrisonOptions) { o.Preset = "dungeon" }},
		{"zero length", func(o *MeshPrisonOptions) { o.Length = 0 }},
		{"neg length", func(o *MeshPrisonOptions) { o.Length = -10 }},
		{"nan length", func(o *MeshPrisonOptions) { o.Length = math.NaN() }},
		{"zero width", func(o *MeshPrisonOptions) { o.Width = 0 }},
		{"inf width", func(o *MeshPrisonOptions) { o.Width = math.Inf(1) }},
		{"zero height", func(o *MeshPrisonOptions) { o.Height = 0 }},
		{"neg height", func(o *MeshPrisonOptions) { o.Height = -2 }},
		{"low cells", func(o *MeshPrisonOptions) { o.Cells = 0 }},
		{"high cells", func(o *MeshPrisonOptions) { o.Cells = 25 }},
		{"low tiers", func(o *MeshPrisonOptions) { o.Tiers = 0 }},
		{"high tiers", func(o *MeshPrisonOptions) { o.Tiers = 5 }},
		{"low towers", func(o *MeshPrisonOptions) { o.Towers = -1 }},
		{"high towers", func(o *MeshPrisonOptions) { o.Towers = 9 }},
		{"low segments", func(o *MeshPrisonOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshPrisonOptions) { o.Segments = 49 }},
		{"bad concrete color", func(o *MeshPrisonOptions) { o.ConcreteColor = "gray" }},
		{"bad steel color", func(o *MeshPrisonOptions) { o.SteelColor = "#12345" }},
		{"bad wire color", func(o *MeshPrisonOptions) { o.WireColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshPrisonOptions) { o.GlassColor = "blue" }},
		{"bad light color", func(o *MeshPrisonOptions) { o.LightColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPrisonOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshPrison(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPrisonGLB("   ", DefaultMeshPrisonOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
