package meshbe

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

func TestMeshBellTowerAllPresetsJSON(t *testing.T) {
	presets := []struct {
		name          string
		defaultFinish string
		minHeight     float64
	}{
		{"gothic", "limestone", 18.0},
		{"mission", "stucco", 9.0},
		{"japanese", "cedar", 7.0},
		{"campanile", "brick", 16.0},
		{"orthodox", "stucco", 15.0},
		{"ruined", "mossy", 9.0},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "belltower",
				"-out", outPath,
				"-preset", tc.name,
				"-bells", "2",
				"-spire=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshbelltower %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbltResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.defaultFinish || doc.Bells != 2 || !doc.Spire || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Materials != 5 || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded on y=0)", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("BoundsMax[1] = %v, want >= %v", doc.BoundsMax[1], tc.minHeight)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != 5 {
				t.Fatalf("decoded materials = %d, want 5", len(parsed.Materials))
			}
		})
	}
}

func TestMeshBellTowerMeshValidity(t *testing.T) {
	for _, preset := range mbltPresets() {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mbltBuild(mbltOptions{
				Preset: preset,
				Scale:  1.0,
				Bells:  3,
				Spire:  true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mbltBuild(%s): %v", preset, err)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s", preset)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("attribute count mismatch in %s/%s: pos=%d norm=%d uv=%d",
							preset, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("indices not multiple of 3 in %s/%s", preset, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %d in %s/%s: %v", i, preset, p.Material.Name, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s/%s: %v (len=%v)", i, preset, p.Material.Name, n, l)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("index %d out of range (%d >= %d) in %s/%s", i, idx, nPos, preset, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshBellTowerFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical inputs produce identical GLB bytes.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "belltower", "-out", p, "-preset", "gothic", "-bells", "3", "-scale", "1.5", "-finish", "mossy", "-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=gothic") || !strings.Contains(stdout.String(), "finish=mossy") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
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
		t.Fatalf("non-deterministic GLB output (lenA=%d, lenB=%d)", len(bytesA), len(bytesB))
	}

	// Verify -spire=true is taller than -spire=false and -bells=4 has more triangles than -bells=1.
	_, repSpire, err := mbltBuild(mbltOptions{Preset: "orthodox", Scale: 1.0, Bells: 1, Spire: true, Seed: 1})
	if err != nil {
		t.Fatalf("build spire: %v", err)
	}
	_, repNoSpire, err := mbltBuild(mbltOptions{Preset: "orthodox", Scale: 1.0, Bells: 1, Spire: false, Seed: 1})
	if err != nil {
		t.Fatalf("build no-spire: %v", err)
	}
	if repSpire.BoundsMax[1] <= repNoSpire.BoundsMax[1] {
		t.Fatalf("expected spire height (%v) > no-spire height (%v)", repSpire.BoundsMax[1], repNoSpire.BoundsMax[1])
	}

	_, rep4Bells, err := mbltBuild(mbltOptions{Preset: "mission", Scale: 1.0, Bells: 4, Spire: true, Seed: 1})
	if err != nil {
		t.Fatalf("build 4 bells: %v", err)
	}
	_, rep1Bell, err := mbltBuild(mbltOptions{Preset: "mission", Scale: 1.0, Bells: 1, Spire: true, Seed: 1})
	if err != nil {
		t.Fatalf("build 1 bell: %v", err)
	}
	if rep4Bells.Triangles <= rep1Bell.Triangles {
		t.Fatalf("expected 4 bells tris (%d) > 1 bell tris (%d)", rep4Bells.Triangles, rep1Bell.Triangles)
	}

	// Verify -scale doubles the bounding height.
	_, repScaled, err := mbltBuild(mbltOptions{Preset: "japanese", Scale: 2.0, Bells: 1, Spire: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	_, repBase, err := mbltBuild(mbltOptions{Preset: "japanese", Scale: 1.0, Bells: 1, Spire: true, Seed: 1})
	if err != nil {
		t.Fatalf("build base: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-2.0*repBase.BoundsMax[1]) > 1e-2 {
		t.Fatalf("scaled height %v != 2 * base height %v", repScaled.BoundsMax[1], repBase.BoundsMax[1])
	}

	// Verify every explicit -finish value is accepted.
	for _, fin := range mbltFinishes() {
		_, rep, err := mbltBuild(mbltOptions{Preset: "campanile", Scale: 1.0, Bells: 1, Spire: true, Finish: fin, Seed: 1})
		if err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
		if rep.Finish != fin {
			t.Fatalf("finish = %q, want %q", rep.Finish, fin)
		}
	}
}

func TestMeshBellTowerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "belltower"},
		{"gen", "mesh", "belltower", "-out", outPath, "extra"},
		{"gen", "mesh", "belltower", "-out", outPath, "-preset", "unknown"},
		{"gen", "mesh", "belltower", "-out", outPath, "-scale", "0"},
		{"gen", "mesh", "belltower", "-out", outPath, "-scale", "-2"},
		{"gen", "mesh", "belltower", "-out", outPath, "-bells", "0"},
		{"gen", "mesh", "belltower", "-out", outPath, "-bells", "5"},
		{"gen", "mesh", "belltower", "-out", outPath, "-finish", "obsidian"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
