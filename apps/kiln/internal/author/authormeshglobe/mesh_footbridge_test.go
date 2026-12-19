package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshFootbridgeAllStyles(t *testing.T) {
	styles := []string{"wood", "stone", "rope", "catwalk", "japanese"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshFootbridgeOptions()
			opts.Style = style
			opts.Length = 8.0
			opts.Width = 2.4
			opts.ArchHeight = 0.75
			opts.Railings = true

			built, rep, err := BuildMeshFootbridge(opts)
			if err != nil {
				t.Fatalf("BuildMeshFootbridge(%s): %v", style, err)
			}
			if rep.Style != style || rep.Length != opts.Length || rep.Width != opts.Width ||
				rep.ArchHeight != opts.ArchHeight || !rep.Railings {
				t.Fatalf("unexpected report fields: %+v", rep)
			}
			if rep.Submeshes != 2 {
				t.Fatalf("expected 2 submeshes with railings=true, got %d", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}

			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if math.Abs(spanX-opts.Length) > 1e-3 {
				t.Fatalf("style %s: expected X span ≈ %g, got %g (bounds [%g, %g])",
					style, opts.Length, spanX, rep.BoundsMin[0], rep.BoundsMax[0])
			}
			if math.Abs(rep.BoundsMin[0]+opts.Length*0.5) > 1e-3 || math.Abs(rep.BoundsMax[0]-opts.Length*0.5) > 1e-3 {
				t.Fatalf("style %s: expected centered X in [%g, %g], got [%g, %g]",
					style, -opts.Length*0.5, opts.Length*0.5, rep.BoundsMin[0], rep.BoundsMax[0])
			}

			if style == "rope" {
				if rep.BoundsMin[1] >= -0.5 {
					t.Fatalf("rope bridge should sag below Y=0 at mid-span, got BoundsMin[1]=%g", rep.BoundsMin[1])
				}
			} else {
				if math.Abs(rep.BoundsMin[1]) > 1e-3 {
					t.Fatalf("style %s: expected grounded BoundsMin[1] ≈ 0, got %g", style, rep.BoundsMin[1])
				}
			}

			// Verify unit normals, outward winding consistency, and finite UVs.
			parts := built.Drawables[0].Parts
			if len(parts) != 2 {
				t.Fatalf("expected 2 parts, got %d", len(parts))
			}
			for pi, part := range parts {
				m := part.Mesh
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d: attribute length mismatch pos=%d norm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for vi, n := range m.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-4 {
						t.Fatalf("part %d vert %d: normal not unit length (%g)", pi, vi, nLen)
					}
				}
				for vi, uv := range m.UVs {
					if !mfbrIsFinite(float64(uv.X)) || !mfbrIsFinite(float64(uv.Y)) {
						t.Fatalf("part %d vert %d: non-finite UV (%g, %g)", pi, vi, uv.X, uv.Y)
					}
				}
				for ti := 0; ti < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
					e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
					gn := mfbrCross3(e1, e2)
					vn := m.Normals[i0]
					dot := gn[0]*float64(vn.X) + gn[1]*float64(vn.Y) + gn[2]*float64(vn.Z)
					if dot <= 0 {
						t.Fatalf("part %d tri %d: vertex normal disagrees with triangle winding (dot=%g)", pi, ti/3, dot)
					}
				}
			}

			// GLB write + gltf.Load round-trip.
			outPath := filepath.Join(dir, style+".glb")
			writeRep, err := WriteMeshFootbridgeGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshFootbridgeGLB(%s): %v", style, err)
			}
			if writeRep.Output != outPath || writeRep.Submeshes != 2 {
				t.Fatalf("unexpected write report: %+v", writeRep)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != 2 {
				t.Fatalf("style %s: expected 2 glTF materials, got %d", style, len(g.Materials))
			}
			if g.Materials[0].Name != "bridge_deck" || g.Materials[1].Name != "bridge_rail" {
				t.Fatalf("style %s: unexpected material names: %q, %q", style, g.Materials[0].Name, g.Materials[1].Name)
			}
			totalPrims := 0
			for _, mesh := range g.Meshes {
				totalPrims += len(mesh.Primitives)
			}
			if totalPrims != 2 {
				t.Fatalf("style %s: expected 2 glTF primitives, got %d", style, totalPrims)
			}
		})
	}
}

func TestMeshFootbridgeRailingsToggleAndZeroArch(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"wood", "stone", "rope", "catwalk", "japanese"} {
		opts := DefaultMeshFootbridgeOptions()
		opts.Style = style
		opts.ArchHeight = 0.0
		opts.Railings = false

		built, rep, err := BuildMeshFootbridge(opts)
		if err != nil {
			t.Fatalf("style %s no railings: %v", style, err)
		}
		if rep.Submeshes != 1 || len(built.Drawables[0].Parts) != 1 {
			t.Fatalf("style %s: expected 1 submesh without railings, got rep=%d parts=%d",
				style, rep.Submeshes, len(built.Drawables[0].Parts))
		}
		if built.Drawables[0].Parts[0].Material.Name != "bridge_deck" {
			t.Fatalf("style %s: expected bridge_deck material, got %q", style, built.Drawables[0].Parts[0].Material.Name)
		}

		outPath := filepath.Join(dir, style+"_norail.glb")
		if _, err := WriteMeshFootbridgeGLB(outPath, opts); err != nil {
			t.Fatalf("WriteMeshFootbridgeGLB(%s no rail): %v", style, err)
		}
		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read glb: %v", err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("gltf.Load: %v", err)
		}
		if len(g.Materials) != 1 || g.Materials[0].Name != "bridge_deck" {
			t.Fatalf("style %s: expected 1 glTF material bridge_deck, got %+v", style, g.Materials)
		}
	}
}

func TestMeshFootbridgeDeterminismAndCustomColors(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshFootbridgeOptions()
	opts.Style = "japanese"
	opts.Length = 7.5
	opts.Width = 2.2
	opts.ArchHeight = 0.9
	opts.DeckColor = "#332211"
	opts.RailColor = "#cc1122"

	out1 := filepath.Join(dir, "a.glb")
	out2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshFootbridgeGLB(out1, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := WriteMeshFootbridgeGLB(out2, opts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("WriteMeshFootbridgeGLB is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshFootbridgeInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name   string
		mutate func(*MeshFootbridgeOptions)
	}{
		{"bad_style", func(o *MeshFootbridgeOptions) { o.Style = "drawbridge" }},
		{"zero_length", func(o *MeshFootbridgeOptions) { o.Length = 0 }},
		{"neg_length", func(o *MeshFootbridgeOptions) { o.Length = -2 }},
		{"nan_length", func(o *MeshFootbridgeOptions) { o.Length = math.NaN() }},
		{"zero_width", func(o *MeshFootbridgeOptions) { o.Width = 0 }},
		{"neg_width", func(o *MeshFootbridgeOptions) { o.Width = -1 }},
		{"neg_arch", func(o *MeshFootbridgeOptions) { o.ArchHeight = -0.1 }},
		{"huge_arch", func(o *MeshFootbridgeOptions) { o.ArchHeight = 3.5 }},
		{"inf_arch", func(o *MeshFootbridgeOptions) { o.ArchHeight = math.Inf(1) }},
		{"bad_deck_color", func(o *MeshFootbridgeOptions) { o.DeckColor = "red" }},
		{"bad_rail_color", func(o *MeshFootbridgeOptions) { o.RailColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshFootbridgeOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshFootbridge(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshFootbridgeGLB("", DefaultMeshFootbridgeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatalf("unexpected file created at %s", out)
	}
}
