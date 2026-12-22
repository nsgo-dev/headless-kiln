package meshsa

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

func TestMeshSawmillAllPresetsJSON(t *testing.T) {
	presets := []string{"frontier", "bandsaw", "tablesaw", "shed", "logdeck", "vintage"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "sawmill",
				"-out", outPath,
				"-preset", preset,
				"-logs", "4",
				"-planks=true",
				"-finish", "frontier",
				"-seed", "11",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshsawmill %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mswmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != preset || doc.Finish != "frontier" || doc.Logs != 4 || !doc.Planks || doc.Seed != 11 {
				t.Fatalf("unexpected options echo: %+v", doc)
			}
			if doc.Materials != 6 || doc.Submeshes != 6 {
				t.Fatalf("expected 6 material slots, got materials=%d submeshes=%d", doc.Materials, doc.Submeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d bytes=%d", doc.Vertices, doc.Triangles, doc.Bytes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("mesh not grounded at y=0: boundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("unexpectedly flat mesh: boundsMax=%v", doc.BoundsMax)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != 6 {
				t.Fatalf("decoded materials = %d, want 6", len(g.Materials))
			}
		})
	}
}

func TestMeshSawmillFinishesAndFlags(t *testing.T) {
	finishes := []string{"frontier", "industrial", "weathered", "modern"}
	dir := t.TempDir()

	for _, fin := range finishes {
		outPath := filepath.Join(dir, fin+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "sawmill",
			"-out", outPath,
			"-preset", "frontier",
			"-finish", fin,
			"-logs", "2",
			"-planks=false",
			"-roof=false",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("finish %s exit %d, stderr=%s", fin, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "finish="+fin) || !strings.Contains(stdout.String(), "planks=false") {
			t.Fatalf("unexpected text output for %s: %q", fin, stdout.String())
		}
	}

	// Verify -logs, -planks, -roof, and -scale affect geometry and bounds as expected.
	base, baseStats, err := mswmBuild(mswmOptions{
		preset: "frontier", finish: "frontier", scale: 1.0, logs: 1, planks: false, roof: false, seed: 5,
	})
	if err != nil || base == nil {
		t.Fatalf("mswmBuild base failed: %v", err)
	}

	moreLogs, logStats, err := mswmBuild(mswmOptions{
		preset: "frontier", finish: "frontier", scale: 1.0, logs: 6, planks: false, roof: false, seed: 5,
	})
	if err != nil || moreLogs == nil {
		t.Fatalf("mswmBuild moreLogs failed: %v", err)
	}
	if logStats.triangles <= baseStats.triangles {
		t.Fatalf("expected more triangles with 6 logs (%d) than 1 log (%d)", logStats.triangles, baseStats.triangles)
	}

	withPlanks, plankStats, err := mswmBuild(mswmOptions{
		preset: "frontier", finish: "frontier", scale: 1.0, logs: 1, planks: true, roof: false, seed: 5,
	})
	if err != nil || withPlanks == nil {
		t.Fatalf("mswmBuild withPlanks failed: %v", err)
	}
	if plankStats.triangles <= baseStats.triangles {
		t.Fatalf("expected more triangles with planks (%d) than without (%d)", plankStats.triangles, baseStats.triangles)
	}

	withRoof, roofStats, err := mswmBuild(mswmOptions{
		preset: "frontier", finish: "frontier", scale: 1.0, logs: 1, planks: false, roof: true, seed: 5,
	})
	if err != nil || withRoof == nil {
		t.Fatalf("mswmBuild withRoof failed: %v", err)
	}
	if roofStats.boundsMax[1] <= baseStats.boundsMax[1] {
		t.Fatalf("expected taller bounds with roof (%.3f) than without (%.3f)", roofStats.boundsMax[1], baseStats.boundsMax[1])
	}

	scaled, scaledStats, err := mswmBuild(mswmOptions{
		preset: "frontier", finish: "frontier", scale: 2.0, logs: 1, planks: false, roof: false, seed: 5,
	})
	if err != nil || scaled == nil {
		t.Fatalf("mswmBuild scaled failed: %v", err)
	}
	if math.Abs(scaledStats.boundsMax[1]-baseStats.boundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f to be 2x base %.4f", scaledStats.boundsMax[1], baseStats.boundsMax[1])
	}
}

func TestMeshSawmillDeterminismAndValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "sawmill", "-out", outA, "-preset", "shed", "-finish", "industrial", "-logs", "5", "-planks=true", "-seed", "42", "-json"}
	argsB := []string{"gen", "mesh", "sawmill", "-out", outB, "-preset", "shed", "-finish", "industrial", "-logs", "5", "-planks=true", "-seed", "42", "-json"}

	var outBufA, errBufA, outBufB, errBufB bytes.Buffer
	if code := Run(argsA, nil, &outBufA, &errBufA); code != ExitOK {
		t.Fatalf("run A failed (%d): %s", code, errBufA.String())
	}
	if code := Run(argsB, nil, &outBufB, &errBufB); code != ExitOK {
		t.Fatalf("run B failed (%d): %s", code, errBufB.String())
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
		t.Fatalf("expected deterministic GLB bytes for identical seed and options")
	}

	// Validate mesh invariants across all presets.
	for _, preset := range []string{"frontier", "bandsaw", "tablesaw", "shed", "logdeck", "vintage"} {
		built, _, err := mswmBuild(mswmOptions{
			preset: preset, finish: "weathered", scale: 1.0, logs: 3, planks: true, roof: true, seed: 9,
		})
		if err != nil {
			t.Fatalf("mswmBuild %s: %v", preset, err)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				if len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("%s part %s: indices not multiple of 3 (%d)", preset, p.Material.Name, len(p.Mesh.Indices))
				}
				nVerts := uint32(len(p.Mesh.Positions))
				if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
					t.Fatalf("%s part %s: mismatched attribute counts", preset, p.Material.Name)
				}
				for _, idx := range p.Mesh.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %s: out-of-range index %d >= %d", preset, p.Material.Name, idx, nVerts)
					}
				}
				for _, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("%s part %s: non-finite position %+v", preset, p.Material.Name, v)
					}
				}
				for _, n := range p.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %s: non-unit normal %+v (len=%v)", preset, p.Material.Name, n, l)
					}
				}
			}
		}
	}
}

func TestMeshSawmillUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "sawmill"}},
		{"extra_arg", []string{"gen", "mesh", "sawmill", "-out", outPath, "extra"}},
		{"bad_preset", []string{"gen", "mesh", "sawmill", "-out", outPath, "-preset", "chainsaw"}},
		{"bad_finish", []string{"gen", "mesh", "sawmill", "-out", outPath, "-finish", "chrome"}},
		{"zero_scale", []string{"gen", "mesh", "sawmill", "-out", outPath, "-scale", "0"}},
		{"neg_scale", []string{"gen", "mesh", "sawmill", "-out", outPath, "-scale", "-1"}},
		{"logs_too_low", []string{"gen", "mesh", "sawmill", "-out", outPath, "-logs", "0"}},
		{"logs_too_high", []string{"gen", "mesh", "sawmill", "-out", outPath, "-logs", "7"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
