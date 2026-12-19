package authorcore

import (
	"bytes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestSkateparkAllKinds(t *testing.T) {
	kinds := SkateparkKinds()
	if len(kinds) != 8 {
		t.Fatalf("expected 8 skatepark kinds, got %d", len(kinds))
	}

	for _, kindName := range kinds {
		kind := SkateparkKind(kindName)
		t.Run(kindName, func(t *testing.T) {
			built, rep, err := BuildSkateparkKit(SkateparkOptions{
				Kind: kind,
				Seed: 7,
			})
			if err != nil {
				t.Fatalf("BuildSkateparkKit(%s): %v", kindName, err)
			}
			if rep.Kind != kind {
				t.Errorf("Kind=%q, want %q", rep.Kind, kind)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < 3 {
				t.Errorf("expected at least 3 PBR materials for %s, got %v", kindName, rep.Materials)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Errorf("expected HasUVs and HasTangents true, got UVs=%v Tangents=%v", rep.HasUVs, rep.HasTangents)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-3 {
				t.Errorf("prop %s not grounded at y=0: minY=%v", kindName, rep.Bounds.Min[1])
			}
			if rep.Width <= 0 || rep.Depth <= 0 || rep.Height <= 0 {
				t.Errorf("invalid dimensions: %fx%fx%f", rep.Width, rep.Depth, rep.Height)
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Errorf("empty mesh part %q", part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) {
						t.Errorf("part %q normals=%d != positions=%d", part.Material.Name, len(m.Normals), len(m.Positions))
					}
					if len(m.UVs) != len(m.Positions) {
						t.Errorf("part %q uvs=%d != positions=%d", part.Material.Name, len(m.UVs), len(m.Positions))
					}
					if len(m.Tangents) != len(m.Positions) {
						t.Errorf("part %q tangents=%d != positions=%d", part.Material.Name, len(m.Tangents), len(m.Positions))
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %q normal[%d] not unit length: len=%v", part.Material.Name, i, l)
						}
					}
					for i, tg := range m.Tangents {
						l := math.Sqrt(float64(tg.X*tg.X + tg.Y*tg.Y + tg.Z*tg.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %q tangent[%d] not unit length: len=%v", part.Material.Name, i, l)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("part %q index[%d]=%d out of range (%d)", part.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}

			glb, glbRep, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", kindName, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" {
				t.Fatalf("invalid GLB header for %s: len=%d", kindName, len(glb))
			}
			if glbRep.Meshes != rep.Meshes || glbRep.Meshes != 1 {
				t.Errorf("ExportGLB meshes=%d, report.Meshes=%d, want 1", glbRep.Meshes, rep.Meshes)
			}
		})
	}
}

func TestSkateparkDeterminismAndSeedVariation(t *testing.T) {
	opts := SkateparkOptions{
		Kind: SkateparkPlaza,
		Seed: 42,
	}
	b1, _, err := BuildSkateparkKit(opts)
	if err != nil {
		t.Fatalf("BuildSkateparkKit 1: %v", err)
	}
	b2, _, err := BuildSkateparkKit(opts)
	if err != nil {
		t.Fatalf("BuildSkateparkKit 2: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("same seed produced non-deterministic GLB output (%d vs %d bytes)", len(glb1), len(glb2))
	}

	bDiff, _, err := BuildSkateparkKit(SkateparkOptions{
		Kind: SkateparkPlaza,
		Seed: 99,
	})
	if err != nil {
		t.Fatalf("BuildSkateparkKit diff seed: %v", err)
	}
	glbDiff, _, err := sceneexportglb.ExportGLB(bDiff, nil)
	if err != nil {
		t.Fatalf("ExportGLB diff seed: %v", err)
	}
	if bytes.Equal(glb1, glbDiff) {
		t.Errorf("expected different seeds to produce distinct GLB output")
	}
}

func TestSkateparkDimensionOverrides(t *testing.T) {
	_, rep, err := BuildSkateparkKit(SkateparkOptions{
		Kind:   SkateparkHalfPipe,
		Width:  6.0,
		Depth:  11.0,
		Height: 2.8,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("BuildSkateparkKit: %v", err)
	}
	// Half-pipe includes small coping end-caps slightly beyond nominal width; verify proportional scaling.
	if rep.Width < 5.8 || rep.Width > 6.4 {
		t.Errorf("expected scaled width near 6.0, got %.3f", rep.Width)
	}
	if rep.Depth < 10.7 || rep.Depth > 11.4 {
		t.Errorf("expected scaled depth near 11.0, got %.3f", rep.Depth)
	}
	if rep.Height < 2.6 || rep.Height > 3.0 {
		t.Errorf("expected scaled height near 2.8, got %.3f", rep.Height)
	}
}

func TestSkateparkWriteGLB(t *testing.T) {
	out := filepath.Join(t.TempDir(), "nested", "bowl.glb")
	rep, err := WriteSkateparkGLB(out, SkateparkOptions{
		Kind: SkateparkBowlCorner,
		Seed: 11,
	})
	if err != nil {
		t.Fatalf("WriteSkateparkGLB: %v", err)
	}
	if rep.File != out || rep.Bytes <= 12 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", out, err)
	}
	if len(raw) != rep.Bytes || string(raw[:4]) != "glTF" {
		t.Fatalf("invalid written GLB: len=%d rep.Bytes=%d", len(raw), rep.Bytes)
	}
}

func TestSkateparkValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts SkateparkOptions
	}{
		{"unknown kind", SkateparkOptions{Kind: "mega-ramp"}},
		{"negative width", SkateparkOptions{Kind: SkateparkHalfPipe, Width: -1}},
		{"nan depth", SkateparkOptions{Kind: SkateparkHalfPipe, Depth: math.NaN()}},
		{"inf height", SkateparkOptions{Kind: SkateparkHalfPipe, Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildSkateparkKit(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteSkateparkGLB("", SkateparkOptions{}); err == nil {
		t.Errorf("expected error for empty output path")
	}
}
