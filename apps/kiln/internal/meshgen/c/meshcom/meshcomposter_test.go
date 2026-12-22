package meshcom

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

func TestMeshComposterAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"cedar", 6},
		{"tumbler", 6},
		{"bay", 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mcmpComposterBuildScene(mcmpComposterOptions{
				Style: tc.name,
				Open:  0.65,
				Props: true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mcmpComposterBuildScene(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("unexpected style: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < tc.minSubmeshes || len(rep.Materials) != rep.Submeshes {
				t.Fatalf("unexpected geometry stats for %s: %+v", tc.name, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("style %s height too small: boundsMax=%v", tc.name, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s invalid mesh part %q: verts=%d indices=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s attribute length mismatch on %q", tc.name, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s non-finite position at %d: %v", tc.name, i, p)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s non-finite UV at %d: %v", tc.name, i, uv)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s non-unit normal at %d: %v (len=%v)", tc.name, i, n, l)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s index out of bounds: %d >= %d", tc.name, idx, len(m.Positions))
						}
					}
				}
			}

			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "composter",
				"-style", tc.name,
				"-open", "0.65",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("CLI %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcmpComposterResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected CLI JSON result for %s: %+v", tc.name, doc)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb %s: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshComposterOpenPosePropsAndDimensions(t *testing.T) {
	// Open lid on cedar and bay should increase overall height compared to closed lid.
	for _, style := range []string{"cedar", "bay"} {
		_, repClosed, err := mcmpComposterBuildScene(mcmpComposterOptions{
			Style: style,
			Open:  0.0,
			Props: true,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("closed %s: %v", style, err)
		}
		_, repOpen, err := mcmpComposterBuildScene(mcmpComposterOptions{
			Style: style,
			Open:  1.0,
			Props: true,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("open %s: %v", style, err)
		}
		if repOpen.BoundsMax[1] <= repClosed.BoundsMax[1]+0.15 {
			t.Fatalf("style %s expected open lid height (%.3f) > closed (%.3f)", style, repOpen.BoundsMax[1], repClosed.BoundsMax[1])
		}
	}

	// Open hatch on tumbler should reveal compost interior (more triangles than closed).
	_, tumbClosed, err := mcmpComposterBuildScene(mcmpComposterOptions{
		Style: "tumbler",
		Open:  0.0,
		Props: true,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("tumbler closed: %v", err)
	}
	_, tumbOpen, err := mcmpComposterBuildScene(mcmpComposterOptions{
		Style: "tumbler",
		Open:  0.85,
		Props: true,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("tumbler open: %v", err)
	}
	if tumbOpen.Triangles <= tumbClosed.Triangles {
		t.Fatalf("tumbler open tris (%d) should exceed closed tris (%d)", tumbOpen.Triangles, tumbClosed.Triangles)
	}

	// -props=false should reduce triangles on every style.
	for _, style := range []string{"cedar", "tumbler", "bay"} {
		_, withProps, err := mcmpComposterBuildScene(mcmpComposterOptions{Style: style, Open: 0.5, Props: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s with props: %v", style, err)
		}
		_, noProps, err := mcmpComposterBuildScene(mcmpComposterOptions{Style: style, Open: 0.5, Props: false, Seed: 3})
		if err != nil {
			t.Fatalf("%s no props: %v", style, err)
		}
		if noProps.Triangles >= withProps.Triangles {
			t.Fatalf("%s expected fewer triangles without props: with=%d without=%d", style, withProps.Triangles, noProps.Triangles)
		}
	}

	// Explicit -width, -depth, -height dimensions should reflect in bounds and stay grounded.
	_, bigRep, err := mcmpComposterBuildScene(mcmpComposterOptions{
		Style:  "cedar",
		Width:  1.8,
		Depth:  1.5,
		Height: 1.4,
		Open:   0.0,
		Props:  false,
		Seed:   2,
	})
	if err != nil {
		t.Fatalf("custom dims cedar: %v", err)
	}
	if math.Abs(bigRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom cedar not grounded: %v", bigRep.BoundsMin)
	}
	spanX := bigRep.BoundsMax[0] - bigRep.BoundsMin[0]
	if spanX < 1.8 {
		t.Fatalf("expected custom cedar width span >= 1.8, got %.3f", spanX)
	}
}

func TestMeshComposterDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")

	baseArgs := []string{
		"gen", "mesh", "composter",
		"-style", "bay",
		"-width", "2.9",
		"-depth", "1.1",
		"-height", "1.05",
		"-open", "0.75",
		"-seed", "99",
	}

	var stdoutA, stderrA bytes.Buffer
	if code := Run(append(append([]string(nil), baseArgs...), "-o", outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: %d stderr=%s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "style=bay") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run(append(append([]string(nil), baseArgs...), "-o", outB), nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed: %d stderr=%s", code, stderrB.String())
	}

	var stdoutC, stderrC bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "composter",
		"-style", "bay",
		"-width", "2.9",
		"-depth", "1.1",
		"-height", "1.05",
		"-open", "0.75",
		"-seed", "100",
		"-o", outC,
	}, nil, &stdoutC, &stderrC); code != ExitOK {
		t.Fatalf("run C failed: %d stderr=%s", code, stderrC.String())
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical GLB output for identical flags and seed")
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected different GLB output for different seed")
	}
}

func TestMeshComposterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "composter"},
		{"gen", "mesh", "composter", "extra.glb", "-o", outPath},
		{"gen", "mesh", "composter", "-o", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "composter", "-style", "vermicompost", "-o", outPath},
		{"gen", "mesh", "composter", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "composter", "-open", "1.2", "-o", outPath},
		{"gen", "mesh", "composter", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "composter", "-depth", "0.05", "-o", outPath},
		{"gen", "mesh", "composter", "-height", "25", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
