package meshpi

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

func TestMeshPingPongAllPresets(t *testing.T) {
	presets := []string{"tournament", "recroom", "outdoor", "folded", "arena", "mini"}
	reports := make(map[string]mpgpReport, len(presets))

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mpgpBuild(mpgpOptions{
				preset:  preset,
				scale:   1.0,
				paddles: 2,
				balls:   3,
				seed:    42,
			})
			if err != nil {
				t.Fatalf("mpgpBuild(%s) failed: %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("preset mismatch: got %q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("unexpected mesh stats for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s too short: boundsMax=%v", preset, rep.BoundsMax)
			}

			// Validate every submesh has finite vertices, unit normals, matching UVs, and valid indices.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s has invalid counts: verts=%d indices=%d", preset, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %s attribute length mismatch", preset, p.Material.Name)
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %s non-finite vertex at %d: %v", preset, p.Material.Name, i, v)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s part %s non-unit normal at %d: %v (len=%v)", preset, p.Material.Name, i, n, l)
						}
					}
					nVerts := uint32(len(m.Positions))
					for _, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s part %s index %d out of range [0,%d)", preset, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
			reports[preset] = rep
		})
	}

	// Cross-preset geometric sanity checks.
	if reports["mini"].BoundsMax[0] >= reports["tournament"].BoundsMax[0] {
		t.Fatalf("expected mini table to be smaller than tournament: mini=%v tournament=%v", reports["mini"].BoundsMax, reports["tournament"].BoundsMax)
	}
	if reports["arena"].BoundsMax[0] <= reports["tournament"].BoundsMax[0] {
		t.Fatalf("expected arena barriers to extend wider than tournament table: arena=%v tournament=%v", reports["arena"].BoundsMax, reports["tournament"].BoundsMax)
	}
	if reports["folded"].BoundsMax[1] <= reports["tournament"].BoundsMax[1]+0.4 {
		t.Fatalf("expected folded table to stand taller than flat tournament table: folded=%v tournament=%v", reports["folded"].BoundsMax, reports["tournament"].BoundsMax)
	}
	if !reports["arena"].Scoreboard {
		t.Fatalf("expected arena preset to include scoreboard")
	}
}

func TestMeshPingPongFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce byte-identical GLB files.
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mpgpOptions{
		preset:     "tournament",
		scale:      1.0,
		paddles:    4,
		balls:      6,
		scoreboard: true,
		color:      "charcoal",
		seed:       99,
	}
	if _, err := mpgpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mpgpWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected deterministic byte-identical GLB output for same seed")
	}

	// Scale check: scale=2.0 doubles height and span.
	_, rep1, err := mpgpBuild(mpgpOptions{preset: "tournament", scale: 1.0, paddles: 0, balls: 0, seed: 1})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := mpgpBuild(mpgpOptions{preset: "tournament", scale: 2.0, paddles: 0, balls: 0, seed: 1})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scale=2 to double height: h1=%v h2=%v", rep1.BoundsMax[1], rep2.BoundsMax[1])
	}

	// Scoreboard flag adds geometry.
	_, repNoSB, err := mpgpBuild(mpgpOptions{preset: "recroom", scale: 1.0, paddles: 2, balls: 2, scoreboard: false, seed: 1})
	if err != nil {
		t.Fatalf("build without scoreboard: %v", err)
	}
	_, repWithSB, err := mpgpBuild(mpgpOptions{preset: "recroom", scale: 1.0, paddles: 2, balls: 2, scoreboard: true, seed: 1})
	if err != nil {
		t.Fatalf("build with scoreboard: %v", err)
	}
	if repWithSB.Triangles <= repNoSB.Triangles {
		t.Fatalf("expected -scoreboard to increase triangle count: without=%d with=%d", repNoSB.Triangles, repWithSB.Triangles)
	}

	// Color overrides.
	for _, col := range []string{"blue", "green", "charcoal", "concrete"} {
		_, repC, err := mpgpBuild(mpgpOptions{preset: "tournament", scale: 1.0, paddles: 1, balls: 1, color: col, seed: 1})
		if err != nil {
			t.Fatalf("color %s failed: %v", col, err)
		}
		if repC.Color != col {
			t.Fatalf("expected color %q, got %q", col, repC.Color)
		}
	}
}

func TestMeshPingPongCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "arena.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pingpong",
		"-preset", "arena",
		"-scale", "1.0",
		"-paddles", "4",
		"-balls", "8",
		"-scoreboard",
		"-color", "blue",
		"-seed", "7",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpingpong arena exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpgpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "arena" || doc.Color != "blue" || doc.Paddles != 4 ||
		doc.Balls != 8 || !doc.Scoreboard || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes || len(g.Materials) < 8 {
		t.Fatalf("expected >=8 materials matching submeshes (%d), got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for outdoor concrete park table.
	outPlain := filepath.Join(dir, "outdoor.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pingpong",
		"-preset", "outdoor",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpingpong outdoor exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "preset=outdoor") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPingPongCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pingpong"},
		{"gen", "mesh", "pingpong", "extra.glb", "-out", outPath},
		{"gen", "mesh", "pingpong", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "pingpong", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "pingpong", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "pingpong", "-paddles", "-1", "-out", outPath},
		{"gen", "mesh", "pingpong", "-paddles", "5", "-out", outPath},
		{"gen", "mesh", "pingpong", "-balls", "-1", "-out", outPath},
		{"gen", "mesh", "pingpong", "-balls", "13", "-out", outPath},
		{"gen", "mesh", "pingpong", "-color", "magenta", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
