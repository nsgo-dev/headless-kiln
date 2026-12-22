package meshto

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshToriiPresetsAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name         string
		wantCount    int
		wantRope     bool
		wantLanterns bool
		wantFinish   string
		minSubmeshes int
	}{
		{"myojin", 1, true, false, "vermilion", 5},
		{"shinmei", 1, false, false, "cedar", 2},
		{"ryobu", 1, true, false, "vermilion", 5},
		{"stone", 1, true, true, "stone", 6},
		{"corridor", 5, true, false, "vermilion", 6},
		{"ruined", 1, true, false, "mossy", 6},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "torii",
				"-preset", tc.name,
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshtorii %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtorResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Count != tc.wantCount || doc.Rope != tc.wantRope ||
				doc.Lanterns != tc.wantLanterns || doc.Finish != tc.wantFinish {
				t.Fatalf("preset %s defaults mismatch: got %+v", tc.name, doc.mtorReport)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("preset %s geometry counts too low: %+v", tc.name, doc.mtorReport)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 2.5 {
				t.Fatalf("preset %s unexpected low height: %v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s materials=%d, want submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh validity directly via mtorBuild.
			built, _, err := mtorBuild(mtorOptions{
				preset:   doc.Preset,
				finish:   doc.Finish,
				scale:    doc.Scale,
				count:    doc.Count,
				rope:     doc.Rope,
				lanterns: doc.Lanterns,
				seed:     doc.Seed,
			})
			if err != nil {
				t.Fatalf("mtorBuild(%s): %v", tc.name, err)
			}
			for _, p := range built.Drawables[0].Parts {
				if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("preset %s invalid part %s", tc.name, p.Material.Name)
				}
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("preset %s attribute length mismatch in %s", tc.name, p.Material.Name)
				}
				vCount := uint32(len(p.Mesh.Positions))
				for _, idx := range p.Mesh.Indices {
					if idx >= vCount {
						t.Fatalf("preset %s index %d out of range %d", tc.name, idx, vCount)
					}
				}
				for i, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("preset %s non-finite position at %d", tc.name, i)
					}
					n := p.Mesh.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("preset %s non-unit normal len=%v at %d", tc.name, nLen, i)
					}
				}
			}
		})
	}
}

func TestMeshToriiFlagsAndFinishes(t *testing.T) {
	dir := t.TempDir()

	// Scale, count, rope, lanterns, and all finishes.
	for _, finish := range []string{"vermilion", "cedar", "stone", "mossy", "dark"} {
		outPath := filepath.Join(dir, "finish_"+finish+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "torii",
			"-preset", "myojin",
			"-finish", finish,
			"-scale", "1.5",
			"-count", "2",
			"-rope=false",
			"-lanterns=true",
			"-seed", "42",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s exit %d: %s", finish, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "finish="+finish) || !strings.Contains(stdout.String(), "count=2") {
			t.Fatalf("unexpected plain stdout for %s: %q", finish, stdout.String())
		}
	}

	// Verify -scale doubles the bounding box height.
	_, rep1, err := mtorBuild(mtorOptions{preset: "myojin", finish: "vermilion", scale: 1.0, count: 1, rope: true, seed: 1})
	if err != nil {
		t.Fatalf("scale 1 build: %v", err)
	}
	_, rep2, err := mtorBuild(mtorOptions{preset: "myojin", finish: "vermilion", scale: 2.0, count: 1, rope: true, seed: 1})
	if err != nil {
		t.Fatalf("scale 2 build: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale 2 height %v != 2 * %v", rep2.BoundsMax[1], rep1.BoundsMax[1])
	}

	// Verify -rope=false removes rope and shide submeshes.
	_, repNoRope, err := mtorBuild(mtorOptions{preset: "myojin", finish: "vermilion", scale: 1.0, count: 1, rope: false, seed: 1})
	if err != nil {
		t.Fatalf("no-rope build: %v", err)
	}
	if repNoRope.Submeshes >= rep1.Submeshes || repNoRope.Triangles >= rep1.Triangles {
		t.Fatalf("expected fewer submeshes/tris without rope: with=%+v without=%+v", rep1, repNoRope)
	}

	// Verify -lanterns adds stone lantern + emissive glow submesh.
	_, repLanterns, err := mtorBuild(mtorOptions{preset: "myojin", finish: "vermilion", scale: 1.0, count: 1, rope: true, lanterns: true, seed: 1})
	if err != nil {
		t.Fatalf("lanterns build: %v", err)
	}
	if repLanterns.Submeshes <= rep1.Submeshes || repLanterns.Triangles <= rep1.Triangles {
		t.Fatalf("expected more submeshes/tris with lanterns: base=%+v lanterns=%+v", rep1, repLanterns)
	}
}

func TestMeshToriiDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "torii", "-preset", "ruined", "-lanterns", "-seed", "99", "-out", outA}
	argsB := []string{"gen", "mesh", "torii", "-preset", "ruined", "-lanterns", "-seed", "99", "-out", outB}

	var out1, err1, out2, err2 bytes.Buffer
	if code := Run(argsA, nil, &out1, &err1); code != ExitOK {
		t.Fatalf("run A failed (%d): %s", code, err1.String())
	}
	if code := Run(argsB, nil, &out2, &err2); code != ExitOK {
		t.Fatalf("run B failed (%d): %s", code, err2.String())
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
		t.Fatalf("expected byte-identical deterministic GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}
}

func TestMeshToriiCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "torii"},
		{"gen", "mesh", "torii", "extra.glb", "-out", outPath},
		{"gen", "mesh", "torii", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "torii", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "torii", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "torii", "-scale", "-2", "-out", outPath},
		{"gen", "mesh", "torii", "-count", "0", "-out", outPath},
		{"gen", "mesh", "torii", "-count", "7", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "torii", "-preset", "bad", "-json", "-out", outPath}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("json usage error exit=%d, want %d", code, ExitUsage)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "gen" || errDoc.Error == "" {
		t.Fatalf("unexpected error json doc: %+v", errDoc)
	}
}
