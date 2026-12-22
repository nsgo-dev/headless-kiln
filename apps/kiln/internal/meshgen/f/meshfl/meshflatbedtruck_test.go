package meshfl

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

func TestMeshFlatbedTruckAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name     string
		cabMat   string
		cargoMat string
		minMats  int
	}{
		{mflbtStyleUtility, "cab_paint_blue", "cargo_lumber_crate", 10},
		{mflbtStyleSemi, "cab_paint_red", "cargo_lumber_crate", 10},
		{mflbtStyleFarm, "cab_paint_weathered", "golden_hay_bale", 10},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mflbtBuildScene(mflbtOptions{
				Style:  tc.name,
				Loaded: true,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mflbtBuildScene(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Meshes < tc.minMats || rep.Vertices < 1500 || rep.Triangles < 1000 {
				t.Fatalf("mesh too sparse for %s: meshes=%d verts=%d tris=%d", tc.name, rep.Meshes, rep.Vertices, rep.Triangles)
			}
			for _, reqMat := range []string{tc.cabMat, tc.cargoMat, "weathered_oak_deck", "chassis_dark_steel", "tire_rubber", "ratchet_strap_yellow", "headlight_glow", "taillight_glow", "marker_amber_glow"} {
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

func TestMeshFlatbedTruckFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical options must yield byte-for-byte identical GLB files.
	dir := t.TempDir()
	glbA := filepath.Join(dir, "det_a.glb")
	glbB := filepath.Join(dir, "det_b.glb")

	opts := mflbtOptions{
		Style:  mflbtStyleSemi,
		Width:  2.70,
		Depth:  15.20,
		Height: 3.70,
		Loaded: true,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mflbtWriteGLB(glbA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mflbtWriteGLB(glbB, opts); err != nil {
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

	// Verify -loaded=false removes cargo & tie-down straps and reduces triangles,
	// and -lit=false removes emissive lamp materials in favor of lamp_lens_off.
	for _, style := range []string{mflbtStyleUtility, mflbtStyleSemi, mflbtStyleFarm} {
		_, repFull, err := mflbtBuildScene(mflbtOptions{Style: style, Loaded: true, Lit: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s full: %v", style, err)
		}
		_, repEmpty, err := mflbtBuildScene(mflbtOptions{Style: style, Loaded: false, Lit: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s empty: %v", style, err)
		}
		if slices.Contains(repEmpty.Materials, "ratchet_strap_yellow") {
			t.Fatalf("%s: unexpected ratchet_strap_yellow when -loaded=false: %v", style, repEmpty.Materials)
		}
		if repEmpty.Triangles >= repFull.Triangles {
			t.Fatalf("%s: expected fewer triangles when -loaded=false: %d >= %d", style, repEmpty.Triangles, repFull.Triangles)
		}

		_, repDark, err := mflbtBuildScene(mflbtOptions{Style: style, Loaded: true, Lit: false, Seed: 5})
		if err != nil {
			t.Fatalf("%s unlit: %v", style, err)
		}
		for _, em := range []string{"headlight_glow", "taillight_glow", "marker_amber_glow"} {
			if slices.Contains(repDark.Materials, em) {
				t.Fatalf("%s: unexpected emissive %s when -lit=false: %v", style, em, repDark.Materials)
			}
		}
		if !slices.Contains(repDark.Materials, "lamp_lens_off") {
			t.Fatalf("%s: expected lamp_lens_off when -lit=false: %v", style, repDark.Materials)
		}
	}

	// Non-uniform custom dimensions preserve unit normals and grounded bounds.
	built, repDim, err := mflbtBuildScene(mflbtOptions{
		Style:  mflbtStyleFarm,
		Width:  2.80,
		Depth:  7.40,
		Height: 3.10,
		Loaded: true,
		Lit:    true,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("custom dims: %v", err)
	}
	if math.Abs((repDim.Bounds.Max[0]-repDim.Bounds.Min[0])-2.80) > 1e-3 ||
		math.Abs((repDim.Bounds.Max[1]-repDim.Bounds.Min[1])-3.10) > 1e-3 ||
		math.Abs((repDim.Bounds.Max[2]-repDim.Bounds.Min[2])-7.40) > 1e-3 {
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

func TestMeshFlatbedTruckCLIExecutionAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "utility.glb")

	// JSON CLI execution.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "flatbedtruck",
		"-o", outPath,
		"-style", "utility",
		"-width", "2.40",
		"-depth", "7.00",
		"-height", "2.70",
		"-loaded=true",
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
		Width     float64  `json:"width"`
		Depth     float64  `json:"depth"`
		Height    float64  `json:"height"`
		Loaded    bool     `json:"loaded"`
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
	if doc.Style != "utility" || math.Abs(doc.Width-2.40) > 1e-6 || math.Abs(doc.Depth-7.00) > 1e-6 || math.Abs(doc.Height-2.70) > 1e-6 || !doc.Loaded || !doc.Lit || doc.Seed != 19 {
		t.Fatalf("unexpected json fields: %+v", doc)
	}
	if doc.Meshes < 9 || doc.Vertices == 0 || doc.Triangles == 0 || !doc.HasUVs {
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
	plainOut := filepath.Join(dir, "farm.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"gen", "mesh", "flatbedtruck", "-o", plainOut, "-style", "farm", "-loaded=false", "-lit=false"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=farm") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}

	// Error cases.
	errCases := [][]string{
		{"gen", "mesh", "flatbedtruck"},
		{"gen", "mesh", "flatbedtruck", "-o", filepath.Join(dir, "bad.glb"), "-style", "hovercraft"},
		{"gen", "mesh", "flatbedtruck", "-o", filepath.Join(dir, "bad.glb"), "-width", "0.5"},
		{"gen", "mesh", "flatbedtruck", "-o", filepath.Join(dir, "bad.glb"), "-depth", "99.0"},
		{"gen", "mesh", "flatbedtruck", "-o", filepath.Join(dir, "bad.glb"), "-height", "0.2"},
		{"gen", "mesh", "flatbedtruck", "-o", filepath.Join(dir, "bad.glb"), "extra_arg"},
	}
	for _, args := range errCases {
		stdout.Reset()
		stderr.Reset()
		if got := Run(args, nil, &stdout, &stderr); got != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d)", args, got, ExitUsage)
		}
	}
}
