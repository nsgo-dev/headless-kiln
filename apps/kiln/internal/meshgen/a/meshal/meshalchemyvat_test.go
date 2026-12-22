package meshal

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

func TestMeshAlchemyVatAllStylesAndValidity(t *testing.T) {
	styles := []string{"alchemist", "biotank", "arcane"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "alchemyvat",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc malcvResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || math.Abs(doc.Fill-malcvDefaultFill) > 1e-6 || !doc.Lit ||
				doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < doc.Height*0.85 {
				t.Fatalf("style %s height too small: boundsMax=%v height=%.2f", style, doc.BoundsMax, doc.Height)
			}

			// Verify GLB loads cleanly and has 8 materials.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != 8 {
				t.Fatalf("style %s: expected 8 materials, got %d", style, len(g.Materials))
			}

			// Verify mesh geometry directly via malcvBuild.
			defW, defD, defH := malcvStyleDefaults(style)
			built, _, err := malcvBuild(malcvOptions{
				Style:  style,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Fill:   malcvDefaultFill,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("malcvBuild(%s): %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s part %s has invalid counts: pos=%d idx=%d", style, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s part %s mismatched vertex attributes", style, p.Material.Name)
					}
					for i, pos := range m.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s vertex %d non-finite pos: %v", style, p.Material.Name, i, pos)
						}
						n := m.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("style %s part %s vertex %d non-unit normal: %v (len=%v)", style, p.Material.Name, i, n, nl)
						}
						uv := m.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s vertex %d non-finite uv: %v", style, p.Material.Name, i, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s part %s index %d out of range %d", style, p.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshAlchemyVatFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "alchemyvat",
			"-style", "alchemist",
			"-width", "1.40",
			"-depth", "1.40",
			"-height", "2.80",
			"-fill", "0.65",
			"-lit=true",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=alchemist") || !strings.Contains(stdout.String(), "1.40x1.40x2.80m") {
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
		t.Fatalf("expected deterministic byte-identical GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// Custom dimensions check.
	_, repSmall, err := malcvBuild(malcvOptions{Style: "biotank", Width: 0.90, Depth: 0.90, Height: 1.80, Fill: 0.8, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build small: %v", err)
	}
	_, repLarge, err := malcvBuild(malcvOptions{Style: "biotank", Width: 1.80, Depth: 1.80, Height: 3.20, Fill: 0.8, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build large: %v", err)
	}
	if repLarge.BoundsMax[0]-repLarge.BoundsMin[0] <= repSmall.BoundsMax[0]-repSmall.BoundsMin[0]+0.5 {
		t.Fatalf("expected wider bounds for width=1.80 vs 0.90: large=%v..%v small=%v..%v",
			repLarge.BoundsMin, repLarge.BoundsMax, repSmall.BoundsMin, repSmall.BoundsMax)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]+1.0 {
		t.Fatalf("expected taller bounds for height=3.20 vs 1.80: large=%v small=%v", repLarge.BoundsMax, repSmall.BoundsMax)
	}

	// Fill modulation check: -fill=0 removes liquid column and bubbles, reducing submeshes and triangles.
	_, repFull, err := malcvBuild(malcvOptions{Style: "arcane", Width: 1.20, Depth: 1.20, Height: 2.55, Fill: 0.9, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("build full: %v", err)
	}
	_, repEmpty, err := malcvBuild(malcvOptions{Style: "arcane", Width: 1.20, Depth: 1.20, Height: 2.55, Fill: 0.0, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("build empty: %v", err)
	}
	if repEmpty.Submeshes != 7 || repFull.Submeshes != 8 {
		t.Fatalf("expected empty=7 submeshes and full=8 submeshes, got empty=%d full=%d", repEmpty.Submeshes, repFull.Submeshes)
	}
	if repEmpty.Triangles == 0 || repEmpty.Triangles >= repFull.Triangles {
		t.Fatalf("expected -fill=0 to reduce triangles: empty=%d full=%d", repEmpty.Triangles, repFull.Triangles)
	}

	// Lit toggle check: -lit=false zeroes emissive on all materials.
	builtUnlit, _, err := malcvBuild(malcvOptions{Style: "arcane", Width: 1.20, Depth: 1.20, Height: 2.55, Fill: 0.8, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	for _, p := range builtUnlit.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive with -lit=false on %s, got %v", p.Material.Name, p.Material.Emissive)
		}
	}
}

func TestMeshAlchemyVatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "alchemyvat"},
		{"gen", "mesh", "alchemyvat", "extra.glb", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-width", "6.0", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-depth", "0.2", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-depth", "6.0", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-height", "0.4", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-height", "8.0", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-fill", "-0.1", "-o", outPath},
		{"gen", "mesh", "alchemyvat", "-fill", "1.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stdout=%q stderr=%q)", args, ExitUsage, code, stdout.String(), stderr.String())
		}
	}
}
