package meshga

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

func TestMeshPirateShipAllStylesAndValidity(t *testing.T) {
	styles := []string{"galleon", "brigantine", "ghost"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mprshCommand}, []string{
				"gen", "mesh", "galleon",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mprshResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Sails || !doc.Lit ||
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

			// Verify mesh geometry directly via mprshBuild.
			defW, defD, defH := mprshStyleDefaults(style)
			built, _, err := mprshBuild(mprshOptions{
				Style:  style,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Sails:  true,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mprshBuild(%s): %v", style, err)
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

func TestMeshPirateShipFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mprshCommand}, []string{
			"gen", "mesh", "galleon",
			"-style", "galleon",
			"-width", "7.50",
			"-depth", "25.00",
			"-height", "22.00",
			"-sail=1",
			"-lit=true",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=galleon") || !strings.Contains(stdout.String(), "7.50x25.00x22.00m") {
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
	_, repShort, err := mprshBuild(mprshOptions{Style: "brigantine", Width: 5.0, Depth: 16.0, Height: 15.0, Sails: true, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build short: %v", err)
	}
	_, repLong, err := mprshBuild(mprshOptions{Style: "brigantine", Width: 5.0, Depth: 26.0, Height: 15.0, Sails: true, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build long: %v", err)
	}
	if repLong.BoundsMax[2]-repLong.BoundsMin[2] <= repShort.BoundsMax[2]-repShort.BoundsMin[2]+5.0 {
		t.Fatalf("expected longer Z bounds for depth=26 vs 16: long=%v..%v short=%v..%v",
			repLong.BoundsMin, repLong.BoundsMax, repShort.BoundsMin, repShort.BoundsMax)
	}

	// Sails toggle check: -sail 0 produces fewer triangles and drops the sail submesh.
	_, repWithSails, err := mprshBuild(mprshOptions{Style: "ghost", Width: 6.6, Depth: 22.0, Height: 19.5, Sails: true, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("build with sails: %v", err)
	}
	_, repNoSails, err := mprshBuild(mprshOptions{Style: "ghost", Width: 6.6, Depth: 22.0, Height: 19.5, Sails: false, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("build no sails: %v", err)
	}
	if repNoSails.Triangles == 0 || repNoSails.Triangles >= repWithSails.Triangles {
		t.Fatalf("expected -sail 0 to reduce triangles: noSails=%d withSails=%d", repNoSails.Triangles, repWithSails.Triangles)
	}
	if repNoSails.Submeshes != 7 {
		t.Fatalf("expected 7 submeshes with -sail 0, got %d", repNoSails.Submeshes)
	}

	// Lit toggle check: -lit=false zeroes emissive on all materials.
	builtUnlit, _, err := mprshBuild(mprshOptions{Style: "ghost", Width: 6.6, Depth: 22.0, Height: 19.5, Sails: true, Lit: false, Seed: 5})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	for _, p := range builtUnlit.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive with -lit=false on %s, got %v", p.Material.Name, p.Material.Emissive)
		}
	}
}

func TestMeshPirateShipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "galleon"},
		{"gen", "mesh", "galleon", "extra.glb", "-o", outPath},
		{"gen", "mesh", "galleon", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "galleon", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "galleon", "-width", "1.0", "-o", outPath},
		{"gen", "mesh", "galleon", "-width", "25.0", "-o", outPath},
		{"gen", "mesh", "galleon", "-depth", "-5", "-o", outPath},
		{"gen", "mesh", "galleon", "-depth", "4.0", "-o", outPath},
		{"gen", "mesh", "galleon", "-depth", "80.0", "-o", outPath},
		{"gen", "mesh", "galleon", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "galleon", "-height", "2.0", "-o", outPath},
		{"gen", "mesh", "galleon", "-height", "60.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mprshCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
