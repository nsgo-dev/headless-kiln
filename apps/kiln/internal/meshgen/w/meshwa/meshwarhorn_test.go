package meshwa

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

func TestMeshWarHornAllStylesAndValidity(t *testing.T) {
	styles := []string{"norse", "royal", "dwarven"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "warhorn",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mwrhnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Stand ||
				doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.1 {
				t.Fatalf("style %s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			// Verify GLB loads cleanly and has 7 materials.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != 7 {
				t.Fatalf("style %s: expected 7 materials, got %d", style, len(g.Materials))
			}

			// Verify mesh geometry directly via mwrhnBuild.
			defW, defD, defH := mwrhnStyleDefaults(style)
			built, _, err := mwrhnBuild(mwrhnOptions{
				Style:  style,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Stand:  true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mwrhnBuild(%s): %v", style, err)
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

func TestMeshWarHornStandDimensionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "warhorn",
			"-style", "royal",
			"-width", "1.45",
			"-depth", "0.48",
			"-height", "0.76",
			"-stand=true",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=royal") || !strings.Contains(stdout.String(), "1.45x0.48x0.76m") {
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
	_, repNarrow, err := mwrhnBuild(mwrhnOptions{Style: "norse", Width: 0.70, Depth: 0.35, Height: 0.50, Stand: true, Seed: 7})
	if err != nil {
		t.Fatalf("build narrow: %v", err)
	}
	_, repWide, err := mwrhnBuild(mwrhnOptions{Style: "norse", Width: 1.50, Depth: 0.35, Height: 0.50, Stand: true, Seed: 7})
	if err != nil {
		t.Fatalf("build wide: %v", err)
	}
	if repWide.BoundsMax[0]-repWide.BoundsMin[0] <= repNarrow.BoundsMax[0]-repNarrow.BoundsMin[0]+0.4 {
		t.Fatalf("expected wider bounds for width=1.50 vs 0.70: wide=%v..%v narrow=%v..%v",
			repWide.BoundsMin, repWide.BoundsMax, repNarrow.BoundsMin, repNarrow.BoundsMax)
	}

	// Stand toggle check across all 3 styles: -stand=false produces fewer triangles,
	// omits the stand submesh, and remains grounded at y = 0.
	for _, style := range []string{"norse", "royal", "dwarven"} {
		defW, defD, defH := mwrhnStyleDefaults(style)
		_, repWithStand, err := mwrhnBuild(mwrhnOptions{Style: style, Width: defW, Depth: defD, Height: defH, Stand: true, Seed: 5})
		if err != nil {
			t.Fatalf("build %s with stand: %v", style, err)
		}
		_, repNoStand, err := mwrhnBuild(mwrhnOptions{Style: style, Width: defW, Depth: defD, Height: defH, Stand: false, Seed: 5})
		if err != nil {
			t.Fatalf("build %s no stand: %v", style, err)
		}
		if repNoStand.Triangles == 0 || repNoStand.Triangles >= repWithStand.Triangles {
			t.Fatalf("%s: expected -stand=false to reduce triangles: noStand=%d withStand=%d", style, repNoStand.Triangles, repWithStand.Triangles)
		}
		if repNoStand.Submeshes != 6 {
			t.Fatalf("%s: expected 6 submeshes with -stand=false, got %d (%v)", style, repNoStand.Submeshes, repNoStand.Materials)
		}
		if math.Abs(repNoStand.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s: -stand=false not grounded on y=0: boundsMin=%v", style, repNoStand.BoundsMin)
		}
	}
}

func TestMeshWarHornCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "warhorn"},
		{"gen", "mesh", "warhorn", "extra.glb", "-o", outPath},
		{"gen", "mesh", "warhorn", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "warhorn", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "warhorn", "-width", "0.10", "-o", outPath},
		{"gen", "mesh", "warhorn", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "warhorn", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "warhorn", "-depth", "0.05", "-o", outPath},
		{"gen", "mesh", "warhorn", "-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "warhorn", "-height", "0.05", "-o", outPath},
		{"gen", "mesh", "warhorn", "-height", "9.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
