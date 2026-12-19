package authormeshchest

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCatwalkAllPresets(t *testing.T) {
	presets := []string{"straight", "junction", "suspended", "refinery", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCatwalkOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCatwalk(opts)
			if err != nil {
				t.Fatalf("BuildMeshCatwalk(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 4 {
				t.Fatalf("expected 4 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}

			if preset == "suspended" {
				if rep.BoundsMin[1] <= 0.5 {
					t.Fatalf("suspended catwalk should hang above ground: boundsMin=%v", rep.BoundsMin)
				}
				if rep.BoundsMax[1] <= opts.DeckHeight+opts.RailHeight+0.5 {
					t.Fatalf("suspended catwalk should have ceiling rods above rail: boundsMax=%v", rep.BoundsMax)
				}
			} else {
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
				}
				if rep.BoundsMax[1] < opts.DeckHeight+opts.RailHeight-1e-3 {
					t.Fatalf("%s top below deck+rail: boundsMax.Y=%v", preset, rep.BoundsMax[1])
				}
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d (%s) is empty", preset, pi, part.Material.Name)
				}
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
				em := part.Material.Emissive
				if em.X > 0 || em.Y > 0 || em.Z > 0 {
					foundEmissive = true
				}
			}
			if !foundEmissive {
				t.Fatalf("%s expected emissive accent material", preset)
			}
		})
	}
}

func TestBuildCatwalkOptionsToggleGeometry(t *testing.T) {
	base := DefaultMeshCatwalkOptions()
	base.Preset = "straight"
	_, repBase, err := BuildMeshCatwalk(base)
	if err != nil {
		t.Fatalf("base straight: %v", err)
	}

	withStairs := base
	withStairs.Stairs = true
	_, repStairs, err := BuildMeshCatwalk(withStairs)
	if err != nil {
		t.Fatalf("straight with stairs: %v", err)
	}
	if repStairs.Triangles <= repBase.Triangles {
		t.Fatalf("expected stairs to add triangles: with=%d without=%d", repStairs.Triangles, repBase.Triangles)
	}

	withLadder := base
	withLadder.Ladder = true
	_, repLadder, err := BuildMeshCatwalk(withLadder)
	if err != nil {
		t.Fatalf("straight with ladder: %v", err)
	}
	if repLadder.Triangles <= repBase.Triangles {
		t.Fatalf("expected ladder to add triangles: with=%d without=%d", repLadder.Triangles, repBase.Triangles)
	}

	moreBays := base
	moreBays.Bays = 6
	moreBays.Length = 7.5
	_, repMoreBays, err := BuildMeshCatwalk(moreBays)
	if err != nil {
		t.Fatalf("straight more bays: %v", err)
	}
	if repMoreBays.Triangles <= repBase.Triangles {
		t.Fatalf("expected more bays to add triangles: bays6=%d bays3=%d", repMoreBays.Triangles, repBase.Triangles)
	}

	highSeg := base
	highSeg.Segments = 24
	_, repHighSeg, err := BuildMeshCatwalk(highSeg)
	if err != nil {
		t.Fatalf("high segments: %v", err)
	}
	if repHighSeg.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to add triangles: seg24=%d seg12=%d", repHighSeg.Triangles, repBase.Triangles)
	}
}

func TestBuildCatwalkDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "catwalk_a.glb")
	outB := filepath.Join(dir, "catwalk_b.glb")
	outC := filepath.Join(dir, "catwalk_c.glb")

	opts := DefaultMeshCatwalkOptions()
	opts.Preset = "refinery"
	opts.SteelColor = "#505860"
	opts.GrateColor = "#202428"
	opts.RailColor = "#f0b818"
	opts.AccentColor = "#ff8811"
	opts.Seed = 17

	repA, err := WriteMeshCatwalkGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCatwalkGLB A: %v", err)
	}
	repB, err := WriteMeshCatwalkGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCatwalkGLB B: %v", err)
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
	if _, err := WriteMeshCatwalkGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCatwalkGLB C: %v", err)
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
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildCatwalkValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCatwalkOptions)
	}{
		{"bad preset", func(o *MeshCatwalkOptions) { o.Preset = "drawbridge" }},
		{"zero length", func(o *MeshCatwalkOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshCatwalkOptions) { o.Width = -1 }},
		{"nan deckHeight", func(o *MeshCatwalkOptions) { o.DeckHeight = math.NaN() }},
		{"inf railHeight", func(o *MeshCatwalkOptions) { o.RailHeight = math.Inf(1) }},
		{"low bays", func(o *MeshCatwalkOptions) { o.Bays = 0 }},
		{"high bays", func(o *MeshCatwalkOptions) { o.Bays = 17 }},
		{"low segments", func(o *MeshCatwalkOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshCatwalkOptions) { o.Segments = 33 }},
		{"bad steel color", func(o *MeshCatwalkOptions) { o.SteelColor = "gray" }},
		{"bad grate color", func(o *MeshCatwalkOptions) { o.GrateColor = "#12345" }},
		{"bad rail color", func(o *MeshCatwalkOptions) { o.RailColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshCatwalkOptions) { o.AccentColor = "cyan" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCatwalkOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCatwalk(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCatwalkGLB("   ", DefaultMeshCatwalkOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
