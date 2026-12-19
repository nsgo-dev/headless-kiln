package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTunnelAllStylesGeometryAndInwardNormals(t *testing.T) {
	styles := []string{"mine", "sewer", "metro", "highway", "scifi"}
	wantMats := []string{"tunnel_wall", "tunnel_floor", "tunnel_rib", "tunnel_trim", "tunnel_accent", "tunnel_glow"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshTunnelOptions()
			opts.Style = style
			built, rep, err := BuildMeshTunnel(opts)
			if err != nil {
				t.Fatalf("BuildMeshTunnel(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("expected style %q, got %q", style, rep.Style)
			}
			if !rep.Lit || rep.Ribs != opts.Ribs {
				t.Fatalf("unexpected report flags: %+v", rep)
			}
			if rep.Vertices < 100 || rep.Triangles < 60 {
				t.Fatalf("expected non-trivial geometry for %s, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded Y=0 for %s, got minY=%g", style, rep.BoundsMin[1])
			}
			halfL := opts.Length * 0.5
			if math.Abs(rep.BoundsMin[2]+halfL) > 0.05 || math.Abs(rep.BoundsMax[2]-halfL) > 0.05 {
				t.Fatalf("expected Z bounds around [%g, %g] for %s, got [%g, %g]",
					-halfL, halfL, style, rep.BoundsMin[2], rep.BoundsMax[2])
			}
			if rep.BoundsMax[1] < opts.Height*0.95 {
				t.Fatalf("expected height >= %g for %s, got %g", opts.Height*0.95, style, rep.BoundsMax[1])
			}
			for _, wm := range wantMats {
				if !slices.Contains(rep.Materials, wm) {
					t.Fatalf("%s missing expected material %q in %v", style, wm, rep.Materials)
				}
			}

			foundEmissive := false
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					if part.Material.Name == "tunnel_glow" {
						e := part.Material.Emissive
						if e.X > 0 || e.Y > 0 || e.Z > 0 {
							foundEmissive = true
						}
					}

					pos := part.Mesh.Positions
					norms := part.Mesh.Normals
					uvs := part.Mesh.UVs
					idx := part.Mesh.Indices
					if len(pos) != len(norms) || len(pos) != len(uvs) {
						t.Fatalf("attribute length mismatch in %s: pos=%d norm=%d uv=%d",
							part.Material.Name, len(pos), len(norms), len(uvs))
					}

					for i, n := range norms {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %s[%d]: (%g,%g,%g) len=%g",
								part.Material.Name, i, n.X, n.Y, n.Z, l)
						}
					}
					for i, uv := range uvs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %s[%d]: %+v", part.Material.Name, i, uv)
						}
					}

					// Verify triangle winding matches vertex normals.
					for tIdx := 0; tIdx+2 < len(idx); tIdx += 3 {
						a := pos[idx[tIdx]]
						b := pos[idx[tIdx+1]]
						c := pos[idx[tIdx+2]]
						e1x, e1y, e1z := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
						e2x, e2y, e2z := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
						cx := e1y*e2z - e1z*e2y
						cy := e1z*e2x - e1x*e2z
						cz := e1x*e2y - e1y*e2x
						if math.Sqrt(cx*cx+cy*cy+cz*cz) < 1e-9 {
							continue
						}
						na := norms[idx[tIdx]]
						dot := cx*float64(na.X) + cy*float64(na.Y) + cz*float64(na.Z)
						if dot < 0 {
							t.Fatalf("inverted triangle winding in %s tri %d (dot=%g)", part.Material.Name, tIdx/3, dot)
						}
					}

					// Verify walkable interior floor normals face +Y.
					if part.Material.Name == "tunnel_floor" {
						for i, n := range norms {
							if n.Y <= 0.1 {
								t.Fatalf("%s floor normal[%d] should face upward (+Y), got %+v", style, i, n)
							}
						}
					}

					// Verify interior shell wall normals face inward toward tunnel interior axis.
					if part.Material.Name == "tunnel_wall" {
						inwardCount := 0
						centerY := opts.Height * 0.45
						for i, p := range pos {
							n := norms[i]
							toX := -float64(p.X)
							toY := centerY - float64(p.Y)
							if toX*float64(n.X)+toY*float64(n.Y) > 0 {
								inwardCount++
							}
						}
						if float64(inwardCount)/float64(len(pos)) < 0.95 {
							t.Fatalf("%s expected inward-facing wall normals, only %d/%d pointed inward",
								style, inwardCount, len(pos))
						}
					}
				}
			}

			if !foundEmissive {
				t.Fatalf("%s expected emissive tunnel_glow material when lit=true", style)
			}
		})
	}
}

