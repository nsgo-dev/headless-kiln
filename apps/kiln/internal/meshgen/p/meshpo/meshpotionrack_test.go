package meshpo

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

func TestMeshPotionRackAllStylesAndValidity(t *testing.T) {
	styles := []string{"apothecary", "arcane", "witch"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "potionrack",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mptnrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Lit || doc.Fill != mptnrDefaultFill ||
				doc.Bottles <= 0 || doc.Submeshes < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < doc.Height*0.85 {
				t.Fatalf("style %s height too small: boundsMax=%v height=%.2f", style, doc.BoundsMax, doc.Height)
			}

			// Verify GLB loads cleanly and has all expected materials.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: expected %d materials, got %d", style, doc.Submeshes, len(g.Materials))
			}

			// Verify mesh geometry directly via mptnrBuild.
			defW, defD, defH := mptnrStyleDefaults(style)
			built, _, err := mptnrBuild(mptnrOptions{
				Style:  style,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Fill:   mptnrDefaultFill,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mptnrBuild(%s): %v", style, err)
			}
			hasEmissive := false
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
						hasEmissive = true
					}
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
			if !hasEmissive {
				t.Fatalf("style %s: expected emissive potion material when -lit=true", style)
			}
		})
	}
}

func TestMeshPotionRackFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "potionrack",
			"-style", "apothecary",
			"-width", "1.45",
			"-depth", "0.52",
			"-height", "1.60",
			"-fill", "0.75",
			"-lit=true",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=apothecary") || !strings.Contains(stdout.String(), "1.45x0.52x1.60m") {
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
	_, repNarrow, err := mptnrBuild(mptnrOptions{Style: "apothecary", Width: 0.80, Depth: 0.42, Height: 1.30, Fill: 0.85, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build narrow: %v", err)
	}
	_, repWide, err := mptnrBuild(mptnrOptions{Style: "apothecary", Width: 1.80, Depth: 0.42, Height: 1.30, Fill: 0.85, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build wide: %v", err)
	}
	if repWide.BoundsMax[0]-repWide.BoundsMin[0] <= repNarrow.BoundsMax[0]-repNarrow.BoundsMin[0]+0.8 {
		t.Fatalf("expected wider bounds for width=1.80 vs 0.80: wide=%v..%v narrow=%v..%v",
			repWide.BoundsMin, repWide.BoundsMax, repNarrow.BoundsMin, repNarrow.BoundsMax)
	}

	// Fill density check: -fill=0 produces 0 bottles and fewer triangles than -fill=1.
	_, repEmpty, err := mptnrBuild(mptnrOptions{Style: "arcane", Width: 0.88, Depth: 0.88, Height: 1.56, Fill: 0.0, Lit: true, Seed: 9})
	if err != nil {
		t.Fatalf("build empty: %v", err)
	}
	_, repFull, err := mptnrBuild(mptnrOptions{Style: "arcane", Width: 0.88, Depth: 0.88, Height: 1.56, Fill: 1.0, Lit: true, Seed: 9})
	if err != nil {
		t.Fatalf("build full: %v", err)
	}
	if repEmpty.Bottles != 0 {
		t.Fatalf("expected 0 bottles for -fill=0, got %d", repEmpty.Bottles)
	}
	if repFull.Bottles == 0 || repEmpty.Triangles >= repFull.Triangles {
		t.Fatalf("expected -fill=1 to add bottles and triangles: empty=(%d bottles, %d tris) full=(%d bottles, %d tris)",
			repEmpty.Bottles, repEmpty.Triangles, repFull.Bottles, repFull.Triangles)
	}

	// Lit toggle check: -lit=false zeroes emissive on all materials.
	builtUnlit, _, err := mptnrBuild(mptnrOptions{Style: "witch", Width: 1.24, Depth: 0.48, Height: 1.72, Fill: 0.85, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	for _, p := range builtUnlit.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive with -lit=false on %s, got %v", p.Material.Name, p.Material.Emissive)
		}
	}
}

func TestMeshPotionRackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "potionrack"},
		{"gen", "mesh", "potionrack", "extra.glb", "-o", outPath},
		{"gen", "mesh", "potionrack", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "potionrack", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "potionrack", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "potionrack", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "potionrack", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "potionrack", "-depth", "5.0", "-o", outPath},
		{"gen", "mesh", "potionrack", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "potionrack", "-height", "4.0", "-o", outPath},
		{"gen", "mesh", "potionrack", "-fill", "-0.1", "-o", outPath},
		{"gen", "mesh", "potionrack", "-fill", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
