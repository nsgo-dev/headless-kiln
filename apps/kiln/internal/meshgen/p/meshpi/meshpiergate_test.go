package meshpi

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

func TestMeshPierGateAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"marina", "boardwalk", "customs"}

	dir := t.TempDir()
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mprgtBuildScene(mprgtOptions{
				Style: style,
				Open:  0.0,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mprgtBuildScene(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("unexpected style: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 7 {
				t.Fatalf("unexpected geometry counts: %+v", rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s invalid mesh part %q: verts=%d indices=%d", style, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s attribute length mismatch on %q", style, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s non-finite position at %d: %v", style, i, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s non-unit normal at %d: %v (len=%v)", style, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s non-finite uv at %d: %v", style, i, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s index out of bounds: %d >= %d", style, idx, len(m.Positions))
						}
					}
				}
			}

			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "piergate",
				"-style", style,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("CLI %s exit=%d stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mprgtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Submeshes != 7 {
				t.Fatalf("unexpected CLI JSON result: %+v", doc)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != 7 {
				t.Fatalf("style %s expected 7 materials in GLB, got %d", style, len(g.Materials))
			}
		})
	}
}

func TestMeshPierGateOpenStateAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Verify -open changes geometry cleanly for every style.
	for _, style := range []string{"marina", "boardwalk", "customs"} {
		closedPath := filepath.Join(dir, style+"_closed.glb")
		openPath := filepath.Join(dir, style+"_open.glb")
		var outC, errC, outO, errO bytes.Buffer

		if code := Run([]string{"gen", "mesh", "piergate", "-style", style, "-open", "0", "-o", closedPath}, nil, &outC, &errC); code != ExitOK {
			t.Fatalf("%s closed failed: %d stderr=%s", style, code, errC.String())
		}
		if code := Run([]string{"gen", "mesh", "piergate", "-style", style, "-open", "1", "-o", openPath}, nil, &outO, &errO); code != ExitOK {
			t.Fatalf("%s open failed: %d stderr=%s", style, code, errO.String())
		}
		rawC, err := os.ReadFile(closedPath)
		if err != nil {
			t.Fatalf("read closed %s: %v", style, err)
		}
		rawO, err := os.ReadFile(openPath)
		if err != nil {
			t.Fatalf("read open %s: %v", style, err)
		}
		if bytes.Equal(rawC, rawO) {
			t.Fatalf("style %s: -open 0 and -open 1 produced identical GLBs", style)
		}
	}

	// Verify byte-for-byte determinism and custom dimensions.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	args := []string{
		"gen", "mesh", "piergate",
		"-style", "boardwalk",
		"-width", "8.2",
		"-depth", "3.0",
		"-height", "5.4",
		"-open", "0.65",
		"-seed", "42",
	}

	var stdoutA, stderrA bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-o", outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: %d stderr=%s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "style=boardwalk") || !strings.Contains(stdoutA.String(), "open=0.65") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-o", outB), nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed: %d stderr=%s", code, stderrB.String())
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("gen mesh piergate output is not deterministic (%d vs %d bytes)", len(rawA), len(rawB))
	}
}

func TestMeshPierGateUsageErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing-o", []string{"gen", "mesh", "piergate"}},
		{"bad-ext", []string{"gen", "mesh", "piergate", "-o", filepath.Join(dir, "out.obj")}},
		{"bad-style", []string{"gen", "mesh", "piergate", "-style", "unknown", "-o", validOut}},
		{"neg-width", []string{"gen", "mesh", "piergate", "-width", "-1", "-o", validOut}},
		{"neg-depth", []string{"gen", "mesh", "piergate", "-depth", "-0.5", "-o", validOut}},
		{"neg-height", []string{"gen", "mesh", "piergate", "-height", "-2", "-o", validOut}},
		{"open-too-low", []string{"gen", "mesh", "piergate", "-open", "-0.1", "-o", validOut}},
		{"open-too-high", []string{"gen", "mesh", "piergate", "-open", "1.2", "-o", validOut}},
		{"extra-positional", []string{"gen", "mesh", "piergate", "-o", validOut, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%q)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
