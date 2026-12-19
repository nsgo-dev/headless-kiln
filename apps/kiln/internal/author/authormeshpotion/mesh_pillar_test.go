package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshPillarAllStyles(t *testing.T) {
	styles := []string{"doric", "square", "octagon", "broken", "scifi"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshPillarOptions()
			opts.Style = style
			opts.Height = 4.2
			opts.Radius = 0.4

			built, rep, err := BuildMeshPillar(opts)
			if err != nil {
				t.Fatalf("BuildMeshPillar(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style: got %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 2 {
				t.Fatalf("submeshes for %s: got %d, want 2", style, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if style == "broken" {
				if rep.BoundsMax[1] >= opts.Height-1e-3 || rep.BoundsMax[1] <= opts.Height*0.35 {
					t.Fatalf("broken pillar height out of expected range: maxY=%v, height=%v", rep.BoundsMax[1], opts.Height)
				}
			} else {
				if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-4 {
					t.Fatalf("%s height mismatch: maxY=%v, want %v", style, rep.BoundsMax[1], opts.Height)
				}
			}

			// Validate mesh integrity: unit normals, finite UVs, valid indices, positive signed volume.
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d invalid counts: pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d attribute length mismatch", style, pi)
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d vert %d non-unit normal: %v (len=%v)", style, pi, vi, n, l)
					}
				}
				for vi, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d vert %d non-finite UV: %v", style, pi, vi, uv)
					}
				}
				// Check outward triangle winding via signed volume of closed submeshes.
				vol6 := 0.0
				for ti := 0; ti < len(m.Indices); ti += 3 {
					ia, ib, ic := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					if int(ia) >= len(m.Positions) || int(ib) >= len(m.Positions) || int(ic) >= len(m.Positions) {
						t.Fatalf("%s part %d index out of range", style, pi)
					}
					a := m.Positions[ia]
					b := m.Positions[ib]
					c := m.Positions[ic]
					cx := float64(b.Y)*float64(c.Z) - float64(b.Z)*float64(c.Y)
					cy := float64(b.Z)*float64(c.X) - float64(b.X)*float64(c.Z)
					cz := float64(b.X)*float64(c.Y) - float64(b.Y)*float64(c.X)
					vol6 += float64(a.X)*cx + float64(a.Y)*cy + float64(a.Z)*cz
				}
				if style != "broken" && vol6 <= 0 {
					t.Fatalf("%s part %d expected positive outward signed volume, got %v", style, pi, vol6/6.0)
				}
			}
		})
	}
}

func TestMeshPillarTaperNarrowsTop(t *testing.T) {
	opts := DefaultMeshPillarOptions()
	opts.Style = "doric"
	opts.Flutes = 0
	opts.Taper = 0.6
	opts.Height = 4.0
	opts.Radius = 0.5

	built, _, err := BuildMeshPillar(opts)
	if err != nil {
		t.Fatalf("BuildMeshPillar failed: %v", err)
	}
	shaft := built.Drawables[0].Parts[0].Mesh

	var botSum, topSum float64
	var botN, topN int
	for _, p := range shaft.Positions {
		r := math.Hypot(float64(p.X), float64(p.Z))
		if r < 1e-4 {
			continue // skip cap centers
		}
		if float64(p.Y) < 0.25*opts.Height {
			botSum += r
			botN++
		} else if float64(p.Y) > 0.75*opts.Height {
			topSum += r
			topN++
		}
	}
	if botN == 0 || topN == 0 {
		t.Fatalf("expected shaft vertices in bottom and top bands, got botN=%d topN=%d", botN, topN)
	}
	botAvg := botSum / float64(botN)
	topAvg := topSum / float64(topN)
	if topAvg >= botAvg*0.85 {
		t.Fatalf("taper did not narrow top relative to bottom: botAvg=%v, topAvg=%v", botAvg, topAvg)
	}
}

