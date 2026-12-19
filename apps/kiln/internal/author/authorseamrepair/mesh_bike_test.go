package authorseamrepair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBikeAllStylesValidAndGrounded(t *testing.T) {
	styles := []string{"bicycle", "sport", "chopper", "scooter", "lightcycle"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshBikeOptions()
			opts.Style = style
			built, rep, err := BuildMeshBike(opts)
			if err != nil {
				t.Fatalf("BuildMeshBike(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected counts for %s: %+v", style, rep)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true for lit %s", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: BoundsMin=%v", style, rep.BoundsMin)
			}
			wantLen := mbikDefaultLengthForStyle(style)
			gotLen := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(gotLen-wantLen) > 1e-3 {
				t.Fatalf("%s length mismatch: got %.4f want %.4f", style, gotLen, wantLen)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}

			// Verify unit normals, finite UVs, and outward-consistent triangle winding.
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s/%s: attribute length mismatch", style, part.Material.Name)
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s/%s: non-unit normal at %d: %v (len=%v)", style, part.Material.Name, i, n, l)
					}
				}
				for i, uv := range m.UVs {
					if !mbikIsFinite(float64(uv.X)) || !mbikIsFinite(float64(uv.Y)) {
						t.Fatalf("%s/%s: non-finite UV at %d: %v", style, part.Material.Name, i, uv)
					}
				}
				for i := 0; i < len(m.Indices); i += 3 {
					ia, ib, ic := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
					pa, pb, pc := m.Positions[ia], m.Positions[ib], m.Positions[ic]
					fn := mbikCross(mbikSub(pb, pa), mbikSub(pc, pa))
					if mbikLen(fn) < 1e-10 {
						continue
					}
					avgN := mbikAdd(mbikAdd(m.Normals[ia], m.Normals[ib]), m.Normals[ic])
					if mbikDot(fn, avgN) < -1e-6 {
						t.Fatalf("%s/%s: inward-facing triangle at %d", style, part.Material.Name, i/3)
					}
				}
			}
		})
	}
}

func TestMeshBikeCustomLengthLitAndBasket(t *testing.T) {
	// Custom length scaling while remaining grounded at Y=0.
	opts := DefaultMeshBikeOptions()
	opts.Style = "sport"
	opts.Length = 2.40
	opts.Lit = false
	built, rep, err := BuildMeshBike(opts)
	if err != nil {
		t.Fatalf("BuildMeshBike sport unlit failed: %v", err)
	}
	if rep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when Lit=false")
	}
	for _, p := range built.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive on %s when Lit=false", p.Material.Name)
		}
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled bike not grounded: BoundsMin=%v", rep.BoundsMin)
	}
	if math.Abs((rep.BoundsMax[2]-rep.BoundsMin[2])-2.40) > 1e-3 {
		t.Fatalf("custom length mismatch: got %.4f want 2.40", rep.BoundsMax[2]-rep.BoundsMin[2])
	}

	// Basket toggle adds geometry on bicycle and scooter.
	for _, style := range []string{"bicycle", "scooter"} {
		oNo := DefaultMeshBikeOptions()
		oNo.Style = style
		oNo.Basket = false
		_, repNo, err := BuildMeshBike(oNo)
		if err != nil {
			t.Fatalf("%s no basket: %v", style, err)
		}

		oYes := DefaultMeshBikeOptions()
		oYes.Style = style
		oYes.Basket = true
		_, repYes, err := BuildMeshBike(oYes)
		if err != nil {
			t.Fatalf("%s with basket: %v", style, err)
		}
		if repYes.Triangles <= repNo.Triangles {
			t.Fatalf("%s basket=true did not add triangles (%d <= %d)", style, repYes.Triangles, repNo.Triangles)
		}
	}
}

func TestMeshBikeGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "lightcycle1.glb")
	out2 := filepath.Join(dir, "lightcycle2.glb")

	opts := DefaultMeshBikeOptions()
	opts.Style = "lightcycle"
	opts.GlowColor = "#ff2a85"
	opts.FrameColor = "#141820"
	opts.TrimColor = "#9aa4b2"
	opts.Lit = true

	rep1, err := WriteMeshBikeGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshBikeGLB 1: %v", err)
	}
	rep2, err := WriteMeshBikeGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshBikeGLB 2: %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", rep1, rep2)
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
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != rep1.Submeshes {
		t.Fatalf("GLB material count %d != report submeshes %d", len(g.Materials), rep1.Submeshes)
	}
}

func TestMeshBikeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshBikeOptions
	}{
		{"bad style", MeshBikeOptions{Style: "tricycle"}},
		{"negative length", MeshBikeOptions{Style: "bicycle", Length: -1}},
		{"too small length", MeshBikeOptions{Style: "bicycle", Length: 0.1}},
		{"too large length", MeshBikeOptions{Style: "bicycle", Length: 20}},
		{"nan length", MeshBikeOptions{Style: "bicycle", Length: math.NaN()}},
		{"bad frame color", MeshBikeOptions{Style: "bicycle", FrameColor: "red"}},
		{"bad trim color", MeshBikeOptions{Style: "bicycle", TrimColor: "#12345"}},
		{"bad glow color", MeshBikeOptions{Style: "bicycle", GlowColor: "#zzzzzz"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshBike(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshBikeGLB("   ", DefaultMeshBikeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
