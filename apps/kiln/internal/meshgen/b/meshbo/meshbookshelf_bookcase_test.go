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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshBookcaseAllStylesAndValidity(t *testing.T) {
	styles := []string{"wizard", "victorian", "rustic"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mbkcsCommand}, []string{
				"gen", "mesh", "bookshelf",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mbkcsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Shelves != mbkcsDefaultShelves ||
				math.Abs(doc.Fill-mbkcsDefaultFill) > 1e-6 ||
				doc.Submeshes < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < doc.Height-1e-3 {
				t.Fatalf("style %s height too small: boundsMax=%v height=%.2f", style, doc.BoundsMax, doc.Height)
			}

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

			defW, defD, defH := mbkcsStyleDefaults(style)
			built, _, err := mbkcsBuild(mbkcsOptions{
				Style:   style,
				Width:   defW,
				Depth:   defD,
				Height:  defH,
				Fill:    mbkcsDefaultFill,
				Shelves: mbkcsDefaultShelves,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mbkcsBuild(%s): %v", style, err)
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

func TestMeshBookcaseFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mbkcsCommand}, []string{
			"gen", "mesh", "bookshelf",
			"-style", "wizard",
			"-width", "1.95",
			"-depth", "0.52",
			"-height", "3.10",
			"-fill", "0.85",
			"-shelves", "6",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=wizard") || !strings.Contains(stdout.String(), "1.95x0.52x3.10m") {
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
	_, repNarrow, err := mbkcsBuild(mbkcsOptions{Style: "victorian", Width: 1.00, Depth: 0.40, Height: 2.20, Fill: 0.8, Shelves: 5, Seed: 3})
	if err != nil {
		t.Fatalf("build narrow: %v", err)
	}
	_, repWide, err := mbkcsBuild(mbkcsOptions{Style: "victorian", Width: 2.10, Depth: 0.40, Height: 2.20, Fill: 0.8, Shelves: 5, Seed: 3})
	if err != nil {
		t.Fatalf("build wide: %v", err)
	}
	if repWide.BoundsMax[0]-repWide.BoundsMin[0] <= repNarrow.BoundsMax[0]-repNarrow.BoundsMin[0]+0.8 {
		t.Fatalf("expected wider bounds for width=2.10 vs 1.00: wide=%v..%v narrow=%v..%v",
			repWide.BoundsMin, repWide.BoundsMax, repNarrow.BoundsMin, repNarrow.BoundsMax)
	}

	// Fill density check: -fill 0 produces substantially fewer triangles than -fill 0.9.
	_, repEmpty, err := mbkcsBuild(mbkcsOptions{Style: "rustic", Width: 1.32, Depth: 0.40, Height: 2.04, Fill: 0.0, Shelves: 5, Seed: 5})
	if err != nil {
		t.Fatalf("build empty: %v", err)
	}
	_, repFull, err := mbkcsBuild(mbkcsOptions{Style: "rustic", Width: 1.32, Depth: 0.40, Height: 2.04, Fill: 0.9, Shelves: 5, Seed: 5})
	if err != nil {
		t.Fatalf("build full: %v", err)
	}
	if repEmpty.Triangles == 0 || repEmpty.Triangles >= repFull.Triangles {
		t.Fatalf("expected fill=0 to have fewer triangles than fill=0.9: empty=%d full=%d", repEmpty.Triangles, repFull.Triangles)
	}

	// Shelves count check: 7 shelves produces more triangles than 3 shelves.
	_, repFew, err := mbkcsBuild(mbkcsOptions{Style: "wizard", Width: 1.64, Depth: 0.46, Height: 2.86, Fill: 0.8, Shelves: 3, Seed: 9})
	if err != nil {
		t.Fatalf("build 3 shelves: %v", err)
	}
	_, repMany, err := mbkcsBuild(mbkcsOptions{Style: "wizard", Width: 1.64, Depth: 0.46, Height: 2.86, Fill: 0.8, Shelves: 7, Seed: 9})
	if err != nil {
		t.Fatalf("build 7 shelves: %v", err)
	}
	if repMany.Triangles <= repFew.Triangles {
		t.Fatalf("expected 7 shelves to have more triangles than 3 shelves: 7=%d 3=%d", repMany.Triangles, repFew.Triangles)
	}
}

func TestMeshBookcaseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bookshelf"},
		{"gen", "mesh", "bookshelf", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-width", "0.3", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-depth", "3.0", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-height", "8.0", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-fill", "-0.1", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-fill", "1.5", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-shelves", "2", "-o", outPath},
		{"gen", "mesh", "bookshelf", "-shelves", "8", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := clikit.Run([]*clikit.Command{mbkcsCommand}, args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%q)", args, ExitUsage, code, stderr.String())
		}
	}
}
