package authorcrowd

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshCabinAllStylesAndGeometry(t *testing.T) {
	styles := []MeshCabinStyle{
		MeshCabinStyleLog,
		MeshCabinStyleAFrame,
		MeshCabinStyleCottage,
		MeshCabinStyleAdobe,
		MeshCabinStyleLonghouse,
	}

	dir := t.TempDir()
	for _, st := range styles {
		t.Run(string(st), func(t *testing.T) {
			opts := DefaultMeshCabinOptions()
			opts.Style = st
			opts.Width = 5.5
			opts.Depth = 6.5
			opts.Height = 4.5
			opts.Chimney = true
			opts.Lit = true
			opts.Seed = 42

			built, rep, err := BuildMeshCabin(opts)
			if err != nil {
				t.Fatalf("BuildMeshCabin(%s): %v", st, err)
			}
			if rep.Style != st {
				t.Fatalf("Style = %q, want %q", rep.Style, st)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Materials != 5 {
				t.Fatalf("Materials = %d, want 5", rep.Materials)
			}
			if math.Abs(rep.MinY) > 1e-4 {
				t.Fatalf("MinY = %v, want grounded at 0", rep.MinY)
			}
			if rep.MaxY < opts.Height-0.02 {
				t.Fatalf("MaxY = %v, want >= height %v", rep.MaxY, opts.Height)
			}

			// Verify outward unit normals, finite UVs, and valid indices on every part.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d", len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %d normal %d length = %v, want 1", part.MeshID, i, l)
						}
					}
					for i, uv := range m.UVs {
						if !mcbxIsFinite(float64(uv.X)) || !mcbxIsFinite(float64(uv.Y)) {
							t.Fatalf("part %d uv %d non-finite: %+v", part.MeshID, i, uv)
						}
					}
					for i := 0; i+2 < len(m.Indices); i += 3 {
						i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
						if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
							t.Fatalf("part %d triangle %d index out of range", part.MeshID, i/3)
						}
						p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
						e1 := mcbxV(float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z))
						e2 := mcbxV(float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z))
						gn := e1.Cross(e2)
						if gn.Length() <= 1e-9 {
							continue
						}
						n0 := m.Normals[i0]
						vn := mcbxV(float64(n0.X), float64(n0.Y), float64(n0.Z))
						if gn.Dot(vn) <= 0 {
							t.Fatalf("part %d tri %d inward winding: dot=%v", part.MeshID, i/3, gn.Dot(vn))
						}
					}
				}
			}

			// GLB round-trip check.
			outPath := filepath.Join(dir, string(st)+".glb")
			wRep, err := WriteMeshCabinGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshCabinGLB(%s): %v", st, err)
			}
			if wRep.Output != outPath {
				t.Fatalf("Output = %q, want %q", wRep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", st, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != rep.Materials {
				t.Fatalf("decoded glb meshes=%d mats=%d (want %d mats)", len(parsed.Meshes), len(parsed.Materials), rep.Materials)
			}
		})
	}
}

func TestMeshCabinToggles(t *testing.T) {
	// Chimney toggle reduces triangle count.
	for _, st := range []MeshCabinStyle{
		MeshCabinStyleLog,
		MeshCabinStyleAFrame,
		MeshCabinStyleCottage,
		MeshCabinStyleAdobe,
		MeshCabinStyleLonghouse,
	} {
		withChim := DefaultMeshCabinOptions()
		withChim.Style = st
		withChim.Chimney = true
		_, rWith, err := BuildMeshCabin(withChim)
		if err != nil {
			t.Fatalf("BuildMeshCabin(%s, chimney=true): %v", st, err)
		}

		noChim := withChim
		noChim.Chimney = false
		_, rWithout, err := BuildMeshCabin(noChim)
		if err != nil {
			t.Fatalf("BuildMeshCabin(%s, chimney=false): %v", st, err)
		}
		if rWithout.Triangles >= rWith.Triangles {
			t.Fatalf("%s: expected fewer triangles without chimney (with=%d, without=%d)", st, rWith.Triangles, rWithout.Triangles)
		}
	}

	// Lit toggle switches window material emissive on/off.
	litOpts := DefaultMeshCabinOptions()
	litOpts.Lit = true
	litBuilt, _, err := BuildMeshCabin(litOpts)
	if err != nil {
		t.Fatalf("BuildMeshCabin lit: %v", err)
	}
	unlitOpts := litOpts
	unlitOpts.Lit = false
	unlitBuilt, _, err := BuildMeshCabin(unlitOpts)
	if err != nil {
		t.Fatalf("BuildMeshCabin unlit: %v", err)
	}

	findWindowEmissive := func(b *scenemodel.Built) float32 {
		for _, d := range b.Drawables {
			for _, p := range d.Parts {
				if p.Material.Name == "cabin_window" {
					return p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				}
			}
		}
		return -1
	}

	litGlow := findWindowEmissive(litBuilt)
	unlitGlow := findWindowEmissive(unlitBuilt)
	if litGlow <= 0 {
		t.Fatalf("expected positive window emissive when lit=true, got %v", litGlow)
	}
	if unlitGlow != 0 {
		t.Fatalf("expected zero window emissive when lit=false, got %v", unlitGlow)
	}
}

func TestMeshCabinDeterminism(t *testing.T) {
	opts := DefaultMeshCabinOptions()
	opts.Style = MeshCabinStyleLog
	opts.Seed = 12345

	b1, r1, err := BuildMeshCabin(opts)
	if err != nil {
		t.Fatalf("first build: %v", err)
	}
	b2, r2, err := BuildMeshCabin(opts)
	if err != nil {
		t.Fatalf("second build: %v", err)
	}
	if r1 != r2 {
		t.Fatalf("reports differ: %+v vs %+v", r1, r2)
	}
	p1 := b1.Drawables[0].Parts[0].Mesh.Positions
	p2 := b2.Drawables[0].Parts[0].Mesh.Positions
	if len(p1) != len(p2) {
		t.Fatalf("position count mismatch: %d vs %d", len(p1), len(p2))
	}
	for i := range p1 {
		if p1[i] != p2[i] {
			t.Fatalf("position %d differs: %v vs %v", i, p1[i], p2[i])
		}
	}
}

func TestMeshCabinValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshCabinOptions)
	}{
		{"bad style", func(o *MeshCabinOptions) { o.Style = "igloo" }},
		{"width too small", func(o *MeshCabinOptions) { o.Width = 1.0 }},
		{"width NaN", func(o *MeshCabinOptions) { o.Width = math.NaN() }},
		{"depth too small", func(o *MeshCabinOptions) { o.Depth = 1.0 }},
		{"depth too large", func(o *MeshCabinOptions) { o.Depth = 100.0 }},
		{"height too small", func(o *MeshCabinOptions) { o.Height = 0.5 }},
		{"height inf", func(o *MeshCabinOptions) { o.Height = math.Inf(1) }},
		{"bad wall color", func(o *MeshCabinOptions) { o.WallColor = "nothex" }},
		{"bad roof color", func(o *MeshCabinOptions) { o.RoofColor = "#123" }},
		{"bad window color", func(o *MeshCabinOptions) { o.WindowColor = "#GGGGGG" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultMeshCabinOptions()
			tc.mutate(&o)
			if _, _, err := BuildMeshCabin(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshCabinGLB("   ", DefaultMeshCabinOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
