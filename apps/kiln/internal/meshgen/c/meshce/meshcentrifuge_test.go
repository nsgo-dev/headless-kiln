package meshce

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

func TestMeshCentrifugeAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"bench", "floor", "industrial", "aerospace", "vintage", "scifi"}
	dir := t.TempDir()

	for _, preset := range presets {
		for _, open := range []bool{false, true} {
			name := preset + "_closed"
			if open {
				name = preset + "_open"
			}
			t.Run(name, func(t *testing.T) {
				outPath := filepath.Join(dir, name+".glb")
				args := []string{
					"gen", "mesh", "centrifuge",
					"-preset", preset,
					"-tubes", "8",
					"-seed", "42",
					"-json",
					"-out", outPath,
				}
				if open {
					args = append(args, "-open")
				}

				var stdout, stderr bytes.Buffer
				if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
					t.Fatalf("preset=%s open=%t exit %d, stderr=%s stdout=%s", preset, open, code, stderr.String(), stdout.String())
				}

				var doc mcntfResult
				if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
					t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
				}
				if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset || doc.Open != open {
					t.Fatalf("unexpected doc: %+v", doc)
				}
				if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
					t.Fatalf("expected non-empty multi-material mesh, got verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
				}
				if math.Abs(doc.BoundsMin[1]) > 1e-4 {
					t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
				}
				if doc.BoundsMax[1] <= doc.BoundsMin[1] {
					t.Fatalf("expected positive height, got min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
				}

				data, err := os.ReadFile(outPath)
				if err != nil {
					t.Fatalf("read glb: %v", err)
				}
				g, err := gltf.Load(data, nil)
				if err != nil {
					t.Fatalf("gltf.Load failed: %v", err)
				}
				if len(g.Materials) != doc.Submeshes {
					t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
				}

				// Validate geometry invariants directly on the built scene.
				built, _, err := mcntfBuildScene(mcntfOptions{
					preset: preset,
					scale:  1.0,
					open:   open,
					tubes:  8,
					glow:   true,
					finish: mcntfDefaultFinishForPreset(preset),
					seed:   42,
				})
				if err != nil {
					t.Fatalf("mcntfBuildScene: %v", err)
				}
				for _, d := range built.Drawables {
					for _, part := range d.Parts {
						if len(part.Mesh.Positions) != len(part.Mesh.Normals) || len(part.Mesh.Positions) != len(part.Mesh.UVs) {
							t.Fatalf("mismatched vertex attributes in %s", part.Material.Name)
						}
						if len(part.Mesh.Indices)%3 != 0 {
							t.Fatalf("non-triangle index count in %s", part.Material.Name)
						}
						for _, p := range part.Mesh.Positions {
							if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
								math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
								t.Fatalf("non-finite vertex position in %s: %+v", part.Material.Name, p)
							}
						}
						nVerts := uint32(len(part.Mesh.Positions))
						for _, idx := range part.Mesh.Indices {
							if idx >= nVerts {
								t.Fatalf("index %d out of range [0,%d) in %s", idx, nVerts, part.Material.Name)
							}
						}
					}
				}
			})
		}
	}
}

func TestMeshCentrifugeFlagsFinishesAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags and seed produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "centrifuge",
			"-preset", "scifi",
			"-finish", "scifi",
			"-open",
			"-tubes", "10",
			"-glow",
			"-scale", "1.25",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("deterministic run failed: %d %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset=scifi") {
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
		t.Fatalf("expected byte-identical deterministic GLB outputs")
	}

	// Scale test: 2x scale doubles height while staying grounded at y=0.
	_, rep1, err := mcntfBuildScene(mcntfOptions{preset: "bench", scale: 1.0, tubes: 6, glow: true, finish: "clinical", seed: 1})
	if err != nil {
		t.Fatalf("scale 1x: %v", err)
	}
	_, rep2, err := mcntfBuildScene(mcntfOptions{preset: "bench", scale: 2.0, tubes: 6, glow: true, finish: "clinical", seed: 1})
	if err != nil {
		t.Fatalf("scale 2x: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-2*rep1.BoundsMax[1]) > 1e-4 || math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected 2x scaled grounded bounds: 1x=%v..%v 2x=%v..%v", rep1.BoundsMin, rep1.BoundsMax, rep2.BoundsMin, rep2.BoundsMax)
	}

	// Tubes count increases triangle count.
	_, rep4, err := mcntfBuildScene(mcntfOptions{preset: "bench", scale: 1.0, tubes: 4, glow: true, finish: "clinical", seed: 1})
	if err != nil {
		t.Fatalf("tubes 4: %v", err)
	}
	_, rep12, err := mcntfBuildScene(mcntfOptions{preset: "bench", scale: 1.0, tubes: 12, glow: true, finish: "clinical", seed: 1})
	if err != nil {
		t.Fatalf("tubes 12: %v", err)
	}
	if rep12.Triangles <= rep4.Triangles {
		t.Fatalf("expected 12 tubes (%d tris) > 4 tubes (%d tris)", rep12.Triangles, rep4.Triangles)
	}

	// Glow toggle controls emissive output on display material.
	builtGlow, _, err := mcntfBuildScene(mcntfOptions{preset: "bench", scale: 1.0, tubes: 8, glow: true, finish: "clinical", seed: 1})
	if err != nil {
		t.Fatalf("glow=true: %v", err)
	}
	builtDark, _, err := mcntfBuildScene(mcntfOptions{preset: "bench", scale: 1.0, tubes: 8, glow: false, finish: "clinical", seed: 1})
	if err != nil {
		t.Fatalf("glow=false: %v", err)
	}
	var glowSum, darkSum float32
	for _, p := range builtGlow.Drawables[0].Parts {
		glowSum += p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
	}
	for _, p := range builtDark.Drawables[0].Parts {
		darkSum += p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
	}
	if glowSum <= 0 || darkSum != 0 {
		t.Fatalf("expected emissive > 0 when glow=true (%v) and == 0 when glow=false (%v)", glowSum, darkSum)
	}

	// All explicit finishes work cleanly.
	for _, fin := range []string{"clinical", "steel", "industrial", "vintage", "scifi"} {
		outFin := filepath.Join(dir, "finish_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "centrifuge", "-preset", "floor", "-finish", fin, "-glow=false", "-out", outFin}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed: %d %s", fin, code, stderr.String())
		}
	}
}

func TestMeshCentrifugeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "centrifuge"},
		{"gen", "mesh", "centrifuge", "extra.glb", "-out", outPath},
		{"gen", "mesh", "centrifuge", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "centrifuge", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "centrifuge", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "centrifuge", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "centrifuge", "-scale", "NaN", "-out", outPath},
		{"gen", "mesh", "centrifuge", "-tubes", "3", "-out", outPath},
		{"gen", "mesh", "centrifuge", "-tubes", "13", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
