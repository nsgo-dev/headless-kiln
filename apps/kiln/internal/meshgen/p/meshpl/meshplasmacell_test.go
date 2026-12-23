package meshpl

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshPlasmaCellAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"canister", "battery", "drum"}
	plasmas := []string{"cyan", "green", "magenta", "amber", "blue"}

	for si, style := range styles {
		plasma := plasmas[si%len(plasmas)]
		t.Run(style, func(t *testing.T) {
			opts := mplcOptions{
				Style:    style,
				Plasma:   plasma,
				Charge:   0.8,
				Ribs:     4,
				Segments: 20,
				Seed:     42,
			}
			built, rep, err := mplcBuild(opts)
			if err != nil {
				t.Fatalf("mplcBuild(%s): %v", style, err)
			}
			if rep.Style != style || rep.Plasma != plasma {
				t.Fatalf("unexpected style/plasma: %+v", rep)
			}
			if !rep.HasEmissive {
				t.Fatalf("style %s expected HasEmissive=true", style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 7 {
				t.Fatalf("style %s produced insufficient geometry/materials: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.2 {
				t.Fatalf("style %s height too small: boundsMax=%v", style, rep.BoundsMax)
			}

			var sawEmissive, sawGlass bool
			for _, d := range built.Drawables {
				for pi, part := range d.Parts {
					if part.Material.Emissive.X > 0.5 || part.Material.Emissive.Y > 0.5 || part.Material.Emissive.Z > 0.5 {
						sawEmissive = true
					}
					if part.Material.AlphaMode == render3d.AlphaBlend && part.Material.Transmission > 0.5 {
						sawGlass = true
					}
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s part %d invalid counts pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s part %d attribute length mismatch", style, pi)
					}
					for vi, p := range m.Positions {
						if !mplcIsFinite(float64(p.X)) || !mplcIsFinite(float64(p.Y)) || !mplcIsFinite(float64(p.Z)) {
							t.Fatalf("style %s part %d vertex %d non-finite: %+v", style, pi, vi, p)
						}
						n := m.Normals[vi]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mplcIsFinite(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("style %s part %d normal %d not unit: %+v (len=%v)", style, pi, vi, n, nl)
						}
						uv := m.UVs[vi]
						if !mplcIsFinite(float64(uv.X)) || !mplcIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s part %d uv %d non-finite: %+v", style, pi, vi, uv)
						}
					}
					nVerts := uint32(len(m.Positions))
					for ii, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %d index[%d]=%d out of range [0,%d)", style, pi, ii, idx, nVerts)
						}
					}
				}
			}
			if !sawEmissive {
				t.Fatalf("style %s missing emissive plasma material", style)
			}
			if !sawGlass {
				t.Fatalf("style %s missing translucent containment glass material", style)
			}
		})
	}
}

func TestMeshPlasmaCellDeterminismAndDimensions(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outDiffSeed := filepath.Join(dir, "c.glb")

	baseOpts := mplcOptions{
		Style:    "canister",
		Plasma:   "magenta",
		Width:    0.30,
		Depth:    0.30,
		Height:   0.70,
		Charge:   0.75,
		Ribs:     6,
		Segments: 24,
		Seed:     99,
	}
	if _, err := mplcWriteGLB(outA, baseOpts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mplcWriteGLB(outB, baseOpts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	diffOpts := baseOpts
	diffOpts.Seed = 100
	if _, err := mplcWriteGLB(outDiffSeed, diffOpts); err != nil {
		t.Fatalf("write c: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outDiffSeed)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("gen mesh plasmacell output is not deterministic for identical options")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct plasma filament / bolt orientation")
	}

	// Verify explicit non-uniform dimensions and rib count affect geometry & bounds.
	_, repSmall, err := mplcBuild(mplcOptions{
		Style:    "battery",
		Plasma:   "green",
		Width:    0.40,
		Depth:    0.25,
		Height:   0.30,
		Charge:   0.0,
		Ribs:     2,
		Segments: 16,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("small battery build: %v", err)
	}
	_, repLarge, err := mplcBuild(mplcOptions{
		Style:    "battery",
		Plasma:   "green",
		Width:    0.80,
		Depth:    0.50,
		Height:   0.60,
		Charge:   1.0,
		Ribs:     8,
		Segments: 16,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("large battery build: %v", err)
	}
	if repLarge.Triangles <= repSmall.Triangles {
		t.Fatalf("expected 8-rib battery triangles (%d) > 2-rib (%d)", repLarge.Triangles, repSmall.Triangles)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]*1.8 {
		t.Fatalf("expected 2x height (%v) > 1.8x base height (%v)", repLarge.BoundsMax[1], repSmall.BoundsMax[1])
	}
}

func TestMeshPlasmaCellCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "drum.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "plasmacell",
		"-style", "drum",
		"-plasma", "amber",
		"-charge", "0.9",
		"-ribs", "6",
		"-segments", "24",
		"-seed", "7",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh plasmacell drum exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mplcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Style != "drum" || doc.Plasma != "amber" || doc.Ribs != 6 ||
		!doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for canister style.
	outCanister := filepath.Join(dir, "canister.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "plasmacell",
		"-style", "canister",
		"-plasma", "cyan",
		"-o", outCanister,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh plasmacell canister exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCanister) || !strings.Contains(stdout.String(), "style=canister") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPlasmaCellCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "plasmacell"},
		{"gen", "mesh", "plasmacell", "extra.glb", "-o", outPath},
		{"gen", "mesh", "plasmacell", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "plasmacell", "-plasma", "ultraviolet", "-o", outPath},
		{"gen", "mesh", "plasmacell", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "plasmacell", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "plasmacell", "-height", "-0.1", "-o", outPath},
		{"gen", "mesh", "plasmacell", "-charge", "-0.1", "-o", outPath},
		{"gen", "mesh", "plasmacell", "-charge", "1.2", "-o", outPath},
		{"gen", "mesh", "plasmacell", "-ribs", "1", "-o", outPath},
		{"gen", "mesh", "plasmacell", "-ribs", "13", "-o", outPath},
		{"gen", "mesh", "plasmacell", "-segments", "4", "-o", outPath},
		{"gen", "mesh", "plasmacell", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
