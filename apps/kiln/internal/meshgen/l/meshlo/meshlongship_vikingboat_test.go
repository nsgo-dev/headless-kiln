package meshlo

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

func TestMeshVikingBoatAllStylesAndValidity(t *testing.T) {
	styles := []string{"rowed-drakkar", "rowed-knarr", "karve"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "longship",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mvkbtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			defW, defD, defH, defShields := mvkbtStyleDefaults(strings.TrimPrefix(style, "rowed-"))
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Shields != defShields || !doc.Sails || !doc.Oars ||
				doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= defH*2.0 {
				t.Fatalf("style %s height too small for mast/prow: boundsMax=%v freeboard=%.2f", style, doc.BoundsMax, defH)
			}

			// Verify GLB loads cleanly and has multi-material PBR definitions.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) < 7 {
				t.Fatalf("style %s: expected >= 7 materials, got %d", style, len(g.Materials))
			}

			// Verify mesh geometry directly via mvkbtBuild.
			built, _, err := mvkbtBuild(mvkbtOptions{
				Style:   strings.TrimPrefix(style, "rowed-"),
				Width:   defW,
				Depth:   defD,
				Height:  defH,
				Shields: defShields,
				Sails:   true,
				Oars:    true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mvkbtBuild(%s): %v", style, err)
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

func TestMeshVikingBoatFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "longship",
			"-style", "rowed-drakkar",
			"-width", "3.80",
			"-depth", "17.50",
			"-height", "1.55",
			"-shield-count", "12",
			"-sails=true",
			"-oars=true",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=rowed-drakkar") || !strings.Contains(stdout.String(), "shields=12") {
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

	// Shields variation: 0 shields vs 10 shields changes triangle count cleanly.
	_, repNoShields, err := mvkbtBuild(mvkbtOptions{Style: "drakkar", Width: 3.60, Depth: 16.00, Height: 1.45, Shields: 0, Sails: true, Oars: true, Seed: 1})
	if err != nil {
		t.Fatalf("build 0 shields: %v", err)
	}
	_, repWithShields, err := mvkbtBuild(mvkbtOptions{Style: "drakkar", Width: 3.60, Depth: 16.00, Height: 1.45, Shields: 10, Sails: true, Oars: true, Seed: 1})
	if err != nil {
		t.Fatalf("build 10 shields: %v", err)
	}
	if repNoShields.Triangles == 0 || repNoShields.Triangles >= repWithShields.Triangles {
		t.Fatalf("expected -shields=0 to reduce triangles: noShields=%d withShields=%d", repNoShields.Triangles, repWithShields.Triangles)
	}

	// Sails variation: furled (-sails=false) vs hoisted (-sails=true) changes triangle count.
	_, repFurled, err := mvkbtBuild(mvkbtOptions{Style: "knarr", Width: 4.60, Depth: 13.50, Height: 2.05, Shields: 4, Sails: false, Oars: true, Seed: 2})
	if err != nil {
		t.Fatalf("build furled: %v", err)
	}
	_, repHoisted, err := mvkbtBuild(mvkbtOptions{Style: "knarr", Width: 4.60, Depth: 13.50, Height: 2.05, Shields: 4, Sails: true, Oars: true, Seed: 2})
	if err != nil {
		t.Fatalf("build hoisted: %v", err)
	}
	if repFurled.Triangles == 0 || repFurled.Triangles >= repHoisted.Triangles {
		t.Fatalf("expected -sails=false to reduce triangles: furled=%d hoisted=%d", repFurled.Triangles, repHoisted.Triangles)
	}

	// Oars variation: stowed (-oars=false) vs deployed (-oars=true) reduces lateral beam span and triangles.
	_, repNoOars, err := mvkbtBuild(mvkbtOptions{Style: "karve", Width: 3.10, Depth: 11.50, Height: 1.25, Shields: 6, Sails: true, Oars: false, Seed: 3})
	if err != nil {
		t.Fatalf("build no oars: %v", err)
	}
	_, repWithOars, err := mvkbtBuild(mvkbtOptions{Style: "karve", Width: 3.10, Depth: 11.50, Height: 1.25, Shields: 6, Sails: true, Oars: true, Seed: 3})
	if err != nil {
		t.Fatalf("build with oars: %v", err)
	}
	if repNoOars.Triangles >= repWithOars.Triangles {
		t.Fatalf("expected -oars=false to reduce triangles: noOars=%d withOars=%d", repNoOars.Triangles, repWithOars.Triangles)
	}
	if repWithOars.BoundsMax[0]-repWithOars.BoundsMin[0] <= repNoOars.BoundsMax[0]-repNoOars.BoundsMin[0] {
		t.Fatalf("expected deployed oars to widen X span: withOars=%v..%v noOars=%v..%v",
			repWithOars.BoundsMin, repWithOars.BoundsMax, repNoOars.BoundsMin, repNoOars.BoundsMax)
	}
}

func TestMeshVikingBoatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "longship", "-style", "rowed-drakkar"},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "-width", "12.0", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "-depth", "2.0", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "-depth", "50.0", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "-height", "9.0", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "-shield-count", "-2", "-o", outPath},
		{"gen", "mesh", "longship", "-style", "rowed-drakkar", "-shield-count", "15", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
