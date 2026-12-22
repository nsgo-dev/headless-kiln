package meshfo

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

func TestMeshFountainPlazaAllPresetsAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"european", "courtyard", "modern", "fantasy", "garden", "ruined"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "fountainplaza",
				"-preset", preset,
				"-benches", "4",
				"-lamps", "4",
				"-water=true",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d: stdout=%s stderr=%s", preset, code, stdout.String(), stderr.String())
			}

			var doc mfplPlazaResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != preset || doc.Output != outPath {
				t.Fatalf("unexpected doc metadata: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
				t.Fatalf("expected rich multi-material mesh, got verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected plaza grounded on y=0, got boundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("expected non-trivial height, got boundsMax=%v", doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("material count mismatch: glb=%d report=%d", len(g.Materials), doc.Submeshes)
			}

			// Validate mesh geometry directly via mfplBuild.
			built, _, err := mfplBuild(mfplOptions{
				Preset:  preset,
				Scale:   1.0,
				Benches: 4,
				Lamps:   4,
				Water:   true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("mfplBuild(%s): %v", preset, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("mismatched vertex attributes in %s", p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid index count %d in %s", len(p.Mesh.Indices), p.Material.Name)
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("non-finite position %v in %s", pos, p.Material.Name)
						}
						if pos.Y < -1e-4 {
							t.Fatalf("vertex below ground y=0: %v in %s", pos, p.Material.Name)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("index %d out of range (%d) in %s", idx, nVerts, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshFountainPlazaFlagsAndFinishes(t *testing.T) {
	dir := t.TempDir()

	// Finishes override test.
	finishes := []string{"limestone", "marble", "terracotta", "granite", "mossy"}
	for _, fin := range finishes {
		outPath := filepath.Join(dir, "fin-"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "fountainplaza",
			"-preset", "european",
			"-finish", fin,
			"-json",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed: %s", fin, stderr.String())
		}
		var doc mfplPlazaResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal finish %s: %v", fin, err)
		}
		if doc.Finish != fin {
			t.Fatalf("got finish=%q, want %q", doc.Finish, fin)
		}
	}

	// Water toggle, benches/lamps counts, and scale check.
	_, repBase, err := mfplBuild(mfplOptions{Preset: "european", Scale: 1.0, Benches: 4, Lamps: 4, Water: true, Seed: 1})
	if err != nil {
		t.Fatalf("build base: %v", err)
	}
	_, repDry, err := mfplBuild(mfplOptions{Preset: "european", Scale: 1.0, Benches: 0, Lamps: 0, Water: false, Seed: 1})
	if err != nil {
		t.Fatalf("build dry: %v", err)
	}
	if repDry.Triangles >= repBase.Triangles {
		t.Fatalf("expected fewer triangles with benches=0 lamps=0 water=false: dry=%d base=%d", repDry.Triangles, repBase.Triangles)
	}
	for _, m := range repDry.Materials {
		if m == "water_surface" || m == "plaza_bench" || m == "lamp_metal" || m == "lamp_glow" {
			t.Fatalf("unexpected material %q when benches=0 lamps=0 water=false", m)
		}
	}

	_, repScaled, err := mfplBuild(mfplOptions{Preset: "european", Scale: 2.0, Benches: 4, Lamps: 4, Water: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repBase.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale=2 height mismatch: got %.4f, want %.4f", repScaled.BoundsMax[1], repBase.BoundsMax[1]*2.0)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled plaza not grounded on y=0: %v", repScaled.BoundsMin)
	}
}

func TestMeshFountainPlazaDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "fountainplaza", "-preset", "courtyard", "-seed", "42", "-out", outA}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %s", stderr.String())
	}
	if !strings.Contains(stdout.String(), outA) || !strings.Contains(stdout.String(), "preset=courtyard") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "fountainplaza", "-preset", "courtyard", "-seed", "42", "-out", outB}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %s", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "fountainplaza", "-preset", "courtyard", "-seed", "99", "-out", outC}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run C failed: %s", stderr.String())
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
		t.Fatalf("same seed produced non-deterministic GLB output")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB output")
	}
}

func TestMeshFountainPlazaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "plaza.glb")

	cases := [][]string{
		{"gen", "mesh", "fountainplaza"},
		{"gen", "mesh", "fountainplaza", "extra", "-out", outPath},
		{"gen", "mesh", "fountainplaza", "-out", filepath.Join(dir, "plaza.obj")},
		{"gen", "mesh", "fountainplaza", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "fountainplaza", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "fountainplaza", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "fountainplaza", "-benches", "-1", "-out", outPath},
		{"gen", "mesh", "fountainplaza", "-benches", "7", "-out", outPath},
		{"gen", "mesh", "fountainplaza", "-lamps", "-1", "-out", outPath},
		{"gen", "mesh", "fountainplaza", "-lamps", "7", "-out", outPath},
		{"gen", "mesh", "fountainplaza", "-finish", "obsidian", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
