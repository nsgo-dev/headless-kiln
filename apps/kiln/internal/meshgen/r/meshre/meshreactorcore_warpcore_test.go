package meshre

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

func TestMeshWarpCoreAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name          string
		defaultColor  string
		defaultFinish string
		minMaterials  int
	}{
		{"column", "cyan", "titanium", 7},
		{"singularity", "violet", "dark", 7},
		{"tokamak", "blue", "copper", 7},
		{"quantum", "cyan", "white", 7},
		{"industrial", "amber", "industrial", 7},
		{"critical", "crimson", "dark", 7},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mwrcCommand}, []string{
				"gen", "mesh", "reactorcore",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwrcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.name || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Color != tc.defaultColor || doc.Finish != tc.defaultFinish {
				t.Fatalf("preset %s defaults: got color=%q finish=%q, want color=%q finish=%q",
					tc.name, doc.Color, doc.Finish, tc.defaultColor, tc.defaultFinish)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("preset %s expected lit=true and hasEmissive=true, got lit=%v hasEmissive=%v",
					tc.name, doc.Lit, doc.HasEmissive)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-3 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s invalid vertical bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("preset %s expected >= %d materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}
		})
	}
}

func TestMeshWarpCoreMeshValidity(t *testing.T) {
	for _, preset := range []string{"column", "singularity", "tokamak", "quantum", "industrial", "critical"} {
		for _, lit := range []bool{true, false} {
			opts := mwrcResolveOptions(mwrcOptions{
				preset: preset,
				scale:  1.25,
				rings:  8,
				lit:    lit,
				seed:   7,
			})
			built, rep, err := mwrcBuildScene(opts)
			if err != nil {
				t.Fatalf("mwrcBuildScene(%s, lit=%v): %v", preset, lit, err)
			}
			if rep.vertices == 0 || rep.triangles == 0 {
				t.Fatalf("preset %s produced empty geometry", preset)
			}
			if rep.hasEmissive != lit {
				t.Fatalf("preset %s lit=%v: got hasEmissive=%v", preset, lit, rep.hasEmissive)
			}
			if math.Abs(rep.boundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s minY=%.6f, want 0", preset, rep.boundsMin[1])
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("preset %s part %d mismatched attribute lengths", preset, p.MeshID)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %d indices not multiple of 3: %d", preset, p.MeshID, len(m.Indices))
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %d non-finite position at %d: %v", preset, p.MeshID, i, v)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s part %d non-unit normal at %d: %v (len=%v)", preset, p.MeshID, i, n, l)
						}
					}
					nVerts := uint32(len(m.Positions))
					for _, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s part %d index %d out of range [0,%d)", preset, p.MeshID, idx, nVerts)
						}
					}
				}
			}
		}
	}
}

func TestMeshWarpCoreFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "core_a.glb")
	outB := filepath.Join(dir, "core_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mwrcCommand}, []string{
			"gen", "mesh", "reactorcore",
			"-style", "column",
			"-scale", "1.5",
			"-rings", "9",
			"-lit=true",
			"-color", "emerald",
			"-finish", "white",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed (%s): %d stderr=%s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=column") ||
			!strings.Contains(stdout.String(), "rings=9") ||
			!strings.Contains(stdout.String(), "color=emerald") ||
			!strings.Contains(stdout.String(), "finish=white") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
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
		t.Fatalf("deterministic output mismatch: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}

	// Verify -rings changes vertex count and -scale scales vertical height proportionally.
	_, repSmall, err := mwrcBuildScene(mwrcResolveOptions(mwrcOptions{preset: "tokamak", scale: 1.0, rings: 4, lit: true, seed: 1}))
	if err != nil {
		t.Fatalf("build small: %v", err)
	}
	_, repLarge, err := mwrcBuildScene(mwrcResolveOptions(mwrcOptions{preset: "tokamak", scale: 2.0, rings: 10, lit: true, seed: 1}))
	if err != nil {
		t.Fatalf("build large: %v", err)
	}
	if repLarge.vertices <= repSmall.vertices {
		t.Fatalf("expected more rings to increase vertex count: rings=4 (%d) vs rings=10 (%d)", repSmall.vertices, repLarge.vertices)
	}
	heightRatio := repLarge.boundsMax[1] / repSmall.boundsMax[1]
	if math.Abs(heightRatio-2.0) > 0.05 {
		t.Fatalf("expected scale=2.0 to double height, got ratio=%.3f (%.3f vs %.3f)", heightRatio, repLarge.boundsMax[1], repSmall.boundsMax[1])
	}

	// Verify -lit=false turns off emissive cleanly via CLI.
	outUnlit := filepath.Join(dir, "unlit.glb")
	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mwrcCommand}, []string{
		"gen", "mesh", "reactorcore",
		"-style", "critical",
		"-lit=false",
		"-color", "amber",
		"-finish", "copper",
		"-json",
		"-o", outUnlit,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("unlit run failed: %d stderr=%s", code, stderr.String())
	}
	var doc mwrcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal unlit json: %v", err)
	}
	if doc.Lit || doc.HasEmissive || doc.Color != "amber" || doc.Finish != "copper" {
		t.Fatalf("unexpected unlit doc: %+v", doc)
	}
}

func TestMeshWarpCoreCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "reactorcore"},
		{"gen", "mesh", "reactorcore", "extra.glb", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-scale", "-1.5", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-rings", "3", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-rings", "11", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-color", "magenta", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-finish", "wood", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mwrcCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
