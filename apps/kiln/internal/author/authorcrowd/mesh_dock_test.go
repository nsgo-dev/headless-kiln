package authorcrowd

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshDockAllStylesAndGeometry(t *testing.T) {
	styles := []MeshDockStyle{
		MeshDockStylePier,
		MeshDockStyleJetty,
		MeshDockStyleTDock,
		MeshDockStylePontoon,
		MeshDockStyleQuay,
	}

	dir := t.TempDir()
	for _, st := range styles {
		t.Run(string(st), func(t *testing.T) {
			opts := DefaultMeshDockOptions()
			opts.Style = st
			opts.Length = 6.0
			opts.Width = 2.4
			opts.DeckHeight = 1.4
			opts.Seed = 42

			built, rep, err := BuildMeshDock(opts)
			if err != nil {
				t.Fatalf("BuildMeshDock(%s): %v", st, err)
			}
			if rep.Style != st {
				t.Fatalf("Style = %q, want %q", rep.Style, st)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Materials < 2 {
				t.Fatalf("Materials = %d, want >= 2", rep.Materials)
			}
			if math.Abs(rep.MinY) > 1e-4 {
				t.Fatalf("MinY = %v, want grounded at 0", rep.MinY)
			}
			if rep.MaxY < opts.DeckHeight-0.02 {
				t.Fatalf("MaxY = %v, want >= deckHeight %v", rep.MaxY, opts.DeckHeight)
			}

			// Verify outward unit normals, finite UVs, and valid indices on every part.
			minX, maxX := math.Inf(1), math.Inf(-1)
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
						if !mdckIsFinite(float64(uv.X)) || !mdckIsFinite(float64(uv.Y)) {
							t.Fatalf("part %d uv %d non-finite: %+v", part.MeshID, i, uv)
						}
					}
					for _, p := range m.Positions {
						if float64(p.X) < minX {
							minX = float64(p.X)
						}
						if float64(p.X) > maxX {
							maxX = float64(p.X)
						}
					}
					for i := 0; i+2 < len(m.Indices); i += 3 {
						i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
						if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
							t.Fatalf("part %d triangle %d index out of range", part.MeshID, i/3)
						}
						p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
						e1 := mdckV(float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z))
						e2 := mdckV(float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z))
						gn := e1.Cross(e2)
						if gn.Length() <= 1e-9 {
							continue
						}
						n0 := m.Normals[i0]
						vn := mdckV(float64(n0.X), float64(n0.Y), float64(n0.Z))
						if gn.Dot(vn) <= 0 {
							t.Fatalf("part %d tri %d inward winding: dot=%v", part.MeshID, i/3, gn.Dot(vn))
						}
					}
				}
			}

			if st == MeshDockStyleTDock && (maxX-minX) <= opts.Width*1.4 {
				t.Fatalf("tdock X span = %v, want wider mooring head (> %v)", maxX-minX, opts.Width*1.4)
			}

			// GLB round-trip check.
			outPath := filepath.Join(dir, string(st)+".glb")
			wRep, err := WriteMeshDockGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshDockGLB(%s): %v", st, err)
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

func TestMeshDockFeatureToggles(t *testing.T) {
	base := DefaultMeshDockOptions()
	base.Style = MeshDockStylePier
	base.Bollards = true
	base.Ropes = true
	_, fullRep, err := BuildMeshDock(base)
	if err != nil {
		t.Fatalf("BuildMeshDock full: %v", err)
	}

	noBollards := base
	noBollards.Bollards = false
	_, nbRep, err := BuildMeshDock(noBollards)
	if err != nil {
		t.Fatalf("BuildMeshDock no bollards: %v", err)
	}
	if nbRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected fewer triangles without bollards: full=%d, noBollards=%d", fullRep.Triangles, nbRep.Triangles)
	}

	noRopes := base
	noRopes.Ropes = false
	_, nrRep, err := BuildMeshDock(noRopes)
	if err != nil {
		t.Fatalf("BuildMeshDock no ropes: %v", err)
	}
	if nrRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected fewer triangles without ropes: full=%d, noRopes=%d", fullRep.Triangles, nrRep.Triangles)
	}

	bare := base
	bare.Bollards = false
	bare.Ropes = false
	_, bareRep, err := BuildMeshDock(bare)
	if err != nil {
		t.Fatalf("BuildMeshDock bare: %v", err)
	}
	if bareRep.Triangles >= nbRep.Triangles || bareRep.Triangles >= nrRep.Triangles {
		t.Fatalf("expected bare pier to have fewest triangles: bare=%d noBollards=%d noRopes=%d", bareRep.Triangles, nbRep.Triangles, nrRep.Triangles)
	}
	if bareRep.Materials != 2 {
		t.Fatalf("bare pier Materials = %d, want 2 (wood + piling only)", bareRep.Materials)
	}
}

func TestMeshDockDeterminism(t *testing.T) {
	optsA := DefaultMeshDockOptions()
	optsA.Style = MeshDockStyleJetty
	optsA.Seed = 777

	built1, rep1, err := BuildMeshDock(optsA)
	if err != nil {
		t.Fatalf("BuildMeshDock run 1: %v", err)
	}
	built2, rep2, err := BuildMeshDock(optsA)
	if err != nil {
		t.Fatalf("BuildMeshDock run 2: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("reports differ for identical seed: %+v vs %+v", rep1, rep2)
	}
	p1 := built1.Drawables[0].Parts[0].Mesh.Positions
	p2 := built2.Drawables[0].Parts[0].Mesh.Positions
	if len(p1) != len(p2) {
		t.Fatalf("position count mismatch: %d vs %d", len(p1), len(p2))
	}
	for i := range p1 {
		if p1[i] != p2[i] {
			t.Fatalf("vertex %d differs for same seed: %+v vs %+v", i, p1[i], p2[i])
		}
	}

	optsB := optsA
	optsB.Seed = 999
	built3, _, err := BuildMeshDock(optsB)
	if err != nil {
		t.Fatalf("BuildMeshDock seed 999: %v", err)
	}
	p3 := built3.Drawables[0].Parts[0].Mesh.Positions
	different := len(p1) != len(p3)
	if !different {
		for i := range p1 {
			if p1[i] != p3[i] {
				different = true
				break
			}
		}
	}
	if !different {
		t.Fatalf("expected different seed to produce different plank geometry")
	}
}

func TestMeshDockValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshDockOptions)
	}{
		{"unknown style", func(o *MeshDockOptions) { o.Style = "spaceport" }},
		{"length too small", func(o *MeshDockOptions) { o.Length = 0.2 }},
		{"length NaN", func(o *MeshDockOptions) { o.Length = math.NaN() }},
		{"width too small", func(o *MeshDockOptions) { o.Width = 0.1 }},
		{"deck height too small", func(o *MeshDockOptions) { o.DeckHeight = 0.1 }},
		{"deck height Inf", func(o *MeshDockOptions) { o.DeckHeight = math.Inf(1) }},
		{"bad wood color", func(o *MeshDockOptions) { o.WoodColor = "nothex" }},
		{"bad piling color", func(o *MeshDockOptions) { o.PilingColor = "#123" }},
		{"bad accent color", func(o *MeshDockOptions) { o.AccentColor = "#GGGGGG" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDockOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshDock(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshDockGLB("", DefaultMeshDockOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
