package meshgr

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

func TestMeshGrandfatherAllStylesAndValidity(t *testing.T) {
	styles := []string{"georgian", "gothic", "steampunk"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "grandfatherclock",
				"-style", map[string]string{"georgian": "georgian", "gothic": "gothic-mansion", "steampunk": "steampunk"}[style],
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mgrdfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Lit ||
				math.Abs(doc.Hour-mgrdfDefaultHour) > 1e-6 ||
				math.Abs(doc.Swing-mgrdfDefaultSwing) > 1e-6 ||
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

			// Verify mesh geometry directly via mgrdfBuild.
			defW, defD, defH := mgrdfStyleDefaults(style)
			built, _, err := mgrdfBuild(mgrdfOptions{
				Style:  style,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Hour:   mgrdfDefaultHour,
				Swing:  mgrdfDefaultSwing,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mgrdfBuild(%s): %v", style, err)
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

func TestMeshGrandfatherFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "grandfatherclock",
			"-style", "georgian",
			"-width", "0.64",
			"-depth", "0.38",
			"-height", "2.45",
			"-hour", "3.50",
			"-swing", "-12",
			"-lit=true",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=georgian") || !strings.Contains(stdout.String(), "0.64x0.38x2.45m") {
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
	_, repSmall, err := mgrdfBuild(mgrdfOptions{Style: "gothic", Width: 0.48, Depth: 0.30, Height: 2.00, Hour: 10.15, Swing: 8, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build small: %v", err)
	}
	_, repTall, err := mgrdfBuild(mgrdfOptions{Style: "gothic", Width: 0.78, Depth: 0.44, Height: 3.10, Hour: 10.15, Swing: 8, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build tall: %v", err)
	}
	if repTall.BoundsMax[1] <= repSmall.BoundsMax[1]+0.9 {
		t.Fatalf("expected taller bounds for height=3.10 vs 2.00: tall=%v small=%v", repTall.BoundsMax, repSmall.BoundsMax)
	}
	if repTall.BoundsMax[0]-repTall.BoundsMin[0] <= repSmall.BoundsMax[0]-repSmall.BoundsMin[0]+0.2 {
		t.Fatalf("expected wider bounds for width=0.78 vs 0.48: tall=%v..%v small=%v..%v",
			repTall.BoundsMin, repTall.BoundsMax, repSmall.BoundsMin, repSmall.BoundsMax)
	}

	// -hour flag affects clock hand vertex positions.
	builtH1, _, err := mgrdfBuild(mgrdfOptions{Style: "georgian", Width: 0.56, Depth: 0.32, Height: 2.28, Hour: 0.0, Swing: 0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build hour=0: %v", err)
	}
	builtH2, _, err := mgrdfBuild(mgrdfOptions{Style: "georgian", Width: 0.56, Depth: 0.32, Height: 2.28, Hour: 6.5, Swing: 0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build hour=6.5: %v", err)
	}
	if mgrdfPartsPositionsEqual(builtH1.Drawables[0].Parts[3].Mesh.Positions, builtH2.Drawables[0].Parts[3].Mesh.Positions) {
		t.Fatalf("expected -hour=0.0 and -hour=6.5 to move iron clock hands")
	}

	// -swing flag affects pendulum bob/rod vertex positions.
	builtS1, _, err := mgrdfBuild(mgrdfOptions{Style: "steampunk", Width: 0.60, Depth: 0.36, Height: 2.34, Hour: 10.15, Swing: -14, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build swing=-14: %v", err)
	}
	builtS2, _, err := mgrdfBuild(mgrdfOptions{Style: "steampunk", Width: 0.60, Depth: 0.36, Height: 2.34, Hour: 10.15, Swing: 14, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build swing=14: %v", err)
	}
	if mgrdfPartsPositionsEqual(builtS1.Drawables[0].Parts[2].Mesh.Positions, builtS2.Drawables[0].Parts[2].Mesh.Positions) {
		t.Fatalf("expected -swing=-14 and -swing=14 to move brass pendulum geometry")
	}

	// -lit=false zeroes emissive on all materials.
	builtUnlit, _, err := mgrdfBuild(mgrdfOptions{Style: "steampunk", Width: 0.60, Depth: 0.36, Height: 2.34, Hour: 10.15, Swing: 8, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	for _, p := range builtUnlit.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive with -lit=false on %s, got %v", p.Material.Name, p.Material.Emissive)
		}
	}
}

func mgrdfPartsPositionsEqual[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMeshGrandfatherCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "grandfatherclock", "-style", "georgian"},
		{"gen", "mesh", "grandfatherclock", "-style", "steampunk", "-minute", "30", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "extra.glb", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-width", "0.20", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-width", "2.50", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-depth", "1.50", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-height", "0.90", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-height", "6.00", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-hour", "-0.5", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-hour", "13.0", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-swing", "-20", "-o", outPath},
		{"gen", "mesh", "grandfatherclock", "-style", "georgian", "-swing", "20", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
