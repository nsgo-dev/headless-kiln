package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMeshFireplaceAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
		wantMat      string
	}{
		{"stone", 6, "hearth_stone"},
		{"victorian", 6, "victorian_marble"},
		{"stove", 5, "stove_castiron"},
		{"forge", 5, "forge_brick"},
		{"modern", 5, "modern_slate"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshFireplaceOptions()
			opts.Style = tc.name
			opts.Width, opts.Height = MeshFireplaceStyleDefaults(tc.name)

			built, rep, err := BuildMeshFireplace(opts)
			if err != nil {
				t.Fatalf("BuildMeshFireplace(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < tc.minMaterials {
				t.Fatalf("materials = %v, want at least %d", rep.Materials, tc.minMaterials)
			}
			foundMat := false
			for _, m := range rep.Materials {
				if m == tc.wantMat {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("expected material %q in %v", tc.wantMat, rep.Materials)
			}

			// Verify grounding at Y=0 and exact height with chimney enabled.
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("not grounded at Y=0: BoundsMin[1]=%g", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-4 {
				t.Fatalf("BoundsMax[1]=%g, want %g", rep.BoundsMax[1], opts.Height)
			}

			// Verify unit normals, outward winding consistency, clean UVs, and emissive fire.
			parts := built.Drawables[0].Parts
			hasEmissive := false
			for pi, part := range parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("part %d attribute length mismatch: pos=%d norm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d vert %d non-unit normal len=%g (%v)", pi, vi, l, n)
					}
				}
				for vi, uv := range m.UVs {
					if !mfplIsFinite(float64(uv.X)) || !mfplIsFinite(float64(uv.Y)) ||
						uv.X < -1e-4 || uv.X > 1.0001 || uv.Y < -1e-4 || uv.Y > 1.0001 {
						t.Fatalf("part %d vert %d out-of-range UV (%g, %g)", pi, vi, uv.X, uv.Y)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					a := m.Positions[m.Indices[ti]]
					b := m.Positions[m.Indices[ti+1]]
					c := m.Positions[m.Indices[ti+2]]
					e1 := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
					e2 := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
					gn := math3d.Vec3{
						X: e1.Y*e2.Z - e1.Z*e2.Y,
						Y: e1.Z*e2.X - e1.X*e2.Z,
						Z: e1.X*e2.Y - e1.Y*e2.X,
					}
					na := m.Normals[m.Indices[ti]]
					nb := m.Normals[m.Indices[ti+1]]
					nc := m.Normals[m.Indices[ti+2]]
					avgN := math3d.Vec3{X: na.X + nb.X + nc.X, Y: na.Y + nb.Y + nc.Y, Z: na.Z + nb.Z + nc.Z}
					dot := gn.X*avgN.X + gn.Y*avgN.Y + gn.Z*avgN.Z
					if dot <= 0 {
						t.Fatalf("part %d (%s) tri %d inverted winding: dot=%g", pi, part.Material.Name, ti/3, dot)
					}
				}
			}
			if !hasEmissive {
				t.Fatalf("expected emissive fire material when lit=true for %s", tc.name)
			}
		})
	}
}

func TestMeshFireplaceLitAndChimneyToggles(t *testing.T) {
	for _, style := range []string{"stone", "victorian", "stove", "forge", "modern"} {
		t.Run(style, func(t *testing.T) {
			base := DefaultMeshFireplaceOptions()
			base.Style = style
			base.Width, base.Height = MeshFireplaceStyleDefaults(style)

			_, repLit, err := BuildMeshFireplace(base)
			if err != nil {
				t.Fatalf("BuildMeshFireplace(lit=true): %v", err)
			}

			unlit := base
			unlit.Lit = false
			builtUnlit, repUnlit, err := BuildMeshFireplace(unlit)
			if err != nil {
				t.Fatalf("BuildMeshFireplace(lit=false): %v", err)
			}
			if repUnlit.Lit {
				t.Fatalf("expected report Lit=false")
			}
			for _, part := range builtUnlit.Drawables[0].Parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					t.Fatalf("unlit fireplace should have no emissive material, got %s with %v", part.Material.Name, part.Material.Emissive)
				}
			}

			noChim := base
			noChim.Chimney = false
			_, repNoChim, err := BuildMeshFireplace(noChim)
			if err != nil {
				t.Fatalf("BuildMeshFireplace(chimney=false): %v", err)
			}
			if repNoChim.Chimney {
				t.Fatalf("expected report Chimney=false")
			}
			if math.Abs(repNoChim.BoundsMin[1]) > 1e-4 {
				t.Fatalf("un-chimneyed %s not grounded at Y=0: %g", style, repNoChim.BoundsMin[1])
			}
			if repNoChim.BoundsMax[1] >= repLit.BoundsMax[1]-0.05 {
				t.Fatalf("%s without chimney should be shorter: noChim=%g vs withChim=%g",
					style, repNoChim.BoundsMax[1], repLit.BoundsMax[1])
			}
			if repNoChim.Triangles >= repLit.Triangles {
				t.Fatalf("%s without chimney should have fewer triangles: %d >= %d",
					style, repNoChim.Triangles, repLit.Triangles)
			}
		})
	}
}

func TestMeshFireplaceDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "stone1.glb")
	out2 := filepath.Join(dir, "stone2.glb")

	opts := DefaultMeshFireplaceOptions()
	opts.Style = "stone"
	opts.Seed = 42
	opts.StoneColor = "#887766"
	opts.TrimColor = "#442B18"
	opts.FireColor = "#FF5500"

	rep1, err := WriteMeshFireplaceGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshFireplaceGLB 1: %v", err)
	}
	rep2, err := WriteMeshFireplaceGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshFireplaceGLB 2: %v", err)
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
		t.Fatalf("GLB output not byte-identical for same seed")
	}

	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != len(rep1.Materials) {
		t.Fatalf("gltf materials = %d, report = %d", len(g.Materials), len(rep1.Materials))
	}

	// Different seed should vary stone/flame geometry.
	out3 := filepath.Join(dir, "stone3.glb")
	opts.Seed = 999
	if _, err := WriteMeshFireplaceGLB(out3, opts); err != nil {
		t.Fatalf("WriteMeshFireplaceGLB 3: %v", err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read out3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seed to produce distinct GLB geometry")
	}
}

func TestMeshFireplaceValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshFireplaceOptions)
	}{
		{"bad style", func(o *MeshFireplaceOptions) { o.Style = "campfire" }},
		{"zero width", func(o *MeshFireplaceOptions) { o.Width = 0 }},
		{"negative width", func(o *MeshFireplaceOptions) { o.Width = -1.2 }},
		{"nan width", func(o *MeshFireplaceOptions) { o.Width = math.NaN() }},
		{"zero height", func(o *MeshFireplaceOptions) { o.Height = 0 }},
		{"inf height", func(o *MeshFireplaceOptions) { o.Height = math.Inf(1) }},
		{"bad stone color", func(o *MeshFireplaceOptions) { o.StoneColor = "gray" }},
		{"bad trim color", func(o *MeshFireplaceOptions) { o.TrimColor = "#12345" }},
		{"bad fire color", func(o *MeshFireplaceOptions) { o.FireColor = "#ZZZZZZ" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshFireplaceOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshFireplace(opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshFireplaceGLB("", DefaultMeshFireplaceOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
