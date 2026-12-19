package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildColumnsAllPresets(t *testing.T) {
	presets := []string{"colonnade", "ruined", "cloister", "hypostyle", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshColumnsOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshColumns(opts)
			if err != nil {
				t.Fatalf("BuildMeshColumns(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.ColumnHeight*0.8 {
				t.Fatalf("%s height too small: boundsMax.Y=%v, columnHeight=%v", preset, rep.BoundsMax[1], opts.ColumnHeight)
			}

			foundEmissive := false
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
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					foundEmissive = true
				}
			}
			if preset == "scifi" && !foundEmissive {
				t.Fatalf("scifi preset expected emissive accent material")
			}
			if preset != "scifi" && foundEmissive {
				t.Fatalf("%s preset expected non-emissive materials", preset)
			}
		})
	}
}

func TestBuildColumnsOptionsAndDamage(t *testing.T) {
	base := DefaultMeshColumnsOptions()
	base.Preset = "colonnade"
	base.Count = 3
	base.Segments = 16
	_, repBase, err := BuildMeshColumns(base)
	if err != nil {
		t.Fatalf("base colonnade: %v", err)
	}

	more := base
	more.Count = 6
	_, repMore, err := BuildMeshColumns(more)
	if err != nil {
		t.Fatalf("more columns: %v", err)
	}
	if repMore.Triangles <= repBase.Triangles {
		t.Fatalf("expected more columns to produce more triangles: count6=%d count3=%d", repMore.Triangles, repBase.Triangles)
	}
	if (repMore.BoundsMax[0] - repMore.BoundsMin[0]) <= (repBase.BoundsMax[0] - repBase.BoundsMin[0]) {
		t.Fatalf("expected more columns to widen X span")
	}

	hiSeg := base
	hiSeg.Segments = 40
	_, repHiSeg, err := BuildMeshColumns(hiSeg)
	if err != nil {
		t.Fatalf("high segments: %v", err)
	}
	if repHiSeg.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg40=%d seg16=%d", repHiSeg.Triangles, repBase.Triangles)
	}

	noFlutes := base
	noFlutes.Flutes = 0
	noFlutes.Segments = 16
	_, repNoFlutes, err := BuildMeshColumns(noFlutes)
	if err != nil {
		t.Fatalf("no flutes: %v", err)
	}
	if repNoFlutes.Triangles >= repBase.Triangles {
		t.Fatalf("expected flutes=0 with segments=16 to use fewer triangles than fluted: noFlutes=%d fluted=%d",
			repNoFlutes.Triangles, repBase.Triangles)
	}

	ruinLow := DefaultMeshColumnsOptions()
	ruinLow.Preset = "ruined"
	ruinLow.Damage = 0.2
	ruinLow.Seed = 11
	_, repRuinLow, err := BuildMeshColumns(ruinLow)
	if err != nil {
		t.Fatalf("ruined low damage: %v", err)
	}

	ruinHigh := ruinLow
	ruinHigh.Damage = 0.95
	_, repRuinHigh, err := BuildMeshColumns(ruinHigh)
	if err != nil {
		t.Fatalf("ruined high damage: %v", err)
	}
	if repRuinLow.Vertices == repRuinHigh.Vertices && repRuinLow.Triangles == repRuinHigh.Triangles {
		t.Fatalf("expected high damage to alter ruined geometry")
	}
}

func TestBuildColumnsDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "columns_a.glb")
	outB := filepath.Join(dir, "columns_b.glb")
	outC := filepath.Join(dir, "columns_c.glb")

	opts := DefaultMeshColumnsOptions()
	opts.Preset = "ruined"
	opts.Count = 5
	opts.Damage = 0.6
	opts.StoneColor = "#d8d0c4"
	opts.TrimColor = "#b5ab9c"
	opts.AccentColor = "#7d7468"
	opts.FloorColor = "#8e8679"
	opts.Seed = 42

	repA, err := WriteMeshColumnsGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshColumnsGLB A: %v", err)
	}
	repB, err := WriteMeshColumnsGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshColumnsGLB B: %v", err)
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
	if _, err := WriteMeshColumnsGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshColumnsGLB C: %v", err)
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

func TestBuildColumnsValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshColumnsOptions)
	}{
		{"bad preset", func(o *MeshColumnsOptions) { o.Preset = "obelisk" }},
		{"low count", func(o *MeshColumnsOptions) { o.Count = 1 }},
		{"high count", func(o *MeshColumnsOptions) { o.Count = 17 }},
		{"zero spacing", func(o *MeshColumnsOptions) { o.Spacing = 0 }},
		{"neg spacing", func(o *MeshColumnsOptions) { o.Spacing = -1.5 }},
		{"nan spacing", func(o *MeshColumnsOptions) { o.Spacing = math.NaN() }},
		{"zero height", func(o *MeshColumnsOptions) { o.ColumnHeight = 0 }},
		{"inf height", func(o *MeshColumnsOptions) { o.ColumnHeight = math.Inf(1) }},
		{"zero radius", func(o *MeshColumnsOptions) { o.ColumnRadius = 0 }},
		{"bad flutes low", func(o *MeshColumnsOptions) { o.Flutes = 4 }},
		{"bad flutes high", func(o *MeshColumnsOptions) { o.Flutes = 40 }},
		{"neg damage", func(o *MeshColumnsOptions) { o.Damage = -0.1 }},
		{"high damage", func(o *MeshColumnsOptions) { o.Damage = 1.2 }},
		{"nan damage", func(o *MeshColumnsOptions) { o.Damage = math.NaN() }},
		{"low segments", func(o *MeshColumnsOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshColumnsOptions) { o.Segments = 65 }},
		{"bad stone color", func(o *MeshColumnsOptions) { o.StoneColor = "white" }},
		{"bad trim color", func(o *MeshColumnsOptions) { o.TrimColor = "#12345" }},
		{"bad accent color", func(o *MeshColumnsOptions) { o.AccentColor = "#zzzzzz" }},
		{"bad floor color", func(o *MeshColumnsOptions) { o.FloorColor = "1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshColumnsOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshColumns(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshColumnsGLB("   ", DefaultMeshColumnsOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
