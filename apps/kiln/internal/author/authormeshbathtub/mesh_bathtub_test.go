package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshBathtubAllStylesGeometryAndNormals(t *testing.T) {
	styles := []struct {
		name     string
		wantMats []string
	}{
		{"clawfoot", []string{"bathtub_body", "bathtub_metal"}},
		{"hinoki", []string{"bathtub_body", "bathtub_trim", "bathtub_metal"}},
		{"modern", []string{"bathtub_body", "bathtub_trim", "bathtub_metal"}},
		{"wooden", []string{"bathtub_body", "bathtub_trim", "bathtub_metal", "bathtub_rope"}},
		{"roman", []string{"bathtub_body", "bathtub_trim", "bathtub_metal"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBathtubOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshBathtub(opts)
			if err != nil {
				t.Fatalf("BuildMeshBathtub(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("expected style %q, got %q", tc.name, rep.Style)
			}
			if rep.Water {
				t.Fatalf("expected default water=false for %s", tc.name)
			}
			if !rep.Faucet {
				t.Fatalf("expected default faucet=true for %s", tc.name)
			}
			if rep.Vertices < 100 || rep.Triangles < 60 {
				t.Fatalf("expected non-trivial geometry for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded Y=0 for %s, got minY=%g", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.95 {
				t.Fatalf("expected height >= %g for %s, got %g", opts.Height*0.95, tc.name, rep.BoundsMax[1])
			}
			if slices.Contains(rep.Materials, "bathtub_water") {
				t.Fatalf("%s with water=false should not contain bathtub_water: %v", tc.name, rep.Materials)
			}
			for _, wantMat := range tc.wantMats {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("%s missing expected material %q in %v", tc.name, wantMat, rep.Materials)
				}
			}

			// Verify unit outward normals, finite UVs, and consistent triangle winding.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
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
					for tIdx := 0; tIdx+2 < len(idx); tIdx += 3 {
						a := pos[idx[tIdx]]
						b := pos[idx[tIdx+1]]
						c := pos[idx[tIdx+2]]
						e1x, e1y, e1z := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
						e2x, e2y, e2z := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
						cx := e1y*e2z - e1z*e2y
						cy := e1z*e2x - e1x*e2z
						cz := e1x*e2y - e1y*e2x
						area := math.Sqrt(cx*cx + cy*cy + cz*cz)
						if area < 1e-9 {
							continue
						}
						na := norms[idx[tIdx]]
						nb := norms[idx[tIdx+1]]
						nc := norms[idx[tIdx+2]]
						nx := float64(na.X + nb.X + nc.X)
						ny := float64(na.Y + nb.Y + nc.Y)
						nz := float64(na.Z + nb.Z + nc.Z)
						dot := cx*nx + cy*ny + cz*nz
						if dot < 0 {
							t.Fatalf("inverted triangle winding in %s tri %d (dot=%g)", part.Material.Name, tIdx/3, dot)
						}
					}
				}
			}
		})
	}
}

func TestMeshBathtubWaterAndFaucetToggles(t *testing.T) {
	for _, st := range []string{"clawfoot", "hinoki", "modern", "wooden", "roman"} {
		t.Run(st, func(t *testing.T) {
			base := DefaultMeshBathtubOptions()
			base.Style = st
			_, repBase, err := BuildMeshBathtub(base)
			if err != nil {
				t.Fatalf("base %s: %v", st, err)
			}

			// Water=true adds glossy translucent bathtub_water submesh.
			withWater := base
			withWater.Water = true
			builtWater, repWater, err := BuildMeshBathtub(withWater)
			if err != nil {
				t.Fatalf("water %s: %v", st, err)
			}
			if !repWater.Water {
				t.Fatalf("expected Water=true")
			}
			if !slices.Contains(repWater.Materials, "bathtub_water") {
				t.Fatalf("%s with water=true missing bathtub_water in %v", st, repWater.Materials)
			}
			if repWater.Triangles <= repBase.Triangles {
				t.Fatalf("%s water=true should increase triangles: %d vs %d", st, repWater.Triangles, repBase.Triangles)
			}
			foundBlend := false
			for _, d := range builtWater.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "bathtub_water" && p.Material.AlphaMode == render3d.AlphaBlend && p.Material.BaseColor.W < 1.0 {
						foundBlend = true
					}
				}
			}
			if !foundBlend {
				t.Fatalf("%s bathtub_water should use AlphaBlend with translucent alpha", st)
			}

			// Faucet=false removes faucet geometry and reduces triangle count.
			noFaucet := base
			noFaucet.Faucet = false
			_, repNoFaucet, err := BuildMeshBathtub(noFaucet)
			if err != nil {
				t.Fatalf("no faucet %s: %v", st, err)
			}
			if repNoFaucet.Faucet {
				t.Fatalf("expected Faucet=false")
			}
			if repNoFaucet.Triangles >= repBase.Triangles {
				t.Fatalf("%s faucet=false should have fewer triangles: %d vs %d", st, repNoFaucet.Triangles, repBase.Triangles)
			}
			if math.Abs(repNoFaucet.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s faucet=false must stay grounded at Y=0, got %g", st, repNoFaucet.BoundsMin[1])
			}
		})
	}
}

func TestMeshBathtubDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "clawfoot_a.glb")
	outB := filepath.Join(dir, "clawfoot_b.glb")

	opts := DefaultMeshBathtubOptions()
	opts.Style = "clawfoot"
	opts.Length = 1.75
	opts.Width = 0.84
	opts.Height = 0.66
	opts.Water = true
	opts.Faucet = true
	opts.TubColor = "#f7f3eb"
	opts.MetalColor = "#d4af37"
	opts.WaterColor = "#5ec4d9"

	repA, err := WriteMeshBathtubGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBathtubGLB A: %v", err)
	}
	repB, err := WriteMeshBathtubGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBathtubGLB B: %v", err)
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
		t.Fatalf("expected deterministic GLB bytes for identical options")
	}
	if repA.Triangles != repB.Triangles || repA.Vertices != repB.Vertices {
		t.Fatalf("expected identical report counts, got %+v vs %+v", repA, repB)
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Meshes) == 0 || len(g.Materials) < 3 {
		t.Fatalf("expected multi-material GLB with tub, metal, water, got meshes=%d mats=%d", len(g.Meshes), len(g.Materials))
	}
}

func TestMeshBathtubValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBathtubOptions)
	}{
		{"invalid style", func(o *MeshBathtubOptions) { o.Style = "jacuzzi" }},
		{"length too small", func(o *MeshBathtubOptions) { o.Length = 0.2 }},
		{"length too large", func(o *MeshBathtubOptions) { o.Length = 9.0 }},
		{"length NaN", func(o *MeshBathtubOptions) { o.Length = math.NaN() }},
		{"width too small", func(o *MeshBathtubOptions) { o.Width = 0.1 }},
		{"width too large", func(o *MeshBathtubOptions) { o.Width = 5.0 }},
		{"height too small", func(o *MeshBathtubOptions) { o.Height = 0.1 }},
		{"height too large", func(o *MeshBathtubOptions) { o.Height = 3.5 }},
		{"bad tub color", func(o *MeshBathtubOptions) { o.TubColor = "nothex" }},
		{"bad metal color", func(o *MeshBathtubOptions) { o.MetalColor = "#12345" }},
		{"bad water color", func(o *MeshBathtubOptions) { o.WaterColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBathtubOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBathtub(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBathtubGLB("", DefaultMeshBathtubOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
