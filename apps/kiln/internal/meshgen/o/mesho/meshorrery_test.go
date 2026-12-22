package mesho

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

func TestMeshOrreryAllPresetsAndValidity(t *testing.T) {
	presets := []string{"clockwork", "armillary", "holo", "arcane", "desk", "grand"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "orrery",
				"-preset", preset,
				"-planets", "6",
				"-rings", "3",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc morrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != preset || doc.Planets != 6 || doc.Rings != 3 ||
				doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.2 {
				t.Fatalf("preset %s height too small: boundsMax=%v", preset, doc.BoundsMax)
			}

			// Verify GLB loads cleanly and has 6 materials.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", preset, err)
			}
			if len(g.Materials) != 6 {
				t.Fatalf("preset %s: expected 6 materials, got %d", preset, len(g.Materials))
			}

			// Verify mesh geometry directly via morrBuild.
			built, _, err := morrBuild(morrOptions{
				Preset:  preset,
				Scale:   1.0,
				Planets: 6,
				Rings:   3,
				Glow:    true,
				Finish:  morrDefaultFinishForPreset(preset),
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("morrBuild(%s): %v", preset, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s has invalid counts: pos=%d idx=%d", preset, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %s mismatched vertex attributes", preset, p.Material.Name)
					}
					for i, pos := range m.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %s vertex %d non-finite pos: %v", preset, p.Material.Name, i, pos)
						}
						n := m.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s vertex %d non-unit normal: %v (len=%v)", preset, p.Material.Name, i, n, nl)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("preset %s part %s index %d out of range %d", preset, p.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshOrreryFlagsFinishesAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "orrery",
			"-preset", "clockwork",
			"-planets", "8",
			"-rings", "5",
			"-finish", "gold",
			"-scale", "1.5",
			"-glow=true",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=clockwork") || !strings.Contains(stdout.String(), "finish=gold") || !strings.Contains(stdout.String(), "planets=8") {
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
		t.Fatalf("expected deterministic byte-identical GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// Scale proportionality check.
	_, rep1, err := morrBuild(morrOptions{Preset: "desk", Scale: 1.0, Planets: 3, Rings: 2, Glow: true, Finish: "brass", Seed: 5})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := morrBuild(morrOptions{Preset: "desk", Scale: 2.0, Planets: 3, Rings: 2, Glow: true, Finish: "brass", Seed: 5})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-2.0*rep1.BoundsMax[1]) > 1e-3 {
		t.Fatalf("expected scale 2 height %.4f, got %.4f", 2.0*rep1.BoundsMax[1], rep2.BoundsMax[1])
	}

	// Glow toggle check: glow=false removes emissive from core material.
	builtNoGlow, _, err := morrBuild(morrOptions{Preset: "arcane", Scale: 1.0, Planets: 4, Rings: 3, Glow: false, Finish: "arcane", Seed: 1})
	if err != nil {
		t.Fatalf("build no glow: %v", err)
	}
	for _, p := range builtNoGlow.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive with -glow=false on %s, got %v", p.Material.Name, p.Material.Emissive)
		}
	}

	// All finishes accepted via CLI.
	for _, fin := range []string{"brass", "bronze", "gold", "holo", "arcane"} {
		out := filepath.Join(dir, "fin_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "orrery", "-finish", fin, "-glow=false", "-out", out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s exit %d, stderr=%s", fin, code, stderr.String())
		}
	}
}

func TestMeshOrreryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "orrery"},
		{"gen", "mesh", "orrery", "extra.glb", "-out", outPath},
		{"gen", "mesh", "orrery", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "orrery", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "orrery", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "orrery", "-planets", "2", "-out", outPath},
		{"gen", "mesh", "orrery", "-planets", "9", "-out", outPath},
		{"gen", "mesh", "orrery", "-rings", "1", "-out", outPath},
		{"gen", "mesh", "orrery", "-rings", "6", "-out", outPath},
		{"gen", "mesh", "orrery", "-finish", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
