package meshty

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

func TestMeshTypewriterPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		defaultColor string
		minSubmeshes int
	}{
		{"classic", "black", 6},
		{"portable", "mint", 6},
		{"noir", "black", 7},
		{"electric", "cream", 6},
		{"brass", "brass", 7},
		{"weathered", "weathered", 6},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "typewriter",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtypResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Color != tc.defaultColor {
				t.Fatalf("preset/color mismatch: got preset=%q color=%q", doc.Preset, doc.Color)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.15 {
				t.Fatalf("expected realistic height > 0.15m, got %v", doc.BoundsMax)
			}

			// Validate exported GLB loads cleanly and has matching materials.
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

			// Validate built mesh invariants (indices in bounds, finite unit normals, matching UVs).
			built, _, err := mtypBuildModel(mtypOptions{
				Preset:   tc.name,
				Scale:    1.0,
				Paper:    true,
				Carriage: 0.0,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mtypBuildModel failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d", nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("invalid index count %d", len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("index %d out of range [0, %d)", idx, nVerts)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal %v (len=%v)", n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshTypewriterFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must yield byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "typewriter",
			"-preset", "noir",
			"-color", "red",
			"-scale", "1.5",
			"-paper=true",
			"-carriage", "-0.65",
			"-ribbon=true",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: exit=%d stderr=%s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=noir") || !strings.Contains(stdout.String(), "color=red") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLBs, lengths %d vs %d", len(bytesA), len(bytesB))
	}

	// Verify -paper=false removes paper submesh and reduces height.
	_, repWithPaper, err := mtypBuildModel(mtypOptions{Preset: "classic", Scale: 1.0, Paper: true, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, repNoPaper, err := mtypBuildModel(mtypOptions{Preset: "classic", Scale: 1.0, Paper: false, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if repNoPaper.Submeshes >= repWithPaper.Submeshes || repNoPaper.BoundsMax[1] >= repWithPaper.BoundsMax[1] {
		t.Fatalf("expected -paper=false to drop paper submesh and lower height: with=%+v without=%+v", repWithPaper, repNoPaper)
	}

	// Verify -carriage shifts carriage horizontal bounds.
	_, repLeft, err := mtypBuildModel(mtypOptions{Preset: "classic", Scale: 1.0, Paper: true, Carriage: -1.0, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, repRight, err := mtypBuildModel(mtypOptions{Preset: "classic", Scale: 1.0, Paper: true, Carriage: 1.0, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !(repLeft.BoundsMin[0] < repRight.BoundsMin[0] && repLeft.BoundsMax[0] < repRight.BoundsMax[0]) {
		t.Fatalf("expected -carriage=-1 to shift bounds left relative to +1: left=[%v,%v] right=[%v,%v]",
			repLeft.BoundsMin[0], repLeft.BoundsMax[0], repRight.BoundsMin[0], repRight.BoundsMax[0])
	}

	// Verify -ribbon=true adds geometry and extends right bound.
	_, repNoRib, err := mtypBuildModel(mtypOptions{Preset: "classic", Scale: 1.0, Paper: true, Ribbon: false, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, repWithRib, err := mtypBuildModel(mtypOptions{Preset: "classic", Scale: 1.0, Paper: true, Ribbon: true, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if repWithRib.Vertices <= repNoRib.Vertices || repWithRib.BoundsMax[0] <= repNoRib.BoundsMax[0] {
		t.Fatalf("expected -ribbon=true to add tin geometry: without=%+v with=%+v", repNoRib, repWithRib)
	}

	// Verify -scale scales dimensions linearly while staying grounded at y=0.
	_, repScaled, err := mtypBuildModel(mtypOptions{Preset: "classic", Scale: 2.0, Paper: true, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected scaled model grounded at y=0, got %v", repScaled.BoundsMin[1])
	}
	if math.Abs(repScaled.BoundsMax[1]-2.0*repWithPaper.BoundsMax[1]) > 1e-3 {
		t.Fatalf("expected 2x height, got %v vs 2*%v", repScaled.BoundsMax[1], repWithPaper.BoundsMax[1])
	}

	// Verify all explicit color choices are accepted.
	for _, c := range []string{"black", "mint", "red", "cream", "brass", "weathered"} {
		_, rep, err := mtypBuildModel(mtypOptions{Preset: "portable", Scale: 1.0, Color: c, Seed: 1})
		if err != nil {
			t.Fatalf("color %q failed: %v", c, err)
		}
		if rep.Color != c {
			t.Fatalf("expected color %q, got %q", c, rep.Color)
		}
	}
}

func TestMeshTypewriterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "typewriter"},
		{"gen", "mesh", "typewriter", "extra.glb", "-out", outPath},
		{"gen", "mesh", "typewriter", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "typewriter", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "typewriter", "-scale", "-2", "-out", outPath},
		{"gen", "mesh", "typewriter", "-carriage", "-1.5", "-out", outPath},
		{"gen", "mesh", "typewriter", "-carriage", "1.5", "-out", outPath},
		{"gen", "mesh", "typewriter", "-color", "neonpink", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
