package meshz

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

func TestMeshZamboniStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"arena", 8},
		{"compact", 8},
		{"vintage", 8},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "zamboni",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mzmbiResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || doc.Dump != 0 ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
				t.Fatalf("style %s degenerate bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, report submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mzmbiBuildScene(mzmbiOptions{
				style: tc.name,
				dump:  0.0,
				lit:   true,
				seed:  1,
			})
			if err != nil {
				t.Fatalf("mzmbiBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %d mismatched attribute counts", tc.name, part.MeshID)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d invalid index count %d", tc.name, part.MeshID, len(part.Mesh.Indices))
					}
					for _, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s non-finite position: %+v", tc.name, p)
						}
					}
					for _, n := range part.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-3 {
							t.Fatalf("style %s non-unit normal %+v (len=%v)", tc.name, n, mag)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s non-finite UV: %+v", tc.name, uv)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s index %d out of range [0, %d)", tc.name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshZamboniDumpAndLitVariations(t *testing.T) {
	// Tilting the snow dump tank should raise the max Y while staying grounded at y = 0.
	_, repFlat, err := mzmbiBuildScene(mzmbiOptions{style: "arena", dump: 0.0, lit: true, seed: 7})
	if err != nil {
		t.Fatalf("flat build failed: %v", err)
	}
	_, repDumped, err := mzmbiBuildScene(mzmbiOptions{style: "arena", dump: 0.85, lit: true, seed: 7})
	if err != nil {
		t.Fatalf("dumped build failed: %v", err)
	}
	if math.Abs(repDumped.BoundsMin[1]) > 1e-4 {
		t.Fatalf("dumped resurfacer not grounded: boundsMin=%v", repDumped.BoundsMin)
	}
	if repDumped.BoundsMax[1] <= repFlat.BoundsMax[1]+0.35 {
		t.Fatalf("expected tilted snow hopper to raise boundsMax.Y significantly: flat=%.3f dumped=%.3f",
			repFlat.BoundsMax[1], repDumped.BoundsMax[1])
	}

	// Verify -lit toggles emissive lighting cleanly.
	builtLit, _, err := mzmbiBuildScene(mzmbiOptions{style: "vintage", dump: 0.2, lit: true, seed: 3})
	if err != nil {
		t.Fatalf("lit build failed: %v", err)
	}
	builtOff, _, err := mzmbiBuildScene(mzmbiOptions{style: "vintage", dump: 0.2, lit: false, seed: 3})
	if err != nil {
		t.Fatalf("unlit build failed: %v", err)
	}

	litEmissiveCount := 0
	for _, part := range builtLit.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			litEmissiveCount++
		}
	}
	if litEmissiveCount < 2 {
		t.Fatalf("expected at least 2 emissive materials when lit=true, got %d", litEmissiveCount)
	}

	for _, part := range builtOff.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X != 0 || e.Y != 0 || e.Z != 0 {
			t.Fatalf("expected zero emissive when lit=false, got %+v on %s", e, part.Material.Name)
		}
	}
}

func TestMeshZamboniFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "zamboni",
			"-style", "compact",
			"-width", "1.80",
			"-depth", "3.40",
			"-height", "2.05",
			"-dump", "0.45",
			"-lit=false",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=compact") || !strings.Contains(stdout.String(), "dump=0.45") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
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
		t.Fatalf("expected deterministic byte-identical GLBs, got different outputs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshZamboniValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "zamboni"}},
		{"positional arg", []string{"gen", "mesh", "zamboni", "-o", out, "extra"}},
		{"invalid style", []string{"gen", "mesh", "zamboni", "-style", "hover", "-o", out}},
		{"negative width", []string{"gen", "mesh", "zamboni", "-width", "-1", "-o", out}},
		{"zero depth", []string{"gen", "mesh", "zamboni", "-depth", "0", "-o", out}},
		{"negative height", []string{"gen", "mesh", "zamboni", "-height", "-0.5", "-o", out}},
		{"dump below 0", []string{"gen", "mesh", "zamboni", "-dump", "-0.1", "-o", out}},
		{"dump above 1", []string{"gen", "mesh", "zamboni", "-dump", "1.2", "-o", out}},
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
