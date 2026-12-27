package meshdo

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

func TestMeshKennelAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name      string
		minMats   int
		minHeight float64
	}{
		{name: "doghouse", minMats: 6, minHeight: 1.0},
		{name: "medieval", minMats: 6, minHeight: 1.8},
		{name: "military", minMats: 7, minHeight: 1.9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mknlCommand}, []string{
				"gen", "mesh", "doghouse",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh doghouse %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mknlResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || !doc.Bowls || doc.Seed != 42 {
				t.Fatalf("unexpected report fields for %s: %+v", tc.name, doc.mknlReport)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s: expected %d materials in GLB, got %d", tc.name, doc.Submeshes, len(g.Materials))
			}

			defW, defD, defH := mknlDefaultDims(tc.name)
			built, _, err := mknlBuildModel(mknlOptions{
				style:  tc.name,
				width:  defW,
				depth:  defD,
				height: defH,
				bowls:  true,
				seed:   42,
			})
			if err != nil {
				t.Fatalf("mknlBuildModel(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s attribute length mismatch: pos=%d norm=%d uv=%d",
							tc.name, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s non-triangle index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %s index out of range: %d >= %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %s vertex %d non-finite position", tc.name, p.Material.Name, i)
						}
						n := p.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s part %s vertex %d invalid normal length %v", tc.name, p.Material.Name, i, nl)
						}
						uv := p.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) {
							t.Fatalf("%s part %s vertex %d NaN UV", tc.name, p.Material.Name, i)
						}
					}
				}
			}
		})
	}
}

func TestMeshKennelFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLB output.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsBase := []string{"gen", "mesh", "doghouse", "-style", "medieval", "-width", "2.6", "-depth", "2.2", "-height", "2.3", "-bowl=true", "-seed", "77"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, argsBase...), "-o", out)
		if code := clikit.Run([]*clikit.Command{mknlCommand}, args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d: stderr=%s", code, stderr.String())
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
		t.Fatalf("gen mesh doghouse output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Different seed produces distinct deterministic geometry.
	outSeed := filepath.Join(dir, "det_seed2.glb")
	{
		var stdout, stderr bytes.Buffer
		args := []string{"gen", "mesh", "doghouse", "-style", "medieval", "-width", "2.6", "-depth", "2.2", "-height", "2.3", "-bowl=true", "-seed", "78", "-o", outSeed}
		if code := clikit.Run([]*clikit.Command{mknlCommand}, args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed variation run exit %d: stderr=%s", code, stderr.String())
		}
	}
	bytesSeed, err := os.ReadFile(outSeed)
	if err != nil {
		t.Fatalf("read seed2: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed) {
		t.Fatalf("expected different seed to change geometry output")
	}

	// Custom dimensions and -bowls=false vs -bowls=true.
	outNoBowls := filepath.Join(dir, "doghouse_nobowls.glb")
	outWithBowls := filepath.Join(dir, "doghouse_bowls.glb")
	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mknlCommand}, []string{
		"gen", "mesh", "doghouse",
		"-style", "doghouse",
		"-width", "1.6",
		"-depth", "2.0",
		"-height", "1.5",
		"-bowl=false",
		"-json",
		"-o", outNoBowls,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("nobowls exit %d: stderr=%s", code, stderr.String())
	}
	var docNoBowls mknlResult
	if err := json.Unmarshal(stdout.Bytes(), &docNoBowls); err != nil {
		t.Fatalf("unmarshal nobowls: %v", err)
	}
	if docNoBowls.Bowls || docNoBowls.Width != 1.6 || docNoBowls.Depth != 2.0 || docNoBowls.Height != 1.5 {
		t.Fatalf("unexpected nobowls doc: %+v", docNoBowls.mknlReport)
	}

	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mknlCommand}, []string{
		"gen", "mesh", "doghouse",
		"-style", "doghouse",
		"-width", "1.6",
		"-depth", "2.0",
		"-height", "1.5",
		"-bowl=true",
		"-o", outWithBowls,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("withbowls exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWithBowls) || !strings.Contains(stdout.String(), "style=doghouse") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	_, repWithBowls, err := mknlBuildModel(mknlOptions{
		style:  "doghouse",
		width:  1.6,
		depth:  2.0,
		height: 1.5,
		bowls:  true,
		seed:   1,
	})
	if err != nil {
		t.Fatalf("build with bowls: %v", err)
	}
	if repWithBowls.Triangles <= docNoBowls.Triangles {
		t.Fatalf("expected bowls=true (%d tris) to have more triangles than bowls=false (%d tris)", repWithBowls.Triangles, docNoBowls.Triangles)
	}
}

func TestMeshKennelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "doghouse"},
		{"gen", "mesh", "doghouse", "extra.glb", "-o", outPath},
		{"gen", "mesh", "doghouse", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "doghouse", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "doghouse", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "doghouse", "-width", "12.0", "-o", outPath},
		{"gen", "mesh", "doghouse", "-depth", "-1.0", "-o", outPath},
		{"gen", "mesh", "doghouse", "-height", "0.1", "-o", outPath},
		{"gen", "mesh", "doghouse", "-height", "9.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mknlCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
