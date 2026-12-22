package meshban

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBandsawAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name      string
		defMat    string
		bodySlot  string
		minMeshes int
	}{
		{mbndsStyleWoodshop, mbndsMatGreen, "enamel_machine_green", 11},
		{mbndsStyleMetal, mbndsMatBlue, "enamel_machinery_blue", 11},
		{mbndsStyleSawmill, mbndsMatRed, "enamel_foundry_red", 11},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mbndsBuildScene(mbndsOptions{
				Style: tc.name,
				Open:  0,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mbndsBuildScene(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Material != tc.defMat {
				t.Fatalf("default material = %q, want %q", rep.Material, tc.defMat)
			}
			if rep.Meshes < tc.minMeshes || rep.Vertices < 1500 || rep.Triangles < 1000 {
				t.Fatalf("mesh too sparse for %s: meshes=%d verts=%d tris=%d", tc.name, rep.Meshes, rep.Vertices, rep.Triangles)
			}
			reqMats := []string{
				tc.bodySlot,
				"cast_iron_dark",
				"ground_cast_iron_table",
				"extruded_aluminum",
				"black_oxide_steel",
				"industrial_rubber",
				"safety_yellow_enamel",
				"tempered_blade_steel",
				"machined_brass",
				"worklamp_glow",
				"switch_green_glow",
				"switch_red_glow",
			}
			for _, reqMat := range reqMats {
				if !slices.Contains(rep.Materials, reqMat) {
					t.Fatalf("expected material %q in %s materials: %v", reqMat, tc.name, rep.Materials)
				}
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("expected UVs and tangents for %s: hasUVs=%v hasTangents=%v", tc.name, rep.HasUVs, rep.HasTangents)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("expected grounded on y=0 for %s, got minY=%g", tc.name, rep.Bounds.Min[1])
			}
			gotW := rep.Bounds.Max[0] - rep.Bounds.Min[0]
			gotH := rep.Bounds.Max[1] - rep.Bounds.Min[1]
			gotD := rep.Bounds.Max[2] - rep.Bounds.Min[2]
			if math.Abs(gotW-rep.Width) > 1e-3 || math.Abs(gotH-rep.Height) > 1e-3 || math.Abs(gotD-rep.Depth) > 1e-3 {
				t.Fatalf("bounds (%g, %g, %g) do not match target (%g, %g, %g)", gotW, gotH, gotD, rep.Width, rep.Height, rep.Depth)
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					nPos := len(m.Positions)
					if nPos == 0 || len(m.Normals) != nPos || len(m.UVs) != nPos || len(m.Tangents) != nPos {
						t.Fatalf("attribute length mismatch in part %s", part.Material.Name)
					}
					if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid index count %d in part %s", len(m.Indices), part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("non-finite position at %d in %s: %+v", i, part.Material.Name, p)
						}
						n := m.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s: len=%g", i, part.Material.Name, nLen)
						}
						uv := m.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %d in %s: %+v", i, part.Material.Name, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= nPos {
							t.Fatalf("index %d out of range %d in %s", idx, nPos, part.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshBandsawFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical options must yield byte-for-byte identical GLB files.
	dir := t.TempDir()
	glbA := filepath.Join(dir, "det_a.glb")
	glbB := filepath.Join(dir, "det_b.glb")

	opts := mbndsOptions{
		Style:    mbndsStyleWoodshop,
		Material: mbndsMatGrey,
		Width:    0.92,
		Depth:    0.82,
		Height:   1.95,
		Open:     0.75,
		Lit:      true,
		Seed:     42,
	}
	if _, err := mbndsWriteGLB(glbA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mbndsWriteGLB(glbB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	bytesA, err := os.ReadFile(glbA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(glbB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Verify -open swings hinged wheel cover doors outward and -lit=false removes emissives.
	for _, style := range []string{mbndsStyleWoodshop, mbndsStyleMetal, mbndsStyleSawmill} {
		_, repClosed, err := mbndsBuildScene(mbndsOptions{Style: style, Open: 0, Lit: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}
		_, repOpen, err := mbndsBuildScene(mbndsOptions{Style: style, Open: 0.85, Lit: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}
		if repOpen.Bounds == repClosed.Bounds {
			t.Fatalf("%s: expected -open=0.85 to move hinged door bounds relative to -open=0", style)
		}

		_, repDark, err := mbndsBuildScene(mbndsOptions{Style: style, Open: 0, Lit: false, Seed: 5})
		if err != nil {
			t.Fatalf("%s unlit: %v", style, err)
		}
		for _, em := range []string{"worklamp_glow", "switch_green_glow", "switch_red_glow"} {
			if slices.Contains(repDark.Materials, em) {
				t.Fatalf("%s: unexpected emissive %s when -lit=false: %v", style, em, repDark.Materials)
			}
		}
		if !slices.Contains(repDark.Materials, "indicator_off") {
			t.Fatalf("%s: expected indicator_off when -lit=false: %v", style, repDark.Materials)
		}
	}

	// Verify all material presets map cleanly.
	matPresets := []struct {
		preset string
		slot   string
	}{
		{mbndsMatGreen, "enamel_machine_green"},
		{mbndsMatGrey, "enamel_workshop_grey"},
		{mbndsMatBlue, "enamel_machinery_blue"},
		{mbndsMatRed, "enamel_foundry_red"},
		{mbndsMatStainless, "brushed_stainless_body"},
		{mbndsMatWeathered, "enamel_shop_weathered"},
	}
	for _, mp := range matPresets {
		_, rep, err := mbndsBuildScene(mbndsOptions{Style: mbndsStyleSawmill, Material: mp.preset, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("preset %s: %v", mp.preset, err)
		}
		if !slices.Contains(rep.Materials, mp.slot) {
			t.Fatalf("preset %s: expected material %q in %v", mp.preset, mp.slot, rep.Materials)
		}
	}

	// Non-uniform custom dimensions preserve unit normals and grounded bounds.
	built, repDim, err := mbndsBuildScene(mbndsOptions{
		Style:  mbndsStyleMetal,
		Width:  1.75,
		Depth:  0.95,
		Height: 1.45,
		Open:   0,
		Lit:    true,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("custom dims: %v", err)
	}
	if math.Abs((repDim.Bounds.Max[0]-repDim.Bounds.Min[0])-1.75) > 1e-3 ||
		math.Abs((repDim.Bounds.Max[1]-repDim.Bounds.Min[1])-1.45) > 1e-3 ||
		math.Abs((repDim.Bounds.Max[2]-repDim.Bounds.Min[2])-0.95) > 1e-3 {
		t.Fatalf("unexpected custom bounds: %+v", repDim.Bounds)
	}
	for _, dr := range built.Drawables {
		for _, part := range dr.Parts {
			for i, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after non-uniform scale at %d in %s: %g", i, part.Material.Name, nLen)
				}
			}
		}
	}
}

func TestMeshBandsawCLIExecutionAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "woodshop.glb")

	// JSON CLI execution.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "bandsaw",
		"-out", outPath,
		"-style", "woodshop",
		"-material", "green",
		"-width", "0.90",
		"-depth", "0.80",
		"-height", "1.90",
		"-open", "0.5",
		"-lit=true",
		"-seed", "19",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run JSON exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK        bool     `json:"ok"`
		Command   string   `json:"command"`
		Output    string   `json:"output"`
		Style     string   `json:"style"`
		Material  string   `json:"material"`
		Width     float64  `json:"width"`
		Depth     float64  `json:"depth"`
		Height    float64  `json:"height"`
		Open      float64  `json:"open"`
		Lit       bool     `json:"lit"`
		Seed      int64    `json:"seed"`
		Meshes    int      `json:"meshes"`
		Vertices  int      `json:"vertices"`
		Triangles int      `json:"triangles"`
		Materials []string `json:"materials"`
		HasUVs    bool     `json:"hasUVs"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
		t.Fatalf("unexpected json header: %+v", doc)
	}
	if doc.Style != "woodshop" || doc.Material != "green" ||
		math.Abs(doc.Width-0.90) > 1e-6 || math.Abs(doc.Depth-0.80) > 1e-6 || math.Abs(doc.Height-1.90) > 1e-6 ||
		math.Abs(doc.Open-0.5) > 1e-6 || !doc.Lit || doc.Seed != 19 {
		t.Fatalf("unexpected json fields: %+v", doc)
	}
	if doc.Meshes < 11 || doc.Vertices == 0 || doc.Triangles == 0 || !doc.HasUVs {
		t.Fatalf("unexpected mesh stats: %+v", doc)
	}

	// Verify GLB parses cleanly with gltf.Load.
	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Materials) != doc.Meshes {
		t.Fatalf("gltf materials = %d, want %d", len(parsed.Materials), doc.Meshes)
	}

	// Plain-text CLI execution.
	plainOut := filepath.Join(dir, "sawmill.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"gen", "mesh", "bandsaw", "-out", plainOut, "-style", "sawmill", "-material", "stainless", "-lit=false"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=sawmill") || !strings.Contains(stdout.String(), "mat=stainless") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}

	// Error cases.
	errCases := [][]string{
		{"gen", "mesh", "bandsaw"},
		{"gen", "mesh", "bandsaw", "-out", filepath.Join(dir, "bad.glb"), "-style", "laser"},
		{"gen", "mesh", "bandsaw", "-out", filepath.Join(dir, "bad.glb"), "-material", "neon"},
		{"gen", "mesh", "bandsaw", "-out", filepath.Join(dir, "bad.glb"), "-width", "0.1"},
		{"gen", "mesh", "bandsaw", "-out", filepath.Join(dir, "bad.glb"), "-depth", "9.0"},
		{"gen", "mesh", "bandsaw", "-out", filepath.Join(dir, "bad.glb"), "-height", "0.2"},
		{"gen", "mesh", "bandsaw", "-out", filepath.Join(dir, "bad.glb"), "-open", "1.5"},
		{"gen", "mesh", "bandsaw", "-out", filepath.Join(dir, "bad.glb"), "-open", "-0.1"},
		{"gen", "mesh", "bandsaw", "-out", filepath.Join(dir, "bad.glb"), "extra_arg"},
	}
	for _, args := range errCases {
		stdout.Reset()
		stderr.Reset()
		if got := Run(args, nil, &stdout, &stderr); got != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d)", args, got, ExitUsage)
		}
	}
}
