package meshai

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

func TestMeshAirshipDockAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"steampunk", "fantasy", "dieselpunk"}

	dir := t.TempDir()
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := madkBuildScene(madkOptions{
				Style:   style,
				Gangway: true,
				Beacons: true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("madkBuildScene(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("unexpected style: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 6 {
				t.Fatalf("unexpected geometry counts for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s invalid mesh part %q: verts=%d indices=%d", style, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s attribute length mismatch on %q", style, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s non-finite position at %d: %v", style, i, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s non-unit normal at %d: %v (len=%v)", style, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s non-finite UV at %d: %v", style, i, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s index out of bounds: %d >= %d", style, idx, len(m.Positions))
						}
					}
				}
			}

			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "airshipdock",
				"-style", style,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("CLI %s exit=%d stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc madkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Submeshes != 6 {
				t.Fatalf("unexpected CLI JSON result: %+v", doc)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != 6 {
				t.Fatalf("style %s expected 6 materials in GLB, got %d", style, len(g.Materials))
			}
		})
	}
}

func TestMeshAirshipDockFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	args := []string{
		"gen", "mesh", "airshipdock",
		"-style", "steampunk",
		"-width", "9.5",
		"-depth", "14.0",
		"-height", "24.0",
		"-gangway=true",
		"-beacons=true",
		"-seed", "42",
	}

	var stdoutA, stderrA bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-o", outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: %d stderr=%s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "style=steampunk") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-o", outB), nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed: %d stderr=%s", code, stderrB.String())
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected deterministic byte-identical GLB output for identical flags and seed")
	}

	// Verify -gangway=false and -beacons=false reduce geometry and omit beacon submesh.
	_, fullRep, err := madkBuildScene(madkOptions{
		Style:   "dieselpunk",
		Width:   10.0,
		Depth:   12.0,
		Height:  26.0,
		Gangway: true,
		Beacons: true,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("full dieselpunk: %v", err)
	}
	_, bareRep, err := madkBuildScene(madkOptions{
		Style:   "dieselpunk",
		Width:   10.0,
		Depth:   12.0,
		Height:  26.0,
		Gangway: false,
		Beacons: false,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("bare dieselpunk: %v", err)
	}
	if bareRep.Submeshes >= fullRep.Submeshes || bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected fewer submeshes/triangles without gangway & beacons: full=%+v bare=%+v", fullRep, bareRep)
	}

	// Verify custom -height changes overall height bounds.
	_, tallRep, err := madkBuildScene(madkOptions{
		Style:   "fantasy",
		Width:   9.0,
		Depth:   14.0,
		Height:  20.0,
		Gangway: true,
		Beacons: true,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("tall fantasy: %v", err)
	}
	_, shortRep, err := madkBuildScene(madkOptions{
		Style:   "fantasy",
		Width:   9.0,
		Depth:   14.0,
		Height:  10.0,
		Gangway: true,
		Beacons: true,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("short fantasy: %v", err)
	}
	if tallRep.BoundsMax[1] <= shortRep.BoundsMax[1] {
		t.Fatalf("expected taller bounds for height=20 vs height=10: tall=%v short=%v", tallRep.BoundsMax, shortRep.BoundsMax)
	}
}

func TestMeshAirshipDockUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "dock.glb")

	cases := [][]string{
		{"gen", "mesh", "airshipdock"},
		{"gen", "mesh", "airshipdock", "extra.glb", "-o", outPath},
		{"gen", "mesh", "airshipdock", "-o", filepath.Join(dir, "dock.obj")},
		{"gen", "mesh", "airshipdock", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "airshipdock", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "airshipdock", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "airshipdock", "-height", "-3", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
