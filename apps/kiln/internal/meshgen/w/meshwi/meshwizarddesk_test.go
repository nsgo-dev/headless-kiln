package meshwi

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

func TestMeshWizardDeskAllStylesAndValidity(t *testing.T) {
	styles := []string{"archmage", "astrologer", "enchanter"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "wizarddesk",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mwzdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Props || !doc.Glow ||
				doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < doc.Height {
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

			// Verify mesh geometry directly via mwzdBuild.
			defW, defD, defH := mwzdStyleDefaults(style)
			built, _, err := mwzdBuild(mwzdOptions{
				Style:  style,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Props:  true,
				Glow:   true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mwzdBuild(%s): %v", style, err)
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

func TestMeshWizardDeskFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "wizarddesk",
			"-style", "archmage",
			"-width", "1.90",
			"-depth", "0.95",
			"-height", "0.82",
			"-props=true",
			"-glow=true",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=archmage") || !strings.Contains(stdout.String(), "1.90x0.95x0.82m") {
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
	_, repNarrow, err := mwzdBuild(mwzdOptions{Style: "astrologer", Width: 1.40, Depth: 0.80, Height: 0.78, Props: true, Glow: true, Seed: 3})
	if err != nil {
		t.Fatalf("build narrow: %v", err)
	}
	_, repWide, err := mwzdBuild(mwzdOptions{Style: "astrologer", Width: 2.20, Depth: 0.80, Height: 0.78, Props: true, Glow: true, Seed: 3})
	if err != nil {
		t.Fatalf("build wide: %v", err)
	}
	if repWide.BoundsMax[0]-repWide.BoundsMin[0] <= repNarrow.BoundsMax[0]-repNarrow.BoundsMin[0]+0.5 {
		t.Fatalf("expected wider bounds for width=2.20 vs 1.40: wide=%v..%v narrow=%v..%v",
			repWide.BoundsMin, repWide.BoundsMax, repNarrow.BoundsMin, repNarrow.BoundsMax)
	}

	// Props toggle check: -props=false produces fewer triangles and still valid geometry.
	_, repWithProps, err := mwzdBuild(mwzdOptions{Style: "enchanter", Width: 1.48, Depth: 0.82, Height: 0.84, Props: true, Glow: true, Seed: 1})
	if err != nil {
		t.Fatalf("build with props: %v", err)
	}
	_, repNoProps, err := mwzdBuild(mwzdOptions{Style: "enchanter", Width: 1.48, Depth: 0.82, Height: 0.84, Props: false, Glow: true, Seed: 1})
	if err != nil {
		t.Fatalf("build no props: %v", err)
	}
	if repNoProps.Triangles == 0 || repNoProps.Triangles >= repWithProps.Triangles {
		t.Fatalf("expected -props=false to reduce triangles: noProps=%d withProps=%d", repNoProps.Triangles, repWithProps.Triangles)
	}

	// Glow toggle check: -glow=false zeroes emissive on all materials.
	builtNoGlow, _, err := mwzdBuild(mwzdOptions{Style: "enchanter", Width: 1.48, Depth: 0.82, Height: 0.84, Props: true, Glow: false, Seed: 1})
	if err != nil {
		t.Fatalf("build no glow: %v", err)
	}
	for _, p := range builtNoGlow.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive with -glow=false on %s, got %v", p.Material.Name, p.Material.Emissive)
		}
	}
}

func TestMeshWizardDeskCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "wizarddesk"},
		{"gen", "mesh", "wizarddesk", "extra.glb", "-o", outPath},
		{"gen", "mesh", "wizarddesk", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "wizarddesk", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "wizarddesk", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "wizarddesk", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "wizarddesk", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "wizarddesk", "-depth", "5.0", "-o", outPath},
		{"gen", "mesh", "wizarddesk", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "wizarddesk", "-height", "3.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
