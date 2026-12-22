package meshsc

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

func TestMeshScoreboardAllPresetsAndThemes(t *testing.T) {
	presets := []string{"stadium", "jumbotron", "baseball", "gym", "esports", "tabletop"}
	themes := []string{"classic", "modern", "retro", "esports"}

	dir := t.TempDir()
	for i, preset := range presets {
		theme := themes[i%len(themes)]
		outPath := filepath.Join(dir, preset+".glb")

		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "scoreboard",
			"-preset", preset,
			"-theme", theme,
			"-home", "88",
			"-away", "42",
			"-truss",
			"-seed", "7",
			"-json",
			"-out", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("preset=%s exit=%d stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
		}

		var doc mscbResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("preset=%s unmarshal json: %v\n%s", preset, err, stdout.String())
		}
		if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
			doc.Preset != preset || doc.Theme != theme ||
			doc.Home != 88 || doc.Away != 42 || !doc.Truss {
			t.Fatalf("preset=%s unexpected doc: %+v", preset, doc)
		}
		if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 6 {
			t.Fatalf("preset=%s expected 6 non-empty submeshes, got verts=%d tris=%d submeshes=%d",
				preset, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		if math.Abs(doc.BoundsMin[1]) > 1e-4 {
			t.Fatalf("preset=%s expected grounded on y=0, got boundsMin=%v", preset, doc.BoundsMin)
		}
		if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
			t.Fatalf("preset=%s invalid bounds min=%v max=%v", preset, doc.BoundsMin, doc.BoundsMax)
		}

		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("preset=%s read glb: %v", preset, err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("preset=%s gltf.Load: %v", preset, err)
		}
		if len(g.Materials) != 6 {
			t.Fatalf("preset=%s expected 6 materials in GLB, got %d", preset, len(g.Materials))
		}
	}
}

func TestMeshScoreboardMeshValidity(t *testing.T) {
	for _, preset := range []string{"stadium", "jumbotron", "baseball", "gym", "esports", "tabletop"} {
		for _, truss := range []bool{true, false} {
			built, rep, err := mscbBuildScene(mscbOptions{
				Preset: preset,
				Home:   0,
				Away:   99,
				Truss:  truss,
				Theme:  "classic",
				Seed:   13,
			})
			if err != nil {
				t.Fatalf("preset=%s truss=%t build error: %v", preset, truss, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset=%s truss=%t empty mesh", preset, truss)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset=%s truss=%t not grounded: boundsMin=%v", preset, truss, rep.BoundsMin)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset=%s part %s attribute length mismatch", preset, p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset=%s part %s indices not multiple of 3", preset, p.Material.Name)
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset=%s part %s non-finite position %v", preset, p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset=%s part %s non-unit normal %v (len=%v)", preset, p.Material.Name, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset=%s part %s index %d out of range [0,%d)", preset, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		}
	}
}

func TestMeshScoreboardDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outNoTruss := filepath.Join(dir, "notruss.glb")

	argsA := []string{
		"gen", "mesh", "scoreboard", "-preset", "stadium", "-width", "12.5", "-board-height", "5.5",
		"-home", "35", "-away", "28", "-truss=true", "-theme", "modern", "-seed", "99", "-out", outA,
	}
	argsB := []string{
		"gen", "mesh", "scoreboard", "-preset", "stadium", "-width", "12.5", "-board-height", "5.5",
		"-home", "35", "-away", "28", "-truss=true", "-theme", "modern", "-seed", "99", "-out", outB,
	}

	var stdoutA, stderrA, stdoutB, stderrB bytes.Buffer
	if code := Run(argsA, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: code=%d stderr=%s", code, stderrA.String())
	}
	if code := Run(argsB, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed: code=%d stderr=%s", code, stderrB.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "score=35-28") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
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
		t.Fatalf("non-deterministic GLB output for identical options (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Verify -truss=false produces fewer triangles than -truss=true.
	var stdoutNT, stderrNT bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "scoreboard", "-preset", "stadium", "-width", "12.5", "-board-height", "5.5",
		"-home", "35", "-away", "28", "-truss=false", "-theme", "modern", "-seed", "99", "-json", "-out", outNoTruss,
	}, nil, &stdoutNT, &stderrNT); code != ExitOK {
		t.Fatalf("run no-truss failed: code=%d stderr=%s", code, stderrNT.String())
	}
	var docNT mscbResult
	if err := json.Unmarshal(stdoutNT.Bytes(), &docNT); err != nil {
		t.Fatalf("unmarshal no-truss: %v", err)
	}
	_, repT, err := mscbBuildScene(mscbOptions{
		Preset: "stadium", Width: 12.5, BoardHeight: 5.5, Home: 35, Away: 28, Truss: true, Theme: "modern", Seed: 99,
	})
	if err != nil {
		t.Fatalf("build truss: %v", err)
	}
	if docNT.Triangles >= repT.Triangles {
		t.Fatalf("expected -truss=false tris (%d) < -truss=true tris (%d)", docNT.Triangles, repT.Triangles)
	}
	if docNT.Width != 12.5 || docNT.BoardHeight != 5.5 || docNT.Truss {
		t.Fatalf("unexpected custom dim/truss report: %+v", docNT)
	}
}

func TestMeshScoreboardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "scoreboard"},
		{"gen", "mesh", "scoreboard", "extra.glb", "-out", outPath},
		{"gen", "mesh", "scoreboard", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "scoreboard", "-theme", "neon", "-out", outPath},
		{"gen", "mesh", "scoreboard", "-width", "-2", "-out", outPath},
		{"gen", "mesh", "scoreboard", "-board-height", "-1", "-out", outPath},
		{"gen", "mesh", "scoreboard", "-home", "-1", "-out", outPath},
		{"gen", "mesh", "scoreboard", "-home", "100", "-out", outPath},
		{"gen", "mesh", "scoreboard", "-away", "-5", "-out", outPath},
		{"gen", "mesh", "scoreboard", "-away", "120", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
