package meshsi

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

func TestMeshSiloAllPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name          string
		defaultFinish string
		defaultTowers int
	}{
		{name: "grain", defaultFinish: "galvanized", defaultTowers: 1},
		{name: "concrete", defaultFinish: "concrete", defaultTowers: 2},
		{name: "hopper", defaultFinish: "industrial", defaultTowers: 1},
		{name: "chemical", defaultFinish: "white", defaultTowers: 1},
		{name: "missile", defaultFinish: "concrete", defaultTowers: 1},
		{name: "weathered", defaultFinish: "rusted", defaultTowers: 1},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "silo",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshsilo %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msloResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.defaultFinish || doc.Towers != tc.defaultTowers {
				t.Fatalf("unexpected defaults for %s: preset=%s finish=%s towers=%d", tc.name, doc.Preset, doc.Finish, doc.Towers)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s unexpectedly flat: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			// Verify GLB parses cleanly and has valid finite vertices, normals, UVs, and indices.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s: expected %d materials in GLB, got %d", tc.name, doc.Submeshes, len(g.Materials))
			}

			// Validate built mesh attributes directly.
			built, _, err := msloBuildModel(msloOptions{
				preset: tc.name,
				scale:  1.0,
				towers: tc.defaultTowers,
				ladder: true,
				auger:  true,
				finish: tc.defaultFinish,
				seed:   42,
			})
			if err != nil {
				t.Fatalf("msloBuildModel(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s attribute length mismatch: pos=%d norm=%d uv=%d",
							tc.name, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s non-triangle index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %s index out of range: %d >= %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) {
							t.Fatalf("%s part %s contains NaN position", tc.name, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshSiloFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLB output.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsBase := []string{"gen", "mesh", "silo", "-preset", "weathered", "-towers", "3", "-scale", "1.25", "-finish", "rusted", "-ladder=true", "-auger=true", "-seed", "99"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, argsBase...), "-out", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d: stderr=%s", code, stderr.String())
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
		t.Fatalf("meshsilo output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Scale, towers, ladder=false, auger=false, and finish override.
	outMin := filepath.Join(dir, "grain_min.glb")
	outFull := filepath.Join(dir, "grain_full.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "silo",
		"-preset", "grain",
		"-towers", "1",
		"-scale", "0.5",
		"-ladder=false",
		"-auger=false",
		"-finish", "industrial",
		"-json",
		"-out", outMin,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("grain minimal exit %d: stderr=%s", code, stderr.String())
	}
	var docMin msloResult
	if err := json.Unmarshal(stdout.Bytes(), &docMin); err != nil {
		t.Fatalf("unmarshal min: %v", err)
	}
	if docMin.Finish != "industrial" || docMin.Ladder || docMin.Auger || docMin.Towers != 1 {
		t.Fatalf("unexpected min doc: %+v", docMin)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "silo",
		"-preset", "grain",
		"-towers", "3",
		"-scale", "1.0",
		"-ladder=true",
		"-auger=true",
		"-finish", "galvanized",
		"-out", outFull,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("grain full exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFull) || !strings.Contains(stdout.String(), "preset=grain") || !strings.Contains(stdout.String(), "towers=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Verify scaled-down model is ~half the height of unit scale.
	_, repUnit, err := msloBuildModel(msloOptions{
		preset: "grain",
		scale:  1.0,
		towers: 1,
		ladder: false,
		auger:  false,
		finish: "industrial",
		seed:   1,
	})
	if err != nil {
		t.Fatalf("build unit: %v", err)
	}
	if math.Abs(docMin.BoundsMax[1]*2.0-repUnit.BoundsMax[1]) > 1e-3 {
		t.Fatalf("scale=0.5 height mismatch: min=%v unit=%v", docMin.BoundsMax[1], repUnit.BoundsMax[1])
	}
}

func TestMeshSiloCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "silo"},
		{"gen", "mesh", "silo", "extra.glb", "-out", outPath},
		{"gen", "mesh", "silo", "-out", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "silo", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "silo", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "silo", "-scale", "-2", "-out", outPath},
		{"gen", "mesh", "silo", "-towers", "0", "-out", outPath},
		{"gen", "mesh", "silo", "-towers", "4", "-out", outPath},
		{"gen", "mesh", "silo", "-finish", "wood", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
