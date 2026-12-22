package meshbas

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

func TestMeshBaseballAllPresets(t *testing.T) {
	presets := []string{"backstop", "dugout", "battingcage", "mound", "batrack", "stadium"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "baseball",
				"-preset", preset,
				"-width", "6.2",
				"-fence-height", "3.8",
				"-depth", "3.6",
				"-bats", "6",
				"-balls", "12",
				"-bench=true",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s: exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mbsbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("preset %s: unmarshal json: %v\n%s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("preset %s: unexpected doc header: %+v", preset, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("preset %s: expected rich multi-material mesh, got verts=%d tris=%d submeshes=%d",
					preset, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded on y=0, got boundsMin.y=%v", preset, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s: expected positive height > 0.5m, got boundsMax.y=%v", preset, doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("preset %s: read glb: %v", preset, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("preset %s: gltf.Load failed: %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: glb materials=%d, report submeshes=%d", preset, len(g.Materials), doc.Submeshes)
			}

			// Validate scene mesh geometry directly for finite positions, unit normals, and valid indices.
			built, _, err := mbsbBuildScene(mbsbOptions{
				preset:      preset,
				width:       6.2,
				fenceHeight: 3.8,
				depth:       3.6,
				bats:        6,
				balls:       12,
				bench:       true,
				seed:        42,
			})
			if err != nil {
				t.Fatalf("preset %s: build scene: %v", preset, err)
			}
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid counts pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %s: attribute length mismatch", preset, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite position at %d", preset, part.Material.Name, i)
						}
						if p.Y < -1e-4 {
							t.Fatalf("preset %s part %s: vertex %d below ground y=%v", preset, part.Material.Name, i, p.Y)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s: non-unit normal at %d len=%v", preset, part.Material.Name, i, l)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("preset %s part %s: index %d out of range %d", preset, part.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshBaseballFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical seed produces byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")

	baseArgs := func(out string, seed string) []string {
		return []string{"gen", "mesh", "baseball", "-preset", "backstop", "-bats", "8", "-balls", "16", "-seed", seed, "-out", out}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(baseArgs(outA, "17"), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outA) || !strings.Contains(stdout.String(), "preset=backstop") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(baseArgs(outB, "17"), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(baseArgs(outC, "99"), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run C failed: %d %s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB for identical seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB for different seeds")
	}

	// Flag effects: bats, balls, bench, and dimensions change geometry.
	_, repBase, err := mbsbBuildScene(mbsbOptions{
		preset: "dugout", width: 6.0, fenceHeight: 3.2, depth: 3.0, bats: 0, balls: 0, bench: false, seed: 1,
	})
	if err != nil {
		t.Fatalf("build base: %v", err)
	}
	_, repWithProps, err := mbsbBuildScene(mbsbOptions{
		preset: "dugout", width: 6.0, fenceHeight: 3.2, depth: 3.0, bats: 8, balls: 14, bench: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("build with props: %v", err)
	}
	if repWithProps.Triangles <= repBase.Triangles {
		t.Fatalf("expected bats/balls/bench to add geometry: base=%d withProps=%d", repBase.Triangles, repWithProps.Triangles)
	}

	_, repTall, err := mbsbBuildScene(mbsbOptions{
		preset: "backstop", width: 8.0, fenceHeight: 5.5, depth: 4.5, bats: 4, balls: 6, bench: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("build tall: %v", err)
	}
	_, repShort, err := mbsbBuildScene(mbsbOptions{
		preset: "backstop", width: 4.0, fenceHeight: 2.5, depth: 2.5, bats: 4, balls: 6, bench: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("build short: %v", err)
	}
	if repTall.BoundsMax[1] <= repShort.BoundsMax[1] {
		t.Fatalf("expected taller -fence-height to increase maxY: tall=%v short=%v", repTall.BoundsMax[1], repShort.BoundsMax[1])
	}
	if (repTall.BoundsMax[0] - repTall.BoundsMin[0]) <= (repShort.BoundsMax[0] - repShort.BoundsMin[0]) {
		t.Fatalf("expected wider -width to increase X span")
	}
}

func TestMeshBaseballCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "baseball"},
		{"gen", "mesh", "baseball", "extra.glb", "-out", outPath},
		{"gen", "mesh", "baseball", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "baseball", "-width", "0", "-out", outPath},
		{"gen", "mesh", "baseball", "-width", "-2", "-out", outPath},
		{"gen", "mesh", "baseball", "-fence-height", "0", "-out", outPath},
		{"gen", "mesh", "baseball", "-depth", "-1", "-out", outPath},
		{"gen", "mesh", "baseball", "-bats", "-1", "-out", outPath},
		{"gen", "mesh", "baseball", "-bats", "25", "-out", outPath},
		{"gen", "mesh", "baseball", "-balls", "-1", "-out", outPath},
		{"gen", "mesh", "baseball", "-balls", "65", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
