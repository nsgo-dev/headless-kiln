package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTelescopeAllStylesAndRoundTrip(t *testing.T) {
	styles := []struct {
		name       string
		wantHeight float64
	}{
		{"brass", 1.5},
		{"spyglass", 0.45},
		{"observatory", 1.5},
		{"viewfinder", 1.5},
		{"scifi", 1.5},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTelescopeOptions()
			opts.Style = tc.name

			built, rep, err := BuildMeshTelescope(opts)
			if err != nil {
				t.Fatalf("BuildMeshTelescope(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Submeshes != 3 {
				t.Fatalf("submeshes = %d, want 3", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.Height-tc.wantHeight) > 1e-6 {
				t.Fatalf("default height = %g, want %g", rep.Height, tc.wantHeight)
			}
			// Grounded at Y = 0.
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("expected grounded BoundsMin[1] == 0, got %g", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0 {
				t.Fatalf("expected positive BoundsMax[1], got %g", rep.BoundsMax[1])
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 3 {
				t.Fatalf("parts = %d, want 3", len(parts))
			}
			wantNames := []string{"telescope_tube", "telescope_stand", "telescope_lens"}
			for i, p := range parts {
				if p.Material.Name != wantNames[i] {
					t.Fatalf("part[%d] material = %q, want %q", i, p.Material.Name, wantNames[i])
				}
				if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) == 0 {
					t.Fatalf("part[%d] (%s) is empty", i, p.Material.Name)
				}
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part[%d] attribute length mismatch", i)
				}
				for vi, n := range p.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part[%d] vert %d non-unit normal (%g,%g,%g) len=%g", i, vi, n.X, n.Y, n.Z, l)
					}
				}
				for ui, uv := range p.Mesh.UVs {
					if uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
						t.Fatalf("part[%d] vert %d UV out of [0,1]: (%g, %g)", i, ui, uv.X, uv.Y)
					}
				}
			}

			if tc.name == "scifi" {
				em := parts[2].Material.Emissive
				if em.Y <= 0.5 || em.Z <= 0.5 {
					t.Fatalf("scifi telescope_lens should have glowing emissive, got %+v", em)
				}
			}

			// GLB write + gltf.Load round-trip.
			outPath := filepath.Join(dir, tc.name+".glb")
			wRep, err := WriteMeshTelescopeGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshTelescopeGLB(%s): %v", tc.name, err)
			}
			if wRep.Output != outPath || wRep.Submeshes != 3 {
				t.Fatalf("unexpected write report: %+v", wRep)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != 3 {
				t.Fatalf("glTF materials = %d, want 3", len(g.Materials))
			}
			if len(g.Meshes) == 0 || len(g.Meshes[0].Primitives) != 3 {
				t.Fatalf("expected 3 primitives in glTF mesh, got meshes=%d", len(g.Meshes))
			}
		})
	}
}

func TestMeshTelescopeElevationAndExtend(t *testing.T) {
	// Elevation changes pitch angle and raises top bound on mounted styles.
	for _, style := range []string{"brass", "observatory", "viewfinder", "scifi"} {
		lowOpts := DefaultMeshTelescopeOptions()
		lowOpts.Style = style
		lowOpts.Elevation = -15
		_, lowRep, err := BuildMeshTelescope(lowOpts)
		if err != nil {
			t.Fatalf("low elevation %s: %v", style, err)
		}

		highOpts := DefaultMeshTelescopeOptions()
		highOpts.Style = style
		highOpts.Elevation = 65
		_, highRep, err := BuildMeshTelescope(highOpts)
		if err != nil {
			t.Fatalf("high elevation %s: %v", style, err)
		}

		if lowRep.BoundsMin[1] != 0 || highRep.BoundsMin[1] != 0 {
			t.Fatalf("%s not grounded: lowMinY=%g highMinY=%g", style, lowRep.BoundsMin[1], highRep.BoundsMin[1])
		}
		if highRep.BoundsMax[1] <= lowRep.BoundsMax[1]+0.05 {
			t.Fatalf("%s expected high elevation maxY (%g) > low elevation maxY (%g)", style, highRep.BoundsMax[1], lowRep.BoundsMax[1])
		}
	}

	// Extend changes drawtube length on spyglass and brass.
	for _, style := range []string{"spyglass", "brass"} {
		collapsed := DefaultMeshTelescopeOptions()
		collapsed.Style = style
		collapsed.Extend = 0.0
		_, cRep, err := BuildMeshTelescope(collapsed)
		if err != nil {
			t.Fatalf("collapsed %s: %v", style, err)
		}

		extended := DefaultMeshTelescopeOptions()
		extended.Style = style
		extended.Extend = 1.0
		_, eRep, err := BuildMeshTelescope(extended)
		if err != nil {
			t.Fatalf("extended %s: %v", style, err)
		}

		cSpanZ := cRep.BoundsMax[2] - cRep.BoundsMin[2]
		eSpanZ := eRep.BoundsMax[2] - eRep.BoundsMin[2]
		if eSpanZ <= cSpanZ+0.08 {
			t.Fatalf("%s expected extended Z span (%g) > collapsed Z span (%g)", style, eSpanZ, cSpanZ)
		}
	}
}

func TestMeshTelescopeDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshTelescopeOptions()
	opts.Style = "observatory"
	opts.Height = 1.8
	opts.Elevation = 42
	opts.Extend = 0.7
	opts.TubeColor = "#d4a64a"
	opts.StandColor = "#20242a"
	opts.LensColor = "#5599dd"

	p1 := filepath.Join(dir, "t1.glb")
	p2 := filepath.Join(dir, "t2.glb")
	if _, err := WriteMeshTelescopeGLB(p1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshTelescopeGLB(p2, opts); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read 1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
}

func TestMeshTelescopeInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshTelescopeOptions)
	}{
		{"bad-style", func(o *MeshTelescopeOptions) { o.Style = "periscope" }},
		{"neg-height", func(o *MeshTelescopeOptions) { o.Height = -1 }},
		{"nan-height", func(o *MeshTelescopeOptions) { o.Height = math.NaN() }},
		{"low-elevation", func(o *MeshTelescopeOptions) { o.Elevation = -25 }},
		{"high-elevation", func(o *MeshTelescopeOptions) { o.Elevation = 80 }},
		{"nan-elevation", func(o *MeshTelescopeOptions) { o.Elevation = math.NaN() }},
		{"neg-extend", func(o *MeshTelescopeOptions) { o.Extend = -0.1 }},
		{"high-extend", func(o *MeshTelescopeOptions) { o.Extend = 1.2 }},
		{"nan-extend", func(o *MeshTelescopeOptions) { o.Extend = math.NaN() }},
		{"bad-tube-color", func(o *MeshTelescopeOptions) { o.TubeColor = "gold" }},
		{"bad-stand-color", func(o *MeshTelescopeOptions) { o.StandColor = "#12345" }},
		{"bad-lens-color", func(o *MeshTelescopeOptions) { o.LensColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTelescopeOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshTelescope(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTelescopeGLB("", DefaultMeshTelescopeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
