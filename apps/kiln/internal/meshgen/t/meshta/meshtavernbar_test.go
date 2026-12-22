package meshta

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

func TestMeshTavernBarAllStylesAndValidity(t *testing.T) {
	styles := []string{"medieval", "saloon", "pirate"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "tavernbar",
				"-style", style,
				"-width", "3.4",
				"-depth", "0.78",
				"-height", "1.08",
				"-stools", "3",
				"-backbar=true",
				"-lanterns=true",
				"-l-shape=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mtvbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Stools != 3 || !doc.Backbar || !doc.Lanterns || !doc.LShape ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 7 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.5 {
				t.Fatalf("style %s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			// Verify GLB loads cleanly and preserves multi-material layout.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) < 7 {
				t.Fatalf("style %s: expected at least 7 materials, got %d", style, len(g.Materials))
			}

			// Verify mesh geometry directly via mtvbBuild.
			built, _, err := mtvbBuild(mtvbOptions{
				Style:    style,
				Width:    3.4,
				Depth:    0.78,
				Height:   1.08,
				Stools:   3,
				Backbar:  true,
				Lanterns: true,
				LShape:   true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mtvbBuild(%s): %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid counts: pos=%d idx=%d", style, p.Material.Name, len(m.Positions), len(m.Indices))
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

func TestMeshTavernBarFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "tavernbar",
			"-style", "saloon",
			"-width", "4.0",
			"-depth", "0.85",
			"-height", "1.12",
			"-stools", "4",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=saloon") || !strings.Contains(stdout.String(), "stools=4") {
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
		t.Fatalf("expected byte-identical deterministic GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// Feature toggles: disabling stools, backbar, lanterns reduces geometry and omits lantern_glow.
	_, repFull, err := mtvbBuild(mtvbOptions{
		Style: "medieval", Width: 3.2, Depth: 0.75, Height: 1.08,
		Stools: 3, Backbar: true, Lanterns: true, LShape: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build full: %v", err)
	}
	_, repMin, err := mtvbBuild(mtvbOptions{
		Style: "medieval", Width: 3.2, Depth: 0.75, Height: 1.08,
		Stools: 0, Backbar: false, Lanterns: false, LShape: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build minimal: %v", err)
	}
	if repMin.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer triangles when stools/backbar/lanterns disabled: min=%d full=%d", repMin.Triangles, repFull.Triangles)
	}
	for _, mat := range repMin.Materials {
		if mat == "tavernbar_lantern_glow" {
			t.Fatalf("expected no lantern_glow material when lanterns=false, got %v", repMin.Materials)
		}
	}

	// L-shape adds geometry and extends bounds along -Z when backbar=false.
	_, repStraight, err := mtvbBuild(mtvbOptions{
		Style: "pirate", Width: 3.2, Depth: 0.75, Height: 1.08,
		Stools: 0, Backbar: false, Lanterns: false, LShape: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build straight: %v", err)
	}
	_, repL, err := mtvbBuild(mtvbOptions{
		Style: "pirate", Width: 3.2, Depth: 0.75, Height: 1.08,
		Stools: 0, Backbar: false, Lanterns: false, LShape: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build l-shape: %v", err)
	}
	if repL.Triangles <= repStraight.Triangles || repL.BoundsMin[2] >= repStraight.BoundsMin[2] {
		t.Fatalf("expected L-shape to add wing extending toward -Z: straight=%+v l=%+v", repStraight, repL)
	}
}

func TestMeshTavernBarUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "tavernbar"}},
		{"extra positional arg", []string{"gen", "mesh", "tavernbar", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "tavernbar", "-style", "cyberpunk", "-o", out}},
		{"width too small", []string{"gen", "mesh", "tavernbar", "-width", "0.5", "-o", out}},
		{"width too large", []string{"gen", "mesh", "tavernbar", "-width", "12.0", "-o", out}},
		{"depth too small", []string{"gen", "mesh", "tavernbar", "-depth", "0.2", "-o", out}},
		{"height too small", []string{"gen", "mesh", "tavernbar", "-height", "0.4", "-o", out}},
		{"stools negative", []string{"gen", "mesh", "tavernbar", "-stools", "-1", "-o", out}},
		{"stools too many", []string{"gen", "mesh", "tavernbar", "-stools", "20", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("expected non-zero exit for %s, got ExitOK (stdout=%s)", tc.name, stdout.String())
			}
		})
	}
}
