package meshst

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshSteamshipAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name      string
		defWidth  float64
		defDepth  float64
		defHeight float64
		minMats   int
	}{
		{"riverboat", 7.2, 22.0, 11.5, 11},
		{"paddle", 8.6, 28.0, 13.0, 11},
		{"launch", 2.8, 9.6, 3.4, 11},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "steamship",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh steamship %s exit %d: stdout=%s stderr=%s", tc.name, code, stdout.String(), stderr.String())
			}

			var doc mstmsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected doc metadata: %+v", doc)
			}
			if doc.Style != tc.name ||
				math.Abs(doc.Width-tc.defWidth) > 1e-6 ||
				math.Abs(doc.Depth-tc.defDepth) > 1e-6 ||
				math.Abs(doc.Height-tc.defHeight) > 1e-6 {
				t.Fatalf("unexpected defaults for %s: %+v", tc.name, doc)
			}
			if !doc.Lit || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats for %s: %+v", tc.name, doc)
			}
			if doc.Submeshes < tc.minMats || len(doc.Materials) < tc.minMats {
				t.Fatalf("expected >= %d materials for %s, got submeshes=%d mats=%v", tc.minMats, tc.name, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.defHeight*0.85 {
				t.Fatalf("style %s boundsMax[1] (%.3f) too low for target height (%.3f)", tc.name, doc.BoundsMax[1], tc.defHeight)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("expected >= %d GLB materials for %s, got %d", tc.minMats, tc.name, len(g.Materials))
			}
		})
	}
}

func mstmsAssertValidBuilt(t *testing.T, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) == 0 || len(built.Drawables[0].Parts) == 0 {
		t.Fatalf("expected non-empty drawables and parts")
	}
	for _, p := range built.Drawables[0].Parts {
		nVerts := len(p.Mesh.Positions)
		if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
			t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d", p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
		}
		if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
			t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
		}
		for i, v := range p.Mesh.Positions {
			if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
				math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
				math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
				t.Fatalf("part %s non-finite position at %d: %v", p.Material.Name, i, v)
			}
		}
		for i, n := range p.Mesh.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
				t.Fatalf("part %s non-unit normal at %d: %v (len=%v)", p.Material.Name, i, n, l)
			}
		}
		for i, uv := range p.Mesh.UVs {
			if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
				math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
				t.Fatalf("part %s non-finite UV at %d: %v", p.Material.Name, i, uv)
			}
		}
		for _, idx := range p.Mesh.Indices {
			if int(idx) >= nVerts {
				t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
			}
		}
	}
}

func TestMeshSteamshipFlagsAndValidity(t *testing.T) {
	for _, style := range []string{"riverboat", "paddle", "launch"} {
		t.Run(style, func(t *testing.T) {
			optsBase := mstmsOptions{
				style:  style,
				width:  6.0,
				depth:  18.0,
				height: 9.5,
				spin:   0,
				lit:    true,
				seed:   17,
			}
			builtLit, repLit, err := mstmsBuildScene(optsBase)
			if err != nil {
				t.Fatalf("build lit %s: %v", style, err)
			}
			mstmsAssertValidBuilt(t, builtLit)
			if math.Abs(repLit.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: not grounded at y=0: %v", style, repLit.BoundsMin)
			}

			optsUnlit := optsBase
			optsUnlit.lit = false
			builtUnlit, _, err := mstmsBuildScene(optsUnlit)
			if err != nil {
				t.Fatalf("build unlit %s: %v", style, err)
			}
			mstmsAssertValidBuilt(t, builtUnlit)

			checkGlow := func(built *scenemodel.Built, wantLit bool) {
				found := false
				for _, p := range built.Drawables[0].Parts {
					if p.Material.Name != "steamship_glow" {
						continue
					}
					found = true
					e := p.Material.Emissive
					mag := e.X + e.Y + e.Z
					if wantLit && mag <= 0 {
						t.Fatalf("%s: expected lit steamship_glow emissive > 0, got %v", style, e)
					}
					if !wantLit && mag != 0 {
						t.Fatalf("%s: expected unlit steamship_glow emissive == 0, got %v", style, e)
					}
				}
				if !found {
					t.Fatalf("%s: steamship_glow material not found", style)
				}
			}
			checkGlow(builtLit, true)
			checkGlow(builtUnlit, false)

			// Verify -spin rotates the paddlewheel/propeller geometry.
			optsSpun := optsBase
			optsSpun.spin = 37.5
			builtSpun, repSpun, err := mstmsBuildScene(optsSpun)
			if err != nil {
				t.Fatalf("build spun %s: %v", style, err)
			}
			mstmsAssertValidBuilt(t, builtSpun)
			if repSpun.Triangles != repLit.Triangles {
				t.Fatalf("%s: spin changed triangle count (%d vs %d)", style, repSpun.Triangles, repLit.Triangles)
			}
			if math.Abs(repSpun.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: spun vessel not grounded at y=0: %v", style, repSpun.BoundsMin)
			}

			// At least one vertex position must differ when spun.
			diffFound := false
			for pi := range builtLit.Drawables[0].Parts {
				pA := builtLit.Drawables[0].Parts[pi].Mesh.Positions
				pB := builtSpun.Drawables[0].Parts[pi].Mesh.Positions
				for vi := range pA {
					if math.Abs(float64(pA[vi].X-pB[vi].X)) > 1e-4 ||
						math.Abs(float64(pA[vi].Y-pB[vi].Y)) > 1e-4 ||
						math.Abs(float64(pA[vi].Z-pB[vi].Z)) > 1e-4 {
						diffFound = true
						break
					}
				}
				if diffFound {
					break
				}
			}
			if !diffFound {
				t.Fatalf("%s: expected -spin=37.5 to move paddlewheel/propeller vertices", style)
			}
		})
	}
}

func TestMeshSteamshipDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	args := func(out string) []string {
		return []string{
			"gen", "mesh", "steamship",
			"-style", "paddle",
			"-width", "9.0",
			"-depth", "26.0",
			"-height", "12.5",
			"-spin", "22.5",
			"-lit=true",
			"-seed", "99",
			"-o", out,
		}
	}

	var stdoutA, stderrA bytes.Buffer
	if code := Run(args(outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed (%d): %s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) ||
		!strings.Contains(stdoutA.String(), "style=paddle") ||
		!strings.Contains(stdoutA.String(), "spin=22.5") ||
		!strings.Contains(stdoutA.String(), "lit=true") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run(args(outB), nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed (%d): %s", code, stderrB.String())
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
		t.Fatalf("expected byte-for-byte identical GLB outputs, got len %d vs %d", len(rawA), len(rawB))
	}
}

func TestMeshSteamshipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "steamship"},
		{"gen", "mesh", "steamship", "extra.glb", "-o", outPath},
		{"gen", "mesh", "steamship", "-o", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "steamship", "-style", "galleon", "-o", outPath},
		{"gen", "mesh", "steamship", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "steamship", "-width", "50", "-o", outPath},
		{"gen", "mesh", "steamship", "-depth", "2.0", "-o", outPath},
		{"gen", "mesh", "steamship", "-depth", "100", "-o", outPath},
		{"gen", "mesh", "steamship", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "steamship", "-height", "50", "-o", outPath},
		{"gen", "mesh", "steamship", "-spin", "NaN", "-o", outPath},
		{"gen", "mesh", "steamship", "-spin", "Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
