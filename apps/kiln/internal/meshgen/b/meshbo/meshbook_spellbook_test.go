package meshbo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshSpellbookAllPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name         string
		defaultOpen  bool
		minSubmeshes int
	}{
		{"lectern", true, 6},
		{"closed", false, 5},
		{"floating", true, 6},
		{"chained", false, 5},
		{"stack", false, 6},
		{"altar", true, 6},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := clikit.Run([]*clikit.Command{mspbCommand}, []string{
				"gen", "mesh", "book",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh book %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mspbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Open != tc.defaultOpen || !doc.Glow || doc.Color != "crimson" {
				t.Fatalf("unexpected options in report: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded BoundsMin.Y == 0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
			}

			// Verify GLB loads cleanly and has valid mesh data.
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

			// Direct builder check for finite positions, unit normals, and valid indices.
			built, _, err := mspbBuild(mspbOptions{
				preset: tc.name,
				scale:  1.0,
				open:   tc.defaultOpen,
				glow:   true,
				color:  "crimson",
				seed:   1,
			})
			if err != nil {
				t.Fatalf("mspbBuild(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %d attribute length mismatch: pos=%d nrm=%d uv=%d", pi, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %d invalid index count: %d", pi, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %d index %d out of range [0,%d)", pi, idx, nVerts)
						}
					}
					for vi, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %d vert %d non-finite pos: %+v", pi, vi, pos)
						}
					}
					for vi, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %d vert %d non-unit normal len=%v (%+v)", pi, vi, l, nrm)
						}
					}
				}
			}
		})
	}
}

func TestMeshSpellbookFlagsAndColors(t *testing.T) {
	dir := t.TempDir()

	// All 5 leather color palettes.
	for _, col := range []string{"crimson", "indigo", "emerald", "obsidian", "leather"} {
		outPath := filepath.Join(dir, "color_"+col+".glb")
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mspbCommand}, []string{
			"gen", "mesh", "book",
			"-style", "closed",
			"-cover-color", col,
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s failed: exit=%d stderr=%s", col, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "color="+col) || !strings.Contains(stdout.String(), outPath) {
			t.Fatalf("unexpected plain stdout for %s: %q", col, stdout.String())
		}
	}

	// Explicit -open=false and -lit=false on lectern vs open+glow.
	_, repOpenGlow, err := mspbBuild(mspbOptions{preset: "lectern", scale: 1.0, open: true, glow: true, color: "indigo", seed: 1})
	if err != nil {
		t.Fatalf("build open+glow: %v", err)
	}
	_, repClosedNoGlow, err := mspbBuild(mspbOptions{preset: "lectern", scale: 1.0, open: false, glow: false, color: "indigo", seed: 1})
	if err != nil {
		t.Fatalf("build closed+noglow: %v", err)
	}
	if repOpenGlow.Triangles == repClosedNoGlow.Triangles {
		t.Fatalf("expected open+glow and closed+noglow to produce different geometry, both had %d tris", repOpenGlow.Triangles)
	}

	// -open=true overrides closed/chained/stack defaults.
	for _, preset := range []string{"closed", "chained", "stack"} {
		_, rep, err := mspbBuild(mspbOptions{preset: preset, scale: 1.0, open: true, glow: true, color: "emerald", seed: 3})
		if err != nil {
			t.Fatalf("build %s open=true: %v", preset, err)
		}
		if rep.Vertices <= 0 || math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("invalid open %s: %+v", preset, rep)
		}
	}

	// -scale doubles bounds cleanly while staying grounded at Y=0.
	_, rep1, err := mspbBuild(mspbOptions{preset: "altar", scale: 1.0, open: true, glow: true, color: "crimson", seed: 2})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := mspbBuild(mspbOptions{preset: "altar", scale: 2.5, open: true, glow: true, color: "crimson", seed: 2})
	if err != nil {
		t.Fatalf("build scale 2.5: %v", err)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled BoundsMin.Y=%v, want 0", rep2.BoundsMin[1])
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.5) > 1e-3 {
		t.Fatalf("scaled height %v != 2.5 * %v", rep2.BoundsMax[1], rep1.BoundsMax[1])
	}
}

func TestMeshSpellbookDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	runOnce := func(out string, seed string) []byte {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mspbCommand}, []string{
			"gen", "mesh", "book",
			"-style", "stack",
			"-cover-color", "obsidian",
			"-seed", seed,
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s exit=%d stderr=%s", seed, code, stderr.String())
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		return data
	}

	bytesA := runOnce(outA, "42")
	bytesB := runOnce(outB, "42")
	bytesC := runOnce(outC, "99")

	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("same seed produced non-deterministic GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB output")
	}
}

func TestMeshSpellbookCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "book"},
		{"gen", "mesh", "book", "extra.glb", "-o", outPath},
		{"gen", "mesh", "book", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "book", "-cover-color", "neonpink", "-o", outPath},
		{"gen", "mesh", "book", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "book", "-scale", "-1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mspbCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
