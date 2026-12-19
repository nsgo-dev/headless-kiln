package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshCurtainAllStyles(t *testing.T) {
	styles := []string{"drapes", "tieback", "stage", "blinds", "sheer"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshCurtainOptions()
			opts.Style = style
			built, rep, err := BuildMeshCurtain(opts)
			if err != nil {
				t.Fatalf("BuildMeshCurtain(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 3 {
				t.Fatalf("expected 3 submeshes (cloth, rod, trim) for %s with rod=true, got %d", style, rep.Submeshes)
			}
			// Grounded at Y = 0 and reaches at least Height at top.
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: BoundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height-0.02 {
				t.Fatalf("%s top below height %v: BoundsMax=%v", style, opts.Height, rep.BoundsMax)
			}

			// Verify unit normals, [0,1] UVs, valid indices, and double-sided cloth.
			parts := built.Drawables[0].Parts
			if !parts[0].Material.DoubleSided {
				t.Fatalf("%s cloth material should be DoubleSided", style)
			}
			if style == "sheer" && parts[0].Material.AlphaMode != render3d.AlphaBlend {
				t.Fatalf("sheer cloth material should use AlphaBlend, got %v", parts[0].Material.AlphaMode)
			}

			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d attribute length mismatch", style, pi)
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d indices not multiple of 3", style, pi)
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("%s part %d vert %d non-unit normal len=%v (%v)", style, pi, vi, l, n)
					}
				}
				for vi, uv := range m.UVs {
					if uv.X < -1e-4 || uv.X > 1.0001 || uv.Y < -1e-4 || uv.Y > 1.0001 {
						t.Fatalf("%s part %d vert %d UV out of [0,1]^2: %v", style, pi, vi, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index %d out of range %d", style, pi, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshCurtainOpenFoldsRodWind(t *testing.T) {
	// Open 0 vs 0.8 on drapes: higher open gathers panels and deepens Z folds.
	closedOpts := DefaultMeshCurtainOptions()
	closedOpts.Style = "drapes"
	closedOpts.Open = 0.0
	closedBuilt, closedRep, err := BuildMeshCurtain(closedOpts)
	if err != nil {
		t.Fatalf("drapes closed: %v", err)
	}

	openOpts := DefaultMeshCurtainOptions()
	openOpts.Style = "drapes"
	openOpts.Open = 0.8
	openBuilt, openRep, err := BuildMeshCurtain(openOpts)
	if err != nil {
		t.Fatalf("drapes open: %v", err)
	}

	closedCloth := closedBuilt.Drawables[0].Parts[0].Mesh.Positions
	openCloth := openBuilt.Drawables[0].Parts[0].Mesh.Positions
	closedMinAbsX := math.Inf(1)
	for _, p := range closedCloth {
		if ax := math.Abs(float64(p.X)); ax < closedMinAbsX {
			closedMinAbsX = ax
		}
	}
	openMinAbsX := math.Inf(1)
	for _, p := range openCloth {
		if ax := math.Abs(float64(p.X)); ax < openMinAbsX {
			openMinAbsX = ax
		}
	}
	if openMinAbsX <= closedMinAbsX+0.2 {
		t.Fatalf("expected open=0.8 to part center gap wider than open=0: openMinAbsX=%v closedMinAbsX=%v", openMinAbsX, closedMinAbsX)
	}
	if openRep.BoundsMax[2] <= closedRep.BoundsMax[2] {
		t.Fatalf("expected open=0.8 drapes to have deeper Z pleats: open=%v closed=%v", openRep.BoundsMax[2], closedRep.BoundsMax[2])
	}

	// Blinds open 0 vs 0.8: horizontal louvers at open=0.8 have greater Z depth than closed louvers.
	blindsClosed := DefaultMeshCurtainOptions()
	blindsClosed.Style = "blinds"
	blindsClosed.Open = 0.0
	blindsClosed.Rod = false
	bcBuilt, _, err := BuildMeshCurtain(blindsClosed)
	if err != nil {
		t.Fatalf("blinds closed: %v", err)
	}
	blindsOpen := blindsClosed
	blindsOpen.Open = 0.8
	boBuilt, _, err := BuildMeshCurtain(blindsOpen)
	if err != nil {
		t.Fatalf("blinds open: %v", err)
	}
	_, bcSlatMax := mctnComputeBounds(bcBuilt.Drawables[0].Parts[0].Mesh.Positions)
	_, boSlatMax := mctnComputeBounds(boBuilt.Drawables[0].Parts[0].Mesh.Positions)
	if boSlatMax[2] <= bcSlatMax[2] {
		t.Fatalf("expected open=0.8 blinds slats to protrude deeper in Z: open=%v closed=%v", boSlatMax[2], bcSlatMax[2])
	}

	// Folds toggle: more folds yields more vertices and triangles.
	lowFolds := DefaultMeshCurtainOptions()
	lowFolds.Folds = 3
	_, lfRep, err := BuildMeshCurtain(lowFolds)
	if err != nil {
		t.Fatalf("low folds: %v", err)
	}
	highFolds := DefaultMeshCurtainOptions()
	highFolds.Folds = 12
	_, hfRep, err := BuildMeshCurtain(highFolds)
	if err != nil {
		t.Fatalf("high folds: %v", err)
	}
	if hfRep.Triangles <= lfRep.Triangles {
		t.Fatalf("expected folds=12 (%d tris) > folds=3 (%d tris)", hfRep.Triangles, lfRep.Triangles)
	}

	// Rod toggle: rod=false omits rod & finials submeshes on drapes.
	noRod := DefaultMeshCurtainOptions()
	noRod.Rod = false
	_, nrRep, err := BuildMeshCurtain(noRod)
	if err != nil {
		t.Fatalf("no rod: %v", err)
	}
	if nrRep.Submeshes >= closedRep.Submeshes || nrRep.Triangles >= closedRep.Triangles {
		t.Fatalf("expected rod=false to reduce submeshes/tris: noRod=(%d,%d) withRod=(%d,%d)",
			nrRep.Submeshes, nrRep.Triangles, closedRep.Submeshes, closedRep.Triangles)
	}

	// Wind effect on sheer: higher wind produces greater +Z billow.
	calmSheer := DefaultMeshCurtainOptions()
	calmSheer.Style = "sheer"
	calmSheer.Wind = 0.0
	_, csRep, err := BuildMeshCurtain(calmSheer)
	if err != nil {
		t.Fatalf("calm sheer: %v", err)
	}
	windySheer := calmSheer
	windySheer.Wind = 0.9
	_, wsRep, err := BuildMeshCurtain(windySheer)
	if err != nil {
		t.Fatalf("windy sheer: %v", err)
	}
	if wsRep.BoundsMax[2] <= csRep.BoundsMax[2]+0.05 {
		t.Fatalf("expected windy sheer to billow outward in +Z: windy=%v calm=%v", wsRep.BoundsMax[2], csRep.BoundsMax[2])
	}
}

func TestMeshCurtainDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "curtain1.glb")
	out2 := filepath.Join(dir, "curtain2.glb")

	opts := DefaultMeshCurtainOptions()
	opts.Style = "tieback"
	opts.Seed = 12345

	rep1, err := WriteMeshCurtainGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshCurtainGLB 1: %v", err)
	}
	rep2, err := WriteMeshCurtainGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshCurtainGLB 2: %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles || rep1.BoundsMin != rep2.BoundsMin || rep1.BoundsMax != rep2.BoundsMax {
		t.Fatalf("non-deterministic reports: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}
}

func TestMeshCurtainValidationErrors(t *testing.T) {
	base := DefaultMeshCurtainOptions()

	cases := []struct {
		name   string
		mutate func(*MeshCurtainOptions)
	}{
		{"bad style", func(o *MeshCurtainOptions) { o.Style = "beads" }},
		{"zero width", func(o *MeshCurtainOptions) { o.Width = 0 }},
		{"neg height", func(o *MeshCurtainOptions) { o.Height = -1 }},
		{"open < 0", func(o *MeshCurtainOptions) { o.Open = -0.1 }},
		{"open > 1", func(o *MeshCurtainOptions) { o.Open = 1.2 }},
		{"folds < 3", func(o *MeshCurtainOptions) { o.Folds = 2 }},
		{"folds > 16", func(o *MeshCurtainOptions) { o.Folds = 17 }},
		{"wind < 0", func(o *MeshCurtainOptions) { o.Wind = -0.1 }},
		{"wind > 1", func(o *MeshCurtainOptions) { o.Wind = 1.5 }},
		{"bad cloth color", func(o *MeshCurtainOptions) { o.ClothColor = "red" }},
		{"bad rod color", func(o *MeshCurtainOptions) { o.RodColor = "#123" }},
		{"bad trim color", func(o *MeshCurtainOptions) { o.TrimColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := base
			tc.mutate(&opts)
			if _, _, err := BuildMeshCurtain(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := WriteMeshCurtainGLB("", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
