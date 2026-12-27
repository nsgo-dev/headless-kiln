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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshFishingPierAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"coastal", 9},
		{"boardwalk", 9},
		{"lake", 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mfprBuildScene(mfprOptions{
				Style:  tc.name,
				Scale:  1.0,
				Props:  true,
				Lights: true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mfprBuildScene(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name || !rep.HasEmissive {
				t.Fatalf("unexpected report style/emissive: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts: %+v", rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", tc.name, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s invalid mesh part %q: verts=%d indices=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s attribute length mismatch on %q", tc.name, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s non-finite position at %d: %v", tc.name, i, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s non-unit normal at %d: %v (len=%v)", tc.name, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s non-finite UV at %d: %v", tc.name, i, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s index out of bounds: %d >= %d", tc.name, idx, len(m.Positions))
						}
					}
				}
			}

			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mfprCommand}, []string{
				"gen", "mesh", "pier",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("CLI %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mfprResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected CLI JSON result: %+v", doc)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minSubmeshes {
				t.Fatalf("style %s expected >= %d materials in GLB, got %d", tc.name, tc.minSubmeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshFishingPierFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	args := []string{
		"gen", "mesh", "pier",
		"-style", "coastal",
		"-width", "4.8",
		"-depth", "12.0",
		"-height", "2.8",
		"-scale", "1.1",
		"-props=true",
		"-lit=true",
		"-seed", "42",
	}

	var stdoutA, stderrA bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mfprCommand}, append(append([]string(nil), args...), "-o", outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: %d stderr=%s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "style=coastal") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mfprCommand}, append(append([]string(nil), args...), "-o", outB), nil, &stdoutB, &stderrB); code != ExitOK {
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

	// Verify -props=false and -lit=false reduce geometry and remove emissive lights.
	_, fullRep, err := mfprBuildScene(mfprOptions{
		Style:  "coastal",
		Scale:  1.0,
		Props:  true,
		Lights: true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("full coastal: %v", err)
	}
	_, bareRep, err := mfprBuildScene(mfprOptions{
		Style:  "coastal",
		Scale:  1.0,
		Props:  false,
		Lights: false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("bare coastal: %v", err)
	}
	if bareRep.HasEmissive || bareRep.Submeshes >= fullRep.Submeshes || bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected fewer submeshes/triangles and no emissive without props & lights: full=%+v bare=%+v", fullRep, bareRep)
	}

	// Verify -scale scales height proportionally.
	_, scaledRep, err := mfprBuildScene(mfprOptions{
		Style:  "lake",
		Scale:  2.0,
		Props:  true,
		Lights: true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("scaled lake: %v", err)
	}
	_, unitRep, err := mfprBuildScene(mfprOptions{
		Style:  "lake",
		Scale:  1.0,
		Props:  true,
		Lights: true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("unit lake: %v", err)
	}
	if math.Abs(scaledRep.BoundsMax[1]-unitRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scaled max Y: unit=%v scaled=%v", unitRep.BoundsMax[1], scaledRep.BoundsMax[1])
	}
}

func TestMeshFishingPierCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pier"},
		{"gen", "mesh", "pier", "extra.glb", "-o", outPath},
		{"gen", "mesh", "pier", "-o", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "pier", "-style", "marina", "-o", outPath},
		{"gen", "mesh", "pier", "-width", "0", "-o", outPath},
		{"gen", "mesh", "pier", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "pier", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "pier", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "pier", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "pier", "-scale", "-1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mfprCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
