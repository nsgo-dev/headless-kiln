package meshme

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

func TestMeshMechBayStylesAndValidity(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{name: "gantry", minMats: 10},
		{name: "dropdock", minMats: 10},
		{name: "repair", minMats: 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "mechbay",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh mechbay %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mmcbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 ||
				doc.Submeshes < tc.minMats {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: bounds_min=%v bounds_max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1]+5.0 {
				t.Fatalf("style %s unexpected height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("style %s: got %d materials, want >= %d", tc.name, len(g.Materials), tc.minMats)
			}

			built, _, err := mmcbBuildModel(mmcbOptions{
				Style:  tc.name,
				Width:  mmcbDefaultWidth,
				Depth:  mmcbDefaultDepth,
				Height: mmcbDefaultHeight,
				Tiers:  mmcbDefaultTiers,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mmcbBuildModel(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid counts verts=%d indices=%d", tc.name, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s vertex %d non-finite: %v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s uv %d non-finite: %v", tc.name, p.Material.Name, i, uv)
						}
					}
					for i, n := range p.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
							t.Fatalf("style %s part %s normal %d not unit-length (mag=%v): %v", tc.name, p.Material.Name, i, mag, n)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s index %d out of bounds (%d >= %d)", tc.name, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshMechBayFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "bay_a.glb")
	outB := filepath.Join(dir, "bay_b.glb")
	outC := filepath.Join(dir, "bay_c.glb")

	argsA := []string{
		"gen", "mesh", "mechbay",
		"-style", "gantry",
		"-width", "18",
		"-depth", "15",
		"-height", "20",
		"-tiers", "4",
		"-seed", "77",
		"-json",
		"-o", outA,
	}
	argsB := []string{
		"gen", "mesh", "mechbay",
		"-style", "gantry",
		"-width", "18",
		"-depth", "15",
		"-height", "20",
		"-tiers", "4",
		"-seed", "77",
		"-json",
		"-o", outB,
	}
	argsC := []string{
		"gen", "mesh", "mechbay",
		"-style", "gantry",
		"-width", "18",
		"-depth", "15",
		"-height", "20",
		"-tiers", "4",
		"-seed", "99",
		"-o", outC,
	}

	var stdoutA, stderrA, stdoutB, stderrB, stdoutC, stderrC bytes.Buffer
	if code := Run(argsA, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A exit %d: %s", code, stderrA.String())
	}
	if code := Run(argsB, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B exit %d: %s", code, stderrB.String())
	}
	if code := Run(argsC, nil, &stdoutC, &stderrC); code != ExitOK {
		t.Fatalf("run C exit %d: %s", code, stderrC.String())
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
		t.Fatalf("expected deterministic GLB output for identical flags and seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB output for different seeds")
	}

	var docA mmcbResult
	if err := json.Unmarshal(stdoutA.Bytes(), &docA); err != nil {
		t.Fatalf("unmarshal A: %v", err)
	}
	if docA.Width != 18 || docA.Depth != 15 || docA.Height != 20 || docA.Tiers != 4 || docA.Seed != 77 {
		t.Fatalf("unexpected docA: %+v", docA)
	}
	if !strings.Contains(stdoutC.String(), outC) || !strings.Contains(stdoutC.String(), "style=gantry") {
		t.Fatalf("unexpected plain output: %q", stdoutC.String())
	}
}

func TestMeshMechBayUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mechbay"},
		{"gen", "mesh", "mechbay", "extra.glb", "-o", outPath},
		{"gen", "mesh", "mechbay", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "mechbay", "-width", "2", "-o", outPath},
		{"gen", "mesh", "mechbay", "-width", "50", "-o", outPath},
		{"gen", "mesh", "mechbay", "-depth", "2", "-o", outPath},
		{"gen", "mesh", "mechbay", "-height", "4", "-o", outPath},
		{"gen", "mesh", "mechbay", "-tiers", "0", "-o", outPath},
		{"gen", "mesh", "mechbay", "-tiers", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
