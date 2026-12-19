package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshBusstopAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style         string
		wantGlass     bool
		wantSubmeshes int
	}{
		{"modern", true, 5},
		{"rural", false, 4},
		{"retro", true, 5},
		{"cyberpunk", true, 5},
		{"signpost", false, 4},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshBusstopOptions()
			opts.Style = tc.style

			built, rep, err := BuildMeshBusstop(opts)
			if err != nil {
				t.Fatalf("BuildMeshBusstop(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Submeshes != tc.wantSubmeshes {
				t.Fatalf("submeshes = %d, want %d", rep.Submeshes, tc.wantSubmeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded)", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("BoundsMax[1] = %v, expected shelter/signpost height > 1.5m", rep.BoundsMax[1])
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != tc.wantSubmeshes {
				t.Fatalf("expected 1 drawable with %d parts, got %d drawables", tc.wantSubmeshes, len(built.Drawables))
			}

			var sawGlass, sawGlow bool
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d (%s) invalid counts: pos=%d idx=%d", pi, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d (%s) attribute mismatch: pos=%d nrm=%d uv=%d",
						pi, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for ni, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d (%s) normal %d not unit length: len=%v n=%+v", pi, part.Material.Name, ni, l, n)
					}
				}
				for ui, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("part %d (%s) uv %d not finite: %+v", pi, part.Material.Name, ui, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d (%s) index out of range: %d >= %d", pi, part.Material.Name, idx, len(m.Positions))
					}
				}

				if part.Material.Name == "busstop_glass" {
					sawGlass = true
					if part.Material.AlphaMode != render3d.AlphaBlend || !part.Material.DoubleSided {
						t.Fatalf("glass material should use AlphaBlend and DoubleSided, got %+v", part.Material)
					}
					if part.Material.BaseColor.W <= 0 || part.Material.BaseColor.W >= 1 {
						t.Fatalf("glass alpha should be translucent (0,1), got %v", part.Material.BaseColor.W)
					}
				}
				if part.Material.Name == "busstop_glow" {
					sawGlow = true
					em := part.Material.Emissive
					if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
						t.Fatalf("expected positive emissive on lit busstop_glow, got %+v", em)
					}
					if tc.style == "modern" {
						// Illuminated ad-lightbox / display panels must stay cleanly within [0, 1]^2 UV.
						for ui, uv := range m.UVs {
							if uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
								t.Fatalf("modern glow uv %d out of [0,1]^2: %+v", ui, uv)
							}
						}
					}
				}
			}
			if sawGlass != tc.wantGlass {
				t.Fatalf("sawGlass = %v, want %v", sawGlass, tc.wantGlass)
			}
			if !sawGlow {
				t.Fatalf("expected busstop_glow submesh for style %s", tc.style)
			}

			// Round-trip through WriteMeshBusstopGLB and gltf.Load.
			outPath := filepath.Join(dir, tc.style+".glb")
			wrep, err := WriteMeshBusstopGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshBusstopGLB(%s): %v", tc.style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output = %q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(doc.Materials) != tc.wantSubmeshes {
				t.Fatalf("gltf materials = %d, want %d", len(doc.Materials), tc.wantSubmeshes)
			}
			if len(doc.Meshes) == 0 {
				t.Fatalf("gltf has no meshes")
			}
		})
	}
}

func TestMeshBusstopBenchAndLitToggles(t *testing.T) {
	for _, style := range []string{"modern", "rural", "retro", "cyberpunk", "signpost"} {
		t.Run(style, func(t *testing.T) {
			withBench := DefaultMeshBusstopOptions()
			withBench.Style = style
			withBench.Bench = true
			withBench.Lit = true

			noBench := withBench
			noBench.Bench = false

			_, repWith, err := BuildMeshBusstop(withBench)
			if err != nil {
				t.Fatalf("BuildMeshBusstop(bench=true): %v", err)
			}
			_, repNo, err := BuildMeshBusstop(noBench)
			if err != nil {
				t.Fatalf("BuildMeshBusstop(bench=false): %v", err)
			}
			if repWith.Triangles <= repNo.Triangles {
				t.Fatalf("%s: expected bench=true tris (%d) > bench=false tris (%d)", style, repWith.Triangles, repNo.Triangles)
			}
			if repNo.Bench {
				t.Fatalf("%s: expected rep.Bench=false", style)
			}

			unlit := withBench
			unlit.Lit = false
			builtUnlit, repUnlit, err := BuildMeshBusstop(unlit)
			if err != nil {
				t.Fatalf("BuildMeshBusstop(lit=false): %v", err)
			}
			if repUnlit.Lit {
				t.Fatalf("%s: expected rep.Lit=false", style)
			}
			for _, part := range builtUnlit.Drawables[0].Parts {
				if part.Material.Name == "busstop_glow" {
					em := part.Material.Emissive
					if em.X != 0 || em.Y != 0 || em.Z != 0 {
						t.Fatalf("%s: expected zero emissive when lit=false, got %+v", style, em)
					}
				}
			}
		})
	}
}

func TestMeshBusstopDeterminismAndColors(t *testing.T) {
	dir := t.TempDir()
	opts := MeshBusstopOptions{
		Style:      "cyberpunk",
		Width:      4.0,
		Depth:      1.8,
		Height:     2.7,
		Bench:      true,
		Lit:        true,
		FrameColor: "#112233",
		RoofColor:  "#223344",
		GlowColor:  "#ff22aa",
		Seed:       42,
	}

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	rep1, err := WriteMeshBusstopGLB(p1, opts)
	if err != nil {
		t.Fatalf("WriteMeshBusstopGLB #1: %v", err)
	}
	rep2, err := WriteMeshBusstopGLB(p2, opts)
	if err != nil {
		t.Fatalf("WriteMeshBusstopGLB #2: %v", err)
	}
	if rep1.FrameColor != "#112233" || rep1.RoofColor != "#223344" || rep1.GlowColor != "#ff22aa" {
		t.Fatalf("unexpected colors in report: %+v", rep1)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", rep1, rep2)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("WriteMeshBusstopGLB is not byte-deterministic")
	}

	// Different seed should still build cleanly and remain grounded.
	opts2 := opts
	opts2.Seed = 99
	p3 := filepath.Join(dir, "c.glb")
	rep3, err := WriteMeshBusstopGLB(p3, opts2)
	if err != nil {
		t.Fatalf("WriteMeshBusstopGLB seed=99: %v", err)
	}
	if rep3.BoundsMin[1] != 0 {
		t.Fatalf("seed=99 not grounded: minY=%v", rep3.BoundsMin[1])
	}
}

func TestMeshBusstopValidationErrors(t *testing.T) {
	badCases := []struct {
		name string
		mod  func(*MeshBusstopOptions)
	}{
		{"unsupported style", func(o *MeshBusstopOptions) { o.Style = "subway" }},
		{"zero width", func(o *MeshBusstopOptions) { o.Width = 0 }},
		{"negative width", func(o *MeshBusstopOptions) { o.Width = -1 }},
		{"nan depth", func(o *MeshBusstopOptions) { o.Depth = math.NaN() }},
		{"inf height", func(o *MeshBusstopOptions) { o.Height = math.Inf(1) }},
		{"bad frame color", func(o *MeshBusstopOptions) { o.FrameColor = "blue" }},
		{"bad roof color", func(o *MeshBusstopOptions) { o.RoofColor = "#12345" }},
		{"bad glow color", func(o *MeshBusstopOptions) { o.GlowColor = "#zzzzzz" }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBusstopOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBusstop(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBusstopGLB("", DefaultMeshBusstopOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
