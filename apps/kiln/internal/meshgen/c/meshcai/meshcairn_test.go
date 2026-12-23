package meshcai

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

func TestMeshCairnAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minStones    int
	}{
		{"trail", 4, 20},
		{"inukshuk", 3, 18},
		{"burial", 5, 40},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "cairn",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh cairn %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcrnCairnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Style != tc.name {
				t.Fatalf("expected style %q, got %q", tc.name, doc.Style)
			}
			if doc.StoneCount < tc.minStones {
				t.Fatalf("expected >= %d stones, got %d", tc.minStones, doc.StoneCount)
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

			defW, defD, defH := mcrnCairnDefaultDims(tc.name)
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
			built, _, err := mcrnCairnBuild(mcrnCairnOptions{
				Style:  tc.name,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Moss:   mcrnCairnDefaultMoss,
				Glow:   false,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mcrnCairnBuild(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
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
		})
	}
}

func TestMeshCairnFlagsGlowMossAndDimensions(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cairn",
		"-style", "burial",
		"-width", "3.5",
		"-depth", "3.2",
		"-height", "2.9",
		"-moss", "0",
		"-glow",
		"-seed", "42",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("custom burial failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=burial") || !strings.Contains(stdout.String(), "glow=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	built, rep, err := mcrnCairnBuild(mcrnCairnOptions{
		Style:  "burial",
		Width:  3.5,
		Depth:  3.2,
		Height: 2.9,
		Moss:   0,
		Glow:   true,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("mcrnCairnBuild custom: %v", err)
	}
	if math.Abs((rep.BoundsMax[0]-rep.BoundsMin[0])-3.5) > 1e-3 ||
		math.Abs((rep.BoundsMax[1]-rep.BoundsMin[1])-2.9) > 1e-3 ||
		math.Abs((rep.BoundsMax[2]-rep.BoundsMin[2])-3.2) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
	}

	hasMoss := false
	hasGlowRune := false
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name == "cairn_moss" {
				hasMoss = true
			}
			if p.Material.Name == "cairn_rune_glow" && (p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0) {
				hasGlowRune = true
			}
		}
	}
	if hasMoss {
		t.Fatalf("expected no moss submesh when -moss=0")
	}
	if !hasGlowRune {
		t.Fatalf("expected emissive cairn_rune_glow submesh when -glow=true")
	}

	// Verify -glow adds rune geometry to trail and inukshuk styles as well.
	for _, style := range []string{"trail", "inukshuk"} {
		w, d, h := mcrnCairnDefaultDims(style)
		_, repNoGlow, err := mcrnCairnBuild(mcrnCairnOptions{Style: style, Width: w, Depth: d, Height: h, Moss: 0.4, Glow: false, Seed: 7})
		if err != nil {
			t.Fatalf("build %s no-glow: %v", style, err)
		}
		_, repGlow, err := mcrnCairnBuild(mcrnCairnOptions{Style: style, Width: w, Depth: d, Height: h, Moss: 0.4, Glow: true, Seed: 7})
		if err != nil {
			t.Fatalf("build %s glow: %v", style, err)
		}
		if repGlow.Triangles <= repNoGlow.Triangles {
			t.Fatalf("%s: expected glow=true to add rune triangles (%d vs %d)", style, repGlow.Triangles, repNoGlow.Triangles)
		}
	}
}

func TestMeshCairnDeterminism(t *testing.T) {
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
			"gen", "mesh", "cairn",
			"-style", "inukshuk",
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

func TestMeshCairnValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "cairn"}},
		{"bad_style", []string{"gen", "mesh", "cairn", "-o", out, "-style", "pyramid"}},
		{"bad_width", []string{"gen", "mesh", "cairn", "-o", out, "-width", "-1"}},
		{"bad_depth", []string{"gen", "mesh", "cairn", "-o", out, "-depth", "999"}},
		{"bad_height", []string{"gen", "mesh", "cairn", "-o", out, "-height", "0.01"}},
		{"bad_moss_high", []string{"gen", "mesh", "cairn", "-o", out, "-moss", "1.5"}},
		{"bad_moss_low", []string{"gen", "mesh", "cairn", "-o", out, "-moss", "-0.1"}},
		{"positional_arg", []string{"gen", "mesh", "cairn", "-o", out, "extra"}},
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
