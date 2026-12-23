package meshbo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshRowboatCraftAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		style        string
		minSubmeshes int
		minPlanks    int
		minRibs      int
		requiredMats []string
	}{
		{"dinghy", "dinghy", 6, 18, 7, []string{"rowboat_oak_hull", "rowboat_tar_waterline", "rowboat_timber_trim", "rowboat_iron_metal", "rowboat_rope", "rowboat_leather"}},
		{"skiff", "river-skiff", 7, 18, 8, []string{"rowboat_oak_hull", "rowboat_paint_hull", "rowboat_timber_trim", "rowboat_iron_metal", "rowboat_gold_trim", "rowboat_rope", "rowboat_leather"}},
		{"shallop", "shallop", 7, 20, 9, []string{"rowboat_oak_hull", "rowboat_timber_trim", "rowboat_gold_trim", "rowboat_rope", "rowboat_leather", "rowboat_cushion", "rowboat_lantern_glow"}},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "boat",
				"-style", tc.style,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh boat %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrwbtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Style != tc.name || !doc.Oars {
				t.Fatalf("expected style %q with oars=true, got style=%q oars=%t", tc.name, doc.Style, doc.Oars)
			}
			if doc.PlankCount < tc.minPlanks || doc.RibCount < tc.minRibs {
				t.Fatalf("unexpected plank/rib counts: planks=%d ribs=%d", doc.PlankCount, doc.RibCount)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if len(doc.Materials) != doc.Submeshes {
				t.Fatalf("materials count %d != submeshes %d", len(doc.Materials), doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded BoundsMin.Y == 0, got %v", doc.BoundsMin[1])
			}

			matSet := make(map[string]bool, len(doc.Materials))
			for _, m := range doc.Materials {
				matSet[m] = true
			}
			for _, req := range tc.requiredMats {
				if !matSet[req] {
					t.Fatalf("style %s missing required material %q (have %v)", tc.name, req, doc.Materials)
				}
			}

			defW, defD, defH := mrwbtDefaultDims(tc.name)
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-defW) > 1e-3 || math.Abs(gotH-defH) > 1e-3 || math.Abs(gotD-defD) > 1e-3 {
				t.Fatalf("bounds extent (%.4f, %.4f, %.4f) != default (%.4f, %.4f, %.4f)", gotW, gotH, gotD, defW, defH, defD)
			}

			// Verify GLB loads cleanly via gltf.Load.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}

			// Direct builder check for finite positions, unit normals, finite UVs, and valid indices.
			built, _, err := mrwbtBuild(mrwbtOptions{
				Style:  tc.name,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Oars:   true,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mrwbtBuild(%s): %v", tc.name, err)
			}
			hasLanternGlow := false
			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
					if p.Material.Name == "rowboat_lantern_glow" && (p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0) {
						hasLanternGlow = true
					}
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %d attribute length mismatch: pos=%d nrm=%d uv=%d", pi, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %d invalid index count: %d", pi, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %d index %d out of range [0,%d)", pi, idx, nVerts)
						}
					}
					for vi, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %d vert %d non-finite pos: %+v", pi, vi, pos)
						}
					}
					for vi, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %d vert %d non-unit normal len=%v (%+v)", pi, vi, l, nrm)
						}
					}
					for vi, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %d vert %d non-finite uv: %+v", pi, vi, uv)
						}
					}
				}
			}
			if tc.name == "shallop" && !hasLanternGlow {
				t.Fatalf("expected emissive rowboat_lantern_glow submesh on shallop")
			}
		})
	}
}

func TestMeshRowboatCraftOarsToggleAndCustomDimensions(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "boat",
		"-style", "river-skiff",
		"-beam", "1.80",
		"-length", "4.40",
		"-height", "0.85",
		"-oars=false",
		"-seed", "42",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("custom skiff failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=river-skiff") || !strings.Contains(stdout.String(), "oars=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	built, rep, err := mrwbtBuild(mrwbtOptions{
		Style:  "skiff",
		Width:  1.80,
		Depth:  4.40,
		Height: 0.85,
		Oars:   false,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("mrwbtBuild custom: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded custom rowboat, BoundsMin=%v", rep.BoundsMin)
	}
	if math.Abs((rep.BoundsMax[0]-rep.BoundsMin[0])-1.80) > 1e-3 ||
		math.Abs((rep.BoundsMax[1]-rep.BoundsMin[1])-0.85) > 1e-3 ||
		math.Abs((rep.BoundsMax[2]-rep.BoundsMin[2])-4.40) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
	}

	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name == "rowboat_leather" {
				t.Fatalf("expected no rowboat_leather submesh when -oars=false")
			}
		}
	}

	// Verify -oars=true adds triangles and vertices across all styles.
	for _, style := range []string{"dinghy", "skiff", "shallop"} {
		w, d, h := mrwbtDefaultDims(style)
		_, repNoOars, err := mrwbtBuild(mrwbtOptions{Style: style, Width: w, Depth: d, Height: h, Oars: false, Seed: 7})
		if err != nil {
			t.Fatalf("build %s no-oars: %v", style, err)
		}
		_, repWithOars, err := mrwbtBuild(mrwbtOptions{Style: style, Width: w, Depth: d, Height: h, Oars: true, Seed: 7})
		if err != nil {
			t.Fatalf("build %s with-oars: %v", style, err)
		}
		if repWithOars.Triangles <= repNoOars.Triangles || repWithOars.Vertices <= repNoOars.Vertices {
			t.Fatalf("%s: expected oars=true to add geometry (verts %d vs %d, tris %d vs %d)",
				style, repWithOars.Vertices, repNoOars.Vertices, repWithOars.Triangles, repNoOars.Triangles)
		}
	}
}

func TestMeshRowboatCraftDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "133"},
		{outB, "133"},
		{outC, "999"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "boat",
			"-style", "dinghy",
			"-seed", tc.seed,
			"-o", tc.out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed %s failed: exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected identical GLB bytes for identical seed 133")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seeds 133 vs 999")
	}
}

func TestMeshRowboatCraftValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "boat", "-style", "dinghy"}},
		{"boat_only_flag", []string{"gen", "mesh", "boat", "-style", "shallop", "-o", out, "-sail"}},
		{"rowboat_only_flag", []string{"gen", "mesh", "boat", "-style", "longboat", "-o", out, "-height", "1"}},
		{"bad_width", []string{"gen", "mesh", "boat", "-style", "dinghy", "-o", out, "-beam", "-1"}},
		{"bad_depth", []string{"gen", "mesh", "boat", "-style", "dinghy", "-o", out, "-length", "999"}},
		{"bad_height", []string{"gen", "mesh", "boat", "-style", "dinghy", "-o", out, "-height", "0.01"}},
		{"positional_arg", []string{"gen", "mesh", "boat", "-style", "dinghy", "-o", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
