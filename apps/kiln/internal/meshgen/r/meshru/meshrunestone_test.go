package meshru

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

func TestMeshRunestoneAllPresets(t *testing.T) {
	presets := []string{"nordic", "waystone", "shattered", "celtic", "obsidian", "shrine"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "runestone",
				"-preset", preset,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshrunestone %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mrnsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 5 {
				t.Fatalf("expected non-empty 5-submesh asset, got verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < 2.0 {
				t.Fatalf("expected runestone height >= 2.0m, got %v", doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != 5 {
				t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
			}

			// Verify mesh geometry validity directly via mrnsBuild.
			built, _, err := mrnsBuild(mrnsOptions{
				Preset:    preset,
				Scale:     1.0,
				Glow:      true,
				RuneColor: "cyan",
				Moss:      true,
				Finish:    "granite",
				Seed:      42,
			})
			if err != nil {
				t.Fatalf("mrnsBuild: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh counts in %s: pos=%d idx=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch in %s", p.Material.Name)
					}
					for i, pos := range m.Positions {
						if !mrnsVec3Finite(pos.X, pos.Y, pos.Z) {
							t.Fatalf("non-finite position at %d in %s", i, p.Material.Name)
						}
					}
					for i, n := range m.Normals {
						if !mrnsVec3Finite(n.X, n.Y, n.Z) {
							t.Fatalf("non-finite normal at %d in %s", i, p.Material.Name)
						}
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal length %v at %d in %s", l, i, p.Material.Name)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("index %d out of range %d in %s", idx, len(m.Positions), p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshRunestoneFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Scale test: scale=2.0 doubles height while keeping minY == 0.
	_, rep1, err := mrnsBuild(mrnsOptions{Preset: "waystone", Scale: 1.0, Glow: true, RuneColor: "gold", Moss: true, Finish: "marble", Seed: 7})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := mrnsBuild(mrnsOptions{Preset: "waystone", Scale: 2.0, Glow: true, RuneColor: "gold", Moss: true, Finish: "marble", Seed: 7})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled minY not grounded: %v", rep2.BoundsMin[1])
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}

	// Glow=false and Moss=false drop the emissive rune and moss submeshes.
	_, repPlain, err := mrnsBuild(mrnsOptions{Preset: "nordic", Scale: 1.0, Glow: false, RuneColor: "cyan", Moss: false, Finish: "granite", Seed: 7})
	if err != nil {
		t.Fatalf("build plain: %v", err)
	}
	if repPlain.Submeshes != 3 {
		t.Fatalf("expected 3 submeshes without glow/moss, got %d (%v)", repPlain.Submeshes, repPlain.Materials)
	}
	for _, m := range repPlain.Materials {
		if m == "runestone_rune" || m == "runestone_moss" {
			t.Fatalf("unexpected material %q when glow=false and moss=false", m)
		}
	}

	// All rune colors and finishes build cleanly.
	for _, rc := range []string{"cyan", "gold", "crimson", "emerald", "violet"} {
		for _, fin := range []string{"granite", "mossy", "obsidian", "sandstone", "marble"} {
			if _, _, err := mrnsBuild(mrnsOptions{
				Preset:    "obsidian",
				Scale:     1.0,
				Glow:      true,
				RuneColor: rc,
				Moss:      true,
				Finish:    fin,
				Seed:      3,
			}); err != nil {
				t.Fatalf("build rune=%s finish=%s failed: %v", rc, fin, err)
			}
		}
	}

	// Byte-identical determinism across repeated runs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "runestone",
			"-preset", "shattered",
			"-finish", "obsidian",
			"-rune-color", "violet",
			"-scale", "1.25",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s exit %d: %s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=shattered") || !strings.Contains(stdout.String(), "rune=violet") {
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
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshRunestoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "runestone"},
		{"gen", "mesh", "runestone", "extra.glb", "-out", outPath},
		{"gen", "mesh", "runestone", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "runestone", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "runestone", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "runestone", "-rune-color", "magenta", "-out", outPath},
		{"gen", "mesh", "runestone", "-finish", "wood", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mrnsVec3Finite(x, y, z float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0) &&
		!math.IsNaN(float64(z)) && !math.IsInf(float64(z), 0)
}
