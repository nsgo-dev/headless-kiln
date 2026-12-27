package meshci

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshCircusTentStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name        string
		wantWidth   float64
		wantDepth   float64
		wantHeight  float64
		wantStripes int
		minMats     int
	}{
		{name: "bigtop", wantWidth: 14.0, wantDepth: 10.0, wantHeight: 8.5, wantStripes: 16, minMats: 8},
		{name: "pavilion", wantWidth: 6.4, wantDepth: 6.4, wantHeight: 6.0, wantStripes: 12, minMats: 8},
		{name: "sideshow", wantWidth: 8.0, wantDepth: 4.6, wantHeight: 4.2, wantStripes: 12, minMats: 8},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mcctCommand}, []string{
				"gen", "mesh", "circus",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh circus %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcctResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Width != tc.wantWidth || doc.Depth != tc.wantDepth ||
				doc.Height != tc.wantHeight || doc.Stripes != tc.wantStripes || !doc.Lit {
				t.Fatalf("style %s defaults mismatch: got %+v", tc.name, doc.mcctReport)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("style %s geometry/material counts too low: %+v", tc.name, doc.mcctReport)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: bounds_min=%v bounds_max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] < tc.wantHeight*0.92 {
				t.Fatalf("style %s unexpected low height: bounds_max=%v want>=%.2f", tc.name, doc.BoundsMax, tc.wantHeight*0.92)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s glb materials=%d, want submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mcctBuild(mcctOptions{
				Style:   doc.Style,
				Width:   doc.Width,
				Depth:   doc.Depth,
				Height:  doc.Height,
				Stripes: doc.Stripes,
				Lit:     doc.Lit,
				Seed:    doc.Seed,
			})
			if err != nil {
				t.Fatalf("mcctBuild(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid counts verts=%d indices=%d", tc.name, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s vertex %d non-finite: %v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
							t.Fatalf("style %s part %s normal %d not unit-length (mag=%v): %v", tc.name, p.Material.Name, i, mag, n)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s uv %d non-finite: %v", tc.name, p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s index %d out of bounds (%d >= %d)", tc.name, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshCircusTentLitToggleAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Verify -lit=true vs -lit=false toggles emissive on marquee bulbs.
	litBuilt, _, err := mcctBuild(mcctOptions{Style: "bigtop", Width: 14, Depth: 10, Height: 8.5, Stripes: 16, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("mcctBuild lit: %v", err)
	}
	unlitBuilt, _, err := mcctBuild(mcctOptions{Style: "bigtop", Width: 14, Depth: 10, Height: 8.5, Stripes: 16, Lit: false, Seed: 3})
	if err != nil {
		t.Fatalf("mcctBuild unlit: %v", err)
	}
	mcctCheckEmissive := func(partsCount int, lit bool, builtParts []struct {
		name string
		emX  float32
	}) {
		found := false
		for _, bp := range builtParts {
			if bp.name == "tent_marquee_bulb" {
				found = true
				if lit && bp.emX <= 0 {
					t.Fatalf("expected positive emissive when lit=true, got %v", bp.emX)
				}
				if !lit && bp.emX != 0 {
					t.Fatalf("expected zero emissive when lit=false, got %v", bp.emX)
				}
			}
		}
		if !found || partsCount < 8 {
			t.Fatalf("tent_marquee_bulb not found (parts=%d)", partsCount)
		}
	}
	var litParts, unlitParts []struct {
		name string
		emX  float32
	}
	for _, p := range litBuilt.Drawables[0].Parts {
		litParts = append(litParts, struct {
			name string
			emX  float32
		}{p.Material.Name, p.Material.Emissive.X})
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		unlitParts = append(unlitParts, struct {
			name string
			emX  float32
		}{p.Material.Name, p.Material.Emissive.X})
	}
	mcctCheckEmissive(len(litParts), true, litParts)
	mcctCheckEmissive(len(unlitParts), false, unlitParts)

	// Determinism: two identical runs must produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_seed2.glb")

	runArgs := func(out string, seed string) string {
		var stdout, stderr bytes.Buffer
		code := clikit.Run([]*clikit.Command{mcctCommand}, []string{
			"gen", "mesh", "circus",
			"-style", "sideshow",
			"-width", "9.5",
			"-depth", "5.2",
			"-height", "4.8",
			"-stripes", "14",
			"-lit=false",
			"-seed", seed,
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run failed (%s): %s", out, stderr.String())
		}
		return stdout.String()
	}

	plain := runArgs(outA, "42")
	runArgs(outB, "42")
	runArgs(outC, "99")

	if !strings.Contains(plain, "style=sideshow") || !strings.Contains(plain, "lit=false") || !strings.Contains(plain, "stripes=14") {
		t.Fatalf("unexpected plain stdout: %q", plain)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLB output")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB geometry")
	}
}

func TestMeshCircusTentValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "circus"}},
		{"positional_arg", []string{"gen", "mesh", "circus", "-o", out, "extra"}},
		{"bad_style", []string{"gen", "mesh", "circus", "-o", out, "-style", "igloo"}},
		{"bad_width", []string{"gen", "mesh", "circus", "-o", out, "-width", "-2"}},
		{"bad_depth", []string{"gen", "mesh", "circus", "-o", out, "-depth", "0"}},
		{"bad_height", []string{"gen", "mesh", "circus", "-o", out, "-height", "-5"}},
		{"stripes_low", []string{"gen", "mesh", "circus", "-o", out, "-stripes", "2"}},
		{"stripes_high", []string{"gen", "mesh", "circus", "-o", out, "-stripes", "40"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := clikit.Run([]*clikit.Command{mcctCommand}, tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("case %s unexpectedly succeeded: stdout=%s", tc.name, stdout.String())
			}
		})
	}
}
