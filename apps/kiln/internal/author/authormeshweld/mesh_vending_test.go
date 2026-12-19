package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshVendingAllStyles(t *testing.T) {
	styles := []string{"drink", "snack", "retro", "kiosk", "scifi"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshVendingOptions()
			opts.Style = style
			opts.Width = 1.05
			opts.Depth = 0.78
			opts.Height = 1.85

			built, rep, err := BuildMeshVending(opts)
			if err != nil {
				t.Fatalf("BuildMeshVending(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style: got %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			wantSubmeshes := 3
			if style == "drink" || style == "snack" {
				wantSubmeshes = 4
			}
			if rep.Submeshes != wantSubmeshes {
				t.Fatalf("submeshes for %s: got %d, want %d", style, rep.Submeshes, wantSubmeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-4 {
				t.Fatalf("%s height mismatch: maxY=%v, want %v", style, rep.BoundsMax[1], opts.Height)
			}

			hasGlow := false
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
				// Verify outward winding via positive signed volume of closed submeshes.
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
				if vol6 <= 0 {
					t.Fatalf("%s part %d (%s) expected positive outward signed volume, got %v", style, pi, part.Material.Name, vol6/6.0)
				}

				if part.Material.Name == "vending_glow" {
					hasGlow = true
					em := part.Material.Emissive
					if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
						t.Fatalf("%s lit vending_glow has zero emissive: %+v", style, em)
					}
					// Verify clean [0, 1]^2 UVs exist on the glow display/marquee.
					has00, has11 := false, false
					for _, uv := range m.UVs {
						if math.Abs(float64(uv.X)) < 1e-5 && math.Abs(float64(uv.Y)) < 1e-5 {
							has00 = true
						}
						if math.Abs(float64(uv.X)-1.0) < 1e-5 && math.Abs(float64(uv.Y)-1.0) < 1e-5 {
							has11 = true
						}
					}
					if !has00 || !has11 {
						t.Fatalf("%s vending_glow missing clean [0,1]^2 UV corners", style)
					}
				}
			}
			if !hasGlow {
				t.Fatalf("%s missing vending_glow submesh", style)
			}
		})
	}
}

func TestMeshVendingLitToggle(t *testing.T) {
	optsLit := DefaultMeshVendingOptions()
	optsLit.Lit = true
	builtLit, repLit, err := BuildMeshVending(optsLit)
	if err != nil {
		t.Fatalf("BuildMeshVending(lit=true) failed: %v", err)
	}
	if !repLit.Lit {
		t.Fatalf("expected repLit.Lit=true")
	}

	optsDark := DefaultMeshVendingOptions()
	optsDark.Lit = false
	builtDark, repDark, err := BuildMeshVending(optsDark)
	if err != nil {
		t.Fatalf("BuildMeshVending(lit=false) failed: %v", err)
	}
	if repDark.Lit {
		t.Fatalf("expected repDark.Lit=false")
	}

	litEmissive := false
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			litEmissive = true
		}
	}
	if !litEmissive {
		t.Fatalf("lit=true should have emissive material")
	}

	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("lit=false should have zero emissive, got %+v on %s", p.Material.Emissive, p.Material.Name)
		}
	}
}

func TestMeshVendingStockedToggle(t *testing.T) {
	for _, style := range []string{"drink", "snack"} {
		t.Run(style, func(t *testing.T) {
			optsStocked := DefaultMeshVendingOptions()
			optsStocked.Style = style
			optsStocked.Stocked = true
			_, repStocked, err := BuildMeshVending(optsStocked)
			if err != nil {
				t.Fatalf("stocked build failed: %v", err)
			}

			optsEmpty := DefaultMeshVendingOptions()
			optsEmpty.Style = style
			optsEmpty.Stocked = false
			_, repEmpty, err := BuildMeshVending(optsEmpty)
			if err != nil {
				t.Fatalf("unstocked build failed: %v", err)
			}

			if repStocked.Submeshes != 4 || repEmpty.Submeshes != 3 {
				t.Fatalf("%s submeshes: stocked=%d empty=%d (want 4, 3)", style, repStocked.Submeshes, repEmpty.Submeshes)
			}
			if repStocked.Triangles <= repEmpty.Triangles {
				t.Fatalf("%s stocked triangles (%d) should exceed empty (%d)", style, repStocked.Triangles, repEmpty.Triangles)
			}
		})
	}
}

func TestMeshVendingDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "v1.glb")
	out2 := filepath.Join(dir, "v2.glb")
	out3 := filepath.Join(dir, "v3.glb")

	opts := DefaultMeshVendingOptions()
	opts.Style = "drink"
	opts.Seed = 42

	rep1, err := WriteMeshVendingGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshVendingGLB #1: %v", err)
	}
	rep2, err := WriteMeshVendingGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshVendingGLB #2: %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read v1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read v2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not byte-deterministic for identical seed")
	}

	// Verify gltf.Load round-trip.
	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in stocked drink GLB, got %d", len(g.Materials))
	}

	// Different seed should alter shelf stock geometry.
	opts.Seed = 999
	if _, err := WriteMeshVendingGLB(out3, opts); err != nil {
		t.Fatalf("WriteMeshVendingGLB #3: %v", err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read v3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seed to vary stocked shelf output")
	}
}

func TestMeshVendingValidationErrors(t *testing.T) {
	badCases := []struct {
		name string
		mod  func(*MeshVendingOptions)
	}{
		{"bad style", func(o *MeshVendingOptions) { o.Style = "coffee" }},
		{"zero width", func(o *MeshVendingOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshVendingOptions) { o.Depth = -0.5 }},
		{"nan height", func(o *MeshVendingOptions) { o.Height = math.NaN() }},
		{"inf width", func(o *MeshVendingOptions) { o.Width = math.Inf(1) }},
		{"bad body color", func(o *MeshVendingOptions) { o.BodyColor = "red" }},
		{"bad trim color", func(o *MeshVendingOptions) { o.TrimColor = "#12345" }},
		{"bad glow color", func(o *MeshVendingOptions) { o.GlowColor = "#zzzzzz" }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshVendingOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshVending(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshVendingGLB("", DefaultMeshVendingOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