func TestMeshPillarFlutesModulateRadius(t *testing.T) {
	baseOpts := DefaultMeshPillarOptions()
	baseOpts.Style = "doric"
	baseOpts.Taper = 1.0

	flutedOpts := baseOpts
	flutedOpts.Flutes = 12
	flutedBuilt, _, err := BuildMeshPillar(flutedOpts)
	if err != nil {
		t.Fatalf("BuildMeshPillar fluted failed: %v", err)
	}

	smoothOpts := baseOpts
	smoothOpts.Flutes = 0
	smoothBuilt, _, err := BuildMeshPillar(smoothOpts)
	if err != nil {
		t.Fatalf("BuildMeshPillar smooth failed: %v", err)
	}

	bandSpread := func(builtPos func(i int) (float64, float64, float64), n int, h float64) float64 {
		minR := math.Inf(1)
		maxR := 0.0
		for i := 0; i < n; i++ {
			x, y, z := builtPos(i)
			if y < 0.45*h || y > 0.55*h {
				continue
			}
			r := math.Hypot(x, z)
			if r < minR {
				minR = r
			}
			if r > maxR {
				maxR = r
			}
		}
		return maxR - minR
	}

	fMesh := flutedBuilt.Drawables[0].Parts[0].Mesh
	sMesh := smoothBuilt.Drawables[0].Parts[0].Mesh
	fSpread := bandSpread(func(i int) (float64, float64, float64) {
		p := fMesh.Positions[i]
		return float64(p.X), float64(p.Y), float64(p.Z)
	}, len(fMesh.Positions), baseOpts.Height)
	sSpread := bandSpread(func(i int) (float64, float64, float64) {
		p := sMesh.Positions[i]
		return float64(p.X), float64(p.Y), float64(p.Z)
	}, len(sMesh.Positions), baseOpts.Height)

	if fSpread <= sSpread+0.01 {
		t.Fatalf("expected flutes to modulate shaft radius: flutedSpread=%v, smoothSpread=%v", fSpread, sSpread)
	}
}

func TestMeshPillarDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "broken1.glb")
	out2 := filepath.Join(dir, "broken2.glb")

	opts := DefaultMeshPillarOptions()
	opts.Style = "broken"
	opts.Seed = 42

	rep1, err := WriteMeshPillarGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshPillarGLB #1 failed: %v", err)
	}
	rep2, err := WriteMeshPillarGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshPillarGLB #2 failed: %v", err)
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
		t.Fatalf("non-deterministic GLB output for identical options")
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles || rep1.BoundsMax != rep2.BoundsMax {
		t.Fatalf("report mismatch: %+v vs %+v", rep1, rep2)
	}

	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB")
	}

	// Different seed changes broken fracture height/profile.
	optsDiff := opts
	optsDiff.Seed = 99
	_, repDiff, err := BuildMeshPillar(optsDiff)
	if err != nil {
		t.Fatalf("BuildMeshPillar diff seed failed: %v", err)
	}
	if math.Abs(repDiff.BoundsMax[1]-rep1.BoundsMax[1]) < 1e-4 {
		t.Fatalf("expected different seed to alter broken fracture height: %v vs %v", rep1.BoundsMax[1], repDiff.BoundsMax[1])
	}
}

func TestMeshPillarInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshPillarOptions)
	}{
		{"unknown style", func(o *MeshPillarOptions) { o.Style = "ionic" }},
		{"zero height", func(o *MeshPillarOptions) { o.Height = 0 }},
		{"negative height", func(o *MeshPillarOptions) { o.Height = -2 }},
		{"zero radius", func(o *MeshPillarOptions) { o.Radius = 0 }},
		{"negative radius", func(o *MeshPillarOptions) { o.Radius = -0.5 }},
		{"sides too low", func(o *MeshPillarOptions) { o.Sides = 3 }},
		{"sides too high", func(o *MeshPillarOptions) { o.Sides = 65 }},
		{"flutes negative", func(o *MeshPillarOptions) { o.Flutes = -1 }},
		{"flutes too high", func(o *MeshPillarOptions) { o.Flutes = 33 }},
		{"taper too low", func(o *MeshPillarOptions) { o.Taper = 0.2 }},
		{"taper too high", func(o *MeshPillarOptions) { o.Taper = 1.6 }},
		{"bad color", func(o *MeshPillarOptions) { o.Color = "stone" }},
		{"bad trim color", func(o *MeshPillarOptions) { o.TrimColor = "#12345" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPillarOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshPillar(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPillarGLB("", DefaultMeshPillarOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
