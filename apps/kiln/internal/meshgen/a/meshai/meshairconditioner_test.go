package meshai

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

func TestMeshAirConditionerAllStylesAndValidity(t *testing.T) {
	styles := []string{"split", "rooftop", "window"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "airconditioner",
				"-style", style,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc maircResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			wantMat := maircDefaultMaterialForStyle(style)
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Material != wantMat || !doc.Brackets ||
				doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < doc.Height*0.95 {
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

			// Verify mesh geometry directly via maircBuild.
			defW, defD, defH := maircStyleDefaults(style)
			built, _, err := maircBuild(maircOptions{
				Style:    style,
				Width:    defW,
				Depth:    defD,
				Height:   defH,
				Brackets: true,
				Material: wantMat,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("maircBuild(%s): %v", style, err)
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

func TestMeshAirConditionerFlagsMaterialsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "airconditioner",
			"-style", "split",
			"-width", "0.95",
			"-depth", "0.38",
			"-height", "0.68",
			"-brackets=true",
			"-material", "weathered",
			"-seed", "77",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=split") ||
			!strings.Contains(stdout.String(), "material=weathered") ||
			!strings.Contains(stdout.String(), "0.95x0.38x0.68m") {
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
	_, repNarrow, err := maircBuild(maircOptions{Style: "rooftop", Width: 1.50, Depth: 0.90, Height: 1.15, Brackets: true, Material: "galvanized", Seed: 3})
	if err != nil {
		t.Fatalf("build narrow: %v", err)
	}
	_, repWide, err := maircBuild(maircOptions{Style: "rooftop", Width: 2.60, Depth: 0.90, Height: 1.15, Brackets: true, Material: "galvanized", Seed: 3})
	if err != nil {
		t.Fatalf("build wide: %v", err)
	}
	if repWide.BoundsMax[0]-repWide.BoundsMin[0] <= repNarrow.BoundsMax[0]-repNarrow.BoundsMin[0]+0.8 {
		t.Fatalf("expected wider X bounds for width=2.60 vs 1.50: wide=%v..%v narrow=%v..%v",
			repWide.BoundsMin, repWide.BoundsMax, repNarrow.BoundsMin, repNarrow.BoundsMax)
	}

	// Brackets toggle check across all styles.
	for _, style := range []string{"split", "rooftop", "window"} {
		defW, defD, defH := maircStyleDefaults(style)
		_, repWith, err := maircBuild(maircOptions{Style: style, Width: defW, Depth: defD, Height: defH, Brackets: true, Seed: 5})
		if err != nil {
			t.Fatalf("build %s with brackets: %v", style, err)
		}
		_, repWithout, err := maircBuild(maircOptions{Style: style, Width: defW, Depth: defD, Height: defH, Brackets: false, Seed: 5})
		if err != nil {
			t.Fatalf("build %s without brackets: %v", style, err)
		}
		if repWithout.Triangles == 0 || repWithout.Triangles >= repWith.Triangles {
			t.Fatalf("style %s: expected -brackets=false to reduce triangles: without=%d with=%d", style, repWithout.Triangles, repWith.Triangles)
		}
	}

	// Material presets check: distinct cabinet colors across presets.
	presets := []string{"white", "beige", "galvanized", "weathered", "dark"}
	seenCols := make(map[[3]float32]string)
	for _, preset := range presets {
		built, rep, err := maircBuild(maircOptions{Style: "split", Width: 0.86, Depth: 0.34, Height: 0.62, Brackets: true, Material: preset, Seed: 1})
		if err != nil {
			t.Fatalf("preset %s failed: %v", preset, err)
		}
		if rep.Material != preset {
			t.Fatalf("preset %s: report material=%q", preset, rep.Material)
		}
		bc := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]float32{bc.X, bc.Y, bc.Z}
		if prev, dup := seenCols[key]; dup {
			t.Fatalf("preset %s shares identical cabinet baseColor with %s: %v", preset, prev, key)
		}
		seenCols[key] = preset
	}
}

func TestMeshAirConditionerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "airconditioner"},
		{"gen", "mesh", "airconditioner", "extra.glb", "-out", outPath},
		{"gen", "mesh", "airconditioner", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "airconditioner", "-material", "marble", "-out", outPath},
		{"gen", "mesh", "airconditioner", "-width", "-1", "-out", outPath},
		{"gen", "mesh", "airconditioner", "-width", "0.10", "-out", outPath},
		{"gen", "mesh", "airconditioner", "-width", "9.0", "-out", outPath},
		{"gen", "mesh", "airconditioner", "-depth", "-0.5", "-out", outPath},
		{"gen", "mesh", "airconditioner", "-depth", "0.10", "-out", outPath},
		{"gen", "mesh", "airconditioner", "-depth", "5.0", "-out", outPath},
		{"gen", "mesh", "airconditioner", "-height", "-1", "-out", outPath},
		{"gen", "mesh", "airconditioner", "-height", "0.10", "-out", outPath},
		{"gen", "mesh", "airconditioner", "-height", "6.0", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
