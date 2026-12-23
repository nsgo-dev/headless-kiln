package meshch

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

func TestMeshChandeliersAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"iron", "crystal", "antler"}
	values := map[string]string{"iron": "iron", "crystal": "baroque-crystal", "antler": "antler"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mchndBuildScene(mchndOptions{
				Style:   style,
				Candles: 8,
				Lit:     true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("mchndBuildScene(%s): %v", style, err)
			}
			if rep.Style != style || rep.Candles != 8 || !rep.Lit {
				t.Fatalf("unexpected report fields: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 7 {
				t.Fatalf("unexpected geometry counts: %+v", rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at y=0: boundsMin=%v", style, rep.BoundsMin)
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
				"gen", "mesh", "chandelier",
				"-style", values[style],
				"-lights", "8",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("CLI %s exit=%d stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mchndResult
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

func TestMeshChandeliersCandlesLitCustomDimensionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Verify -lit=false omits flame geometry (6 submeshes vs 7) and -candles scales geometry.
	for _, style := range []string{"iron", "crystal", "antler"} {
		_, repLit, err := mchndBuildScene(mchndOptions{Style: style, Candles: 6, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s lit: %v", style, err)
		}
		_, repUnlit, err := mchndBuildScene(mchndOptions{Style: style, Candles: 6, Lit: false, Seed: 3})
		if err != nil {
			t.Fatalf("%s unlit: %v", style, err)
		}
		if repLit.Submeshes != 7 || repUnlit.Submeshes != 6 {
			t.Fatalf("%s expected submeshes lit=7 unlit=6, got lit=%d unlit=%d", style, repLit.Submeshes, repUnlit.Submeshes)
		}
		if repUnlit.Vertices >= repLit.Vertices {
			t.Fatalf("%s expected fewer vertices when unlit (%d >= %d)", style, repUnlit.Vertices, repLit.Vertices)
		}

		_, repMore, err := mchndBuildScene(mchndOptions{Style: style, Candles: 14, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s candles=14: %v", style, err)
		}
		if repMore.Vertices <= repLit.Vertices || repMore.Triangles <= repLit.Triangles {
			t.Fatalf("%s expected more geometry with 14 candles vs 6: %+v vs %+v", style, repMore, repLit)
		}
	}

	// Verify byte-for-byte determinism and custom dimensions via CLI.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	args := []string{
		"gen", "mesh", "chandelier",
		"-style", "baroque-crystal",
		"-width", "1.90",
		"-depth", "1.50",
		"-height", "2.40",
		"-lights", "12",
		"-lit=true",
		"-seed", "42",
	}

	var stdoutA, stderrA bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-o", outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: %d stderr=%s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "style=baroque-crystal") || !strings.Contains(stdoutA.String(), "lights=12") {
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
		t.Fatalf("gen mesh chandeliers output is not deterministic (%d vs %d bytes)", len(rawA), len(rawB))
	}
}

func TestMeshChandeliersUsageErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing-o", []string{"gen", "mesh", "chandelier", "-style", "iron"}},
		{"bad-ext", []string{"gen", "mesh", "chandelier", "-style", "iron", "-o", filepath.Join(dir, "out.obj")}},
		{"bad-style", []string{"gen", "mesh", "chandelier", "-style", "unknown", "-o", validOut}},
		{"radius-on-iron", []string{"gen", "mesh", "chandelier", "-style", "iron", "-radius", "1", "-o", validOut}},
		{"width-on-wheel", []string{"gen", "mesh", "chandelier", "-style", "wheel", "-width", "1", "-o", validOut}},
		{"neg-width", []string{"gen", "mesh", "chandelier", "-style", "iron", "-width", "-1", "-o", validOut}},
		{"tiny-width", []string{"gen", "mesh", "chandelier", "-style", "iron", "-width", "0.1", "-o", validOut}},
		{"neg-depth", []string{"gen", "mesh", "chandelier", "-style", "iron", "-depth", "-0.5", "-o", validOut}},
		{"neg-height", []string{"gen", "mesh", "chandelier", "-style", "iron", "-height", "-2", "-o", validOut}},
		{"lights-too-few", []string{"gen", "mesh", "chandelier", "-style", "iron", "-lights", "3", "-o", validOut}},
		{"lights-too-many", []string{"gen", "mesh", "chandelier", "-style", "iron", "-lights", "17", "-o", validOut}},
		{"extra-positional", []string{"gen", "mesh", "chandelier", "-style", "iron", "-o", validOut, "extra"}},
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
