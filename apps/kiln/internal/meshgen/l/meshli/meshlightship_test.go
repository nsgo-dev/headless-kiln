package meshli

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

func TestMeshLightshipAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name     string
		wantW    float64
		wantD    float64
		wantH    float64
		minMats  int
		checkMat string
	}{
		{"lightship", 9.0, 34.0, 19.5, 10, "lightship_hull_crimson"},
		{"tugboat", 8.4, 22.0, 12.5, 10, "tugboat_hull_navy"},
		{"research", 11.0, 40.0, 18.0, 10, "research_hull_orange"},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mlshBuildScene(mlshOptions{
				Style: tc.name,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mlshBuildScene(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name || !rep.Lit {
				t.Fatalf("unexpected report header: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < tc.minMats {
				t.Fatalf("unexpected geometry counts: %+v", rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if math.Abs(rep.Width-tc.wantW) > 1e-3 || math.Abs(rep.Depth-tc.wantD) > 1e-3 || math.Abs(rep.Height-tc.wantH) > 1e-3 {
				t.Fatalf("style %s dimensions = (%.3f, %.3f, %.3f), want (%.3f, %.3f, %.3f)",
					tc.name, rep.Width, rep.Depth, rep.Height, tc.wantW, tc.wantD, tc.wantH)
			}

			foundMat := false
			for _, mName := range rep.Materials {
				if mName == tc.checkMat {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("style %s missing expected material %q in %v", tc.name, tc.checkMat, rep.Materials)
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
			code := Run([]string{
				"gen", "mesh", "lightship",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("CLI %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mlshResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Submeshes < tc.minMats {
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
			if len(g.Materials) < tc.minMats {
				t.Fatalf("style %s expected >= %d materials in GLB, got %d", tc.name, tc.minMats, len(g.Materials))
			}
		})
	}
}

func TestMeshLightshipLitToggleCustomDimsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outUnlit := filepath.Join(dir, "unlit.glb")

	args := []string{
		"gen", "mesh", "lightship",
		"-style", "lightship",
		"-width", "10.5",
		"-depth", "38.0",
		"-height", "21.0",
		"-lit=true",
		"-seed", "42",
	}

	var stdoutA, stderrA bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-o", outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: %d stderr=%s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) ||
		!strings.Contains(stdoutA.String(), "style=lightship") ||
		!strings.Contains(stdoutA.String(), "lit=true") {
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

	// Verify -lit=false disables emissive materials on beacon and bridge glass.
	builtLit, _, err := mlshBuildScene(mlshOptions{Style: "lightship", Lit: true, Seed: 42})
	if err != nil {
		t.Fatalf("mlshBuildScene lit: %v", err)
	}
	builtUnlit, _, err := mlshBuildScene(mlshOptions{Style: "lightship", Lit: false, Seed: 42})
	if err != nil {
		t.Fatalf("mlshBuildScene unlit: %v", err)
	}
	mlshCheckEmissive := func(partsLen int, wantLit bool, check func(name string) (float32, bool)) {
		if partsLen == 0 {
			t.Fatalf("expected parts")
		}
		for _, matName := range []string{"lightship_fresnel_beacon", "lightship_bridge_glass"} {
			mag, ok := check(matName)
			if !ok {
				t.Fatalf("missing material %s", matName)
			}
			if wantLit && mag <= 0.1 {
				t.Fatalf("expected emissive > 0.1 on %s when lit=true, got %v", matName, mag)
			}
			if !wantLit && mag > 1e-5 {
				t.Fatalf("expected emissive == 0 on %s when lit=false, got %v", matName, mag)
			}
		}
	}
	mlshFindEmissive := func(parts []*mlshPartView, name string) (float32, bool) {
		for _, p := range parts {
			if p.name == name {
				return p.emissiveMag, true
			}
		}
		return 0, false
	}

	litViews := make([]*mlshPartView, 0)
	for _, p := range builtLit.Drawables[0].Parts {
		e := p.Material.Emissive
		litViews = append(litViews, &mlshPartView{name: p.Material.Name, emissiveMag: e.X + e.Y + e.Z})
	}
	unlitViews := make([]*mlshPartView, 0)
	for _, p := range builtUnlit.Drawables[0].Parts {
		e := p.Material.Emissive
		unlitViews = append(unlitViews, &mlshPartView{name: p.Material.Name, emissiveMag: e.X + e.Y + e.Z})
	}
	mlshCheckEmissive(len(litViews), true, func(n string) (float32, bool) { return mlshFindEmissive(litViews, n) })
	mlshCheckEmissive(len(unlitViews), false, func(n string) (float32, bool) { return mlshFindEmissive(unlitViews, n) })

	var stdoutU, stderrU bytes.Buffer
	if code := Run([]string{"gen", "mesh", "lightship", "-style", "research", "-lit=false", "-o", outUnlit}, nil, &stdoutU, &stderrU); code != ExitOK {
		t.Fatalf("unlit CLI run failed: %d stderr=%s", code, stderrU.String())
	}
	if !strings.Contains(stdoutU.String(), "lit=false") {
		t.Fatalf("expected lit=false in stdout, got %q", stdoutU.String())
	}
}

type mlshPartView struct {
	name        string
	emissiveMag float32
}

func TestMeshLightshipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "lightship"},
		{"gen", "mesh", "lightship", "extra.glb", "-o", outPath},
		{"gen", "mesh", "lightship", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "lightship", "-width", "0", "-o", outPath},
		{"gen", "mesh", "lightship", "-width", "-5", "-o", outPath},
		{"gen", "mesh", "lightship", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "lightship", "-depth", "-10", "-o", outPath},
		{"gen", "mesh", "lightship", "-height", "0", "-o", outPath},
		{"gen", "mesh", "lightship", "-height", "-3", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
