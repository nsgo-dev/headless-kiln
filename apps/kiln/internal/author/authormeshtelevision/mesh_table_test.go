package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mtblAssertMeshIntegrity(t *testing.T, built *scenemodel.Built, label string) {
	t.Helper()
	if built == nil || len(built.Drawables) == 0 {
		t.Fatalf("%s: empty built scene", label)
	}
	totalTris := 0
	for _, d := range built.Drawables {
		for pi, part := range d.Parts {
			m := part.Mesh
			if len(m.Positions) == 0 || len(m.Indices) == 0 {
				t.Fatalf("%s part %d: empty mesh", label, pi)
			}
			if len(m.Normals) != len(m.Positions) {
				t.Fatalf("%s part %d: normals len %d != positions len %d", label, pi, len(m.Normals), len(m.Positions))
			}
			if len(m.UVs) != len(m.Positions) {
				t.Fatalf("%s part %d: uvs len %d != positions len %d", label, pi, len(m.UVs), len(m.Positions))
			}
			if len(m.Indices)%3 != 0 {
				t.Fatalf("%s part %d: indices len %d not divisible by 3", label, pi, len(m.Indices))
			}
			for vi, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
					math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
					math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("%s part %d vert %d: non-finite position %v", label, pi, vi, p)
				}
				n := m.Normals[vi]
				nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
					t.Fatalf("%s part %d vert %d: non-unit normal %v (len=%v)", label, pi, vi, n, nl)
				}
				uv := m.UVs[vi]
				if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
					math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %d vert %d: non-finite uv %v", label, pi, vi, uv)
				}
			}
			for ti := 0; ti < len(m.Indices); ti += 3 {
				i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
				if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
					t.Fatalf("%s part %d tri %d: index out of range", label, pi, ti/3)
				}
				p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
				e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
				e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
				cx := e1y*e2z - e1z*e2y
				cy := e1z*e2x - e1x*e2z
				cz := e1x*e2y - e1y*e2x
				area2 := math.Sqrt(cx*cx + cy*cy + cz*cz)
				if area2 <= 1e-10 {
					t.Fatalf("%s part %d tri %d: degenerate triangle (2*area=%g)", label, pi, ti/3, area2)
				}
				n0, n1, n2 := m.Normals[i0], m.Normals[i1], m.Normals[i2]
				anx := float64(n0.X + n1.X + n2.X)
				any := float64(n0.Y + n1.Y + n2.Y)
				anz := float64(n0.Z + n1.Z + n2.Z)
				if cx*anx+cy*any+cz*anz <= 0 {
					t.Fatalf("%s part %d tri %d: inward winding detected (dot=%g)", label, pi, ti/3, cx*anx+cy*any+cz*anz)
				}
				totalTris++
			}
		}
	}
	if totalTris == 0 {
		t.Fatalf("%s: zero triangles", label)
	}
}

func TestMeshTableAllStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range ValidMeshTableStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshTableOptionsForStyle(style)
			built, rep, err := BuildMeshTableBuilt(opts)
			if err != nil {
				t.Fatalf("BuildMeshTableBuilt(%s): %v", style, err)
			}
			mtblAssertMeshIntegrity(t, built, style)

			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Parts < 2 || len(rep.Materials) != rep.Parts {
				t.Fatalf("expected >= 2 parts, got parts=%d materials=%v", rep.Parts, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded minY=0, got %v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height-0.02 {
				t.Fatalf("expected maxY >= %.3f, got %.3f", opts.Height-0.02, rep.BoundsMax[1])
			}

			if style == MeshTableStyleSciFi {
				foundEmissive := false
				for _, part := range built.Drawables[0].Parts {
					if part.Material.Name == "table_accent" {
						e := part.Material.Emissive
						if e.X > 0 || e.Y > 0 || e.Z > 0 {
							foundEmissive = true
						}
					}
				}
				if !foundEmissive {
					t.Fatalf("scifi style: expected non-zero emissive on table_accent")
				}
			}

			// GLB write + gltf.Load round-trip
			outPath := filepath.Join(dir, style+".glb")
			glbRep, err := BuildMeshTableGLB(outPath, opts)
			if err != nil {
				t.Fatalf("BuildMeshTableGLB(%s): %v", style, err)
			}
			if glbRep.Bytes <= 0 || glbRep.Output != outPath {
				t.Fatalf("unexpected glb report: %+v", glbRep)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != rep.Parts {
				t.Fatalf("round-trip glTF meshes=%d materials=%d (want %d)", len(doc.Meshes), len(doc.Materials), rep.Parts)
			}
		})
	}
}