func TestMeshTunnelRibsAndLitOptions(t *testing.T) {
	for _, style := range []string{"mine", "sewer", "metro", "highway", "scifi"} {
		t.Run(style, func(t *testing.T) {
			lowRibs := DefaultMeshTunnelOptions()
			lowRibs.Style = style
			lowRibs.Ribs = 2
			_, repLow, err := BuildMeshTunnel(lowRibs)
			if err != nil {
				t.Fatalf("BuildMeshTunnel(%s, ribs=2): %v", style, err)
			}

			highRibs := lowRibs
			highRibs.Ribs = 8
			_, repHigh, err := BuildMeshTunnel(highRibs)
			if err != nil {
				t.Fatalf("BuildMeshTunnel(%s, ribs=8): %v", style, err)
			}
			if repHigh.Triangles <= repLow.Triangles {
				t.Fatalf("%s expected more triangles with 8 ribs (%d) than 2 ribs (%d)",
					style, repHigh.Triangles, repLow.Triangles)
			}

			unlit := lowRibs
			unlit.Lit = false
			_, repUnlit, err := BuildMeshTunnel(unlit)
			if err != nil {
				t.Fatalf("BuildMeshTunnel(%s, lit=false): %v", style, err)
			}
			if repUnlit.Lit {
				t.Fatalf("expected repUnlit.Lit=false")
			}
			if slices.Contains(repUnlit.Materials, "tunnel_glow") {
				t.Fatalf("%s expected tunnel_glow omitted when lit=false, got %v", style, repUnlit.Materials)
			}
			if repUnlit.Triangles >= repLow.Triangles {
				t.Fatalf("%s expected fewer triangles when lit=false (%d vs %d)",
					style, repUnlit.Triangles, repLow.Triangles)
			}
		})
	}
}

func TestMeshTunnelDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "scifi_1.glb")
	out2 := filepath.Join(dir, "scifi_2.glb")

	opts := DefaultMeshTunnelOptions()
	opts.Style = "scifi"
	opts.Length = 8.0
	opts.Width = 4.2
	opts.Height = 3.5
	opts.Ribs = 5
	opts.WallColor = "#44505c"
	opts.RibColor = "#2a313a"
	opts.GlowColor = "#00f0ff"

	rep1, err := WriteMeshTunnelGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshTunnelGLB 1: %v", err)
	}
	rep2, err := WriteMeshTunnelGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshTunnelGLB 2: %v", err)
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
		t.Fatalf("expected deterministic byte-identical GLB outputs")
	}

	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}
}

func TestMeshTunnelValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshTunnelOptions)
	}{
		{"bad style", func(o *MeshTunnelOptions) { o.Style = "lava" }},
		{"length too short", func(o *MeshTunnelOptions) { o.Length = 0.5 }},
		{"length too long", func(o *MeshTunnelOptions) { o.Length = 50.0 }},
		{"length NaN", func(o *MeshTunnelOptions) { o.Length = math.NaN() }},
		{"width too small", func(o *MeshTunnelOptions) { o.Width = 0.8 }},
		{"width too large", func(o *MeshTunnelOptions) { o.Width = 25.0 }},
		{"height too small", func(o *MeshTunnelOptions) { o.Height = 1.0 }},
		{"height Inf", func(o *MeshTunnelOptions) { o.Height = math.Inf(1) }},
		{"ribs too few", func(o *MeshTunnelOptions) { o.Ribs = 1 }},
		{"ribs too many", func(o *MeshTunnelOptions) { o.Ribs = 20 }},
		{"bad wall color", func(o *MeshTunnelOptions) { o.WallColor = "xyz" }},
		{"bad rib color", func(o *MeshTunnelOptions) { o.RibColor = "#12345" }},
		{"bad glow color", func(o *MeshTunnelOptions) { o.GlowColor = "#GGGGGG" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTunnelOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshTunnel(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := WriteMeshTunnelGLB("", DefaultMeshTunnelOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