func TestMeshTableOptionsEffects(t *testing.T) {
	// Planks count changes triangle count on tavern
	o1 := DefaultMeshTableOptionsForStyle(MeshTableStyleTavern)
	o1.Planks = 2
	_, r1, err := BuildMeshTableBuilt(o1)
	if err != nil {
		t.Fatalf("tavern 2 planks: %v", err)
	}
	o2 := o1
	o2.Planks = 6
	_, r2, err := BuildMeshTableBuilt(o2)
	if err != nil {
		t.Fatalf("tavern 6 planks: %v", err)
	}
	if r2.Triangles <= r1.Triangles {
		t.Fatalf("expected more planks to increase triangles: 2=%d, 6=%d", r1.Triangles, r2.Triangles)
	}

	// Shelf adds geometry across every style
	for _, style := range ValidMeshTableStyles() {
		noShelf := DefaultMeshTableOptionsForStyle(style)
		noShelf.Shelf = false
		_, rNo, err := BuildMeshTableBuilt(noShelf)
		if err != nil {
			t.Fatalf("%s no shelf: %v", style, err)
		}
		withShelf := noShelf
		withShelf.Shelf = true
		_, rYes, err := BuildMeshTableBuilt(withShelf)
		if err != nil {
			t.Fatalf("%s with shelf: %v", style, err)
		}
		if rYes.Triangles <= rNo.Triangles {
			t.Fatalf("%s: expected shelf to increase triangles (without=%d, with=%d)", style, rNo.Triangles, rYes.Triangles)
		}
	}

	// Workbench backboard raises BoundsMax[1] and adds triangles
	wbNo := DefaultMeshTableOptionsForStyle(MeshTableStyleWorkbench)
	wbNo.Backboard = false
	_, rWbNo, err := BuildMeshTableBuilt(wbNo)
	if err != nil {
		t.Fatalf("workbench no backboard: %v", err)
	}
	wbYes := wbNo
	wbYes.Backboard = true
	_, rWbYes, err := BuildMeshTableBuilt(wbYes)
	if err != nil {
		t.Fatalf("workbench with backboard: %v", err)
	}
	if rWbYes.BoundsMax[1] <= rWbNo.BoundsMax[1]+0.3 {
		t.Fatalf("expected backboard to raise height: without=%.3f with=%.3f", rWbNo.BoundsMax[1], rWbYes.BoundsMax[1])
	}
	if rWbYes.Triangles <= rWbNo.Triangles {
		t.Fatalf("expected backboard to add triangles: without=%d with=%d", rWbNo.Triangles, rWbYes.Triangles)
	}

	// Banquet runner adds accent material & triangles, and long banquet adds 6 legs
	bqNo := DefaultMeshTableOptionsForStyle(MeshTableStyleBanquet)
	bqNo.Runner = false
	_, rBqNo, err := BuildMeshTableBuilt(bqNo)
	if err != nil {
		t.Fatalf("banquet no runner: %v", err)
	}
	bqYes := bqNo
	bqYes.Runner = true
	_, rBqYes, err := BuildMeshTableBuilt(bqYes)
	if err != nil {
		t.Fatalf("banquet with runner: %v", err)
	}
	if rBqYes.Parts != rBqNo.Parts+1 || rBqYes.Triangles <= rBqNo.Triangles {
		t.Fatalf("expected runner to add accent part & triangles: without=%+v with=%+v", rBqNo, rBqYes)
	}

	bqLong := bqYes
	bqLong.Length = 2.6
	_, rBqLong, err := BuildMeshTableBuilt(bqLong)
	if err != nil {
		t.Fatalf("long banquet: %v", err)
	}
	if rBqLong.Triangles <= rBqYes.Triangles {
		t.Fatalf("expected long banquet (>=2.2m) to add center legs: short=%d long=%d", rBqYes.Triangles, rBqLong.Triangles)
	}

	// Custom color overrides
	colOpts := DefaultMeshTableOptionsForStyle(MeshTableStyleSciFi)
	colOpts.TopColor = "#112233"
	colOpts.LegColor = "#445566"
	colOpts.AccentColor = "#ff3300"
	builtCol, _, err := BuildMeshTableBuilt(colOpts)
	if err != nil {
		t.Fatalf("custom colors: %v", err)
	}
	wantAccent, _ := ParseMeshTableColor("#ff3300")
	for _, p := range builtCol.Drawables[0].Parts {
		if p.Material.Name == "table_accent" {
			if math.Abs(float64(p.Material.BaseColor.X-wantAccent.X)) > 1e-4 {
				t.Fatalf("accent base color mismatch: got %v want %v", p.Material.BaseColor, wantAccent)
			}
			if p.Material.Emissive.X <= p.Material.BaseColor.X {
				t.Fatalf("expected scifi accent emissive > base color, got %v", p.Material.Emissive)
			}
		}
	}
}

func TestMeshTableDeterminism(t *testing.T) {
	opts := DefaultMeshTableOptionsForStyle(MeshTableStyleTavern)
	opts.Seed = 42

	b1, _, err := BuildMeshTableBuilt(opts)
	if err != nil {
		t.Fatalf("build 1: %v", err)
	}
	b2, _, err := BuildMeshTableBuilt(opts)
	if err != nil {
		t.Fatalf("build 2: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("export 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("export 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("expected byte-identical GLB for identical seed")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	b3, _, err := BuildMeshTableBuilt(optsDiff)
	if err != nil {
		t.Fatalf("build 3: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(b3, nil)
	if err != nil {
		t.Fatalf("export 3: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Fatalf("expected different seed to produce different plank geometry")
	}
}

func TestMeshTableValidationErrors(t *testing.T) {
	base := DefaultMeshTableOptions()

	cases := []struct {
		name   string
		mutate func(*MeshTableOptions)
	}{
		{"invalid_style", func(o *MeshTableOptions) { o.Style = "hammock" }},
		{"zero_length", func(o *MeshTableOptions) { o.Length = 0 }},
		{"neg_width", func(o *MeshTableOptions) { o.Width = -1 }},
		{"huge_height", func(o *MeshTableOptions) { o.Height = 50 }},
		{"nan_length", func(o *MeshTableOptions) { o.Length = math.NaN() }},
		{"zero_planks", func(o *MeshTableOptions) { o.Planks = 0 }},
		{"too_many_planks", func(o *MeshTableOptions) { o.Planks = 99 }},
		{"bad_top_color", func(o *MeshTableOptions) { o.TopColor = "not-a-color" }},
		{"bad_leg_color", func(o *MeshTableOptions) { o.LegColor = "#12345" }},
		{"bad_accent_color", func(o *MeshTableOptions) { o.AccentColor = "#gggggg" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mutate(&o)
			if _, _, err := BuildMeshTableBuilt(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := BuildMeshTableGLB("", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
