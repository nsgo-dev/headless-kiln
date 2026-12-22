package meshse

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

func TestMeshSewingMachinePresetsAndValidity(t *testing.T) {
	presets := []string{"treadle", "vintage", "modern", "industrial", "tailor", "serger"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mswgBuild(mswgOptions{
				Preset: preset,
				Scale:  1.0,
				Cloth:  true,
				Spools: 4,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mswgBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("preset = %q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("unexpected mesh stats for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("%s invalid Y bounds: min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("%s part %d mismatched attribute counts", preset, p.MeshID)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid index count %d", preset, p.MeshID, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("%s part %d index %d out of range %d", preset, p.MeshID, idx, nPos)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %d vertex %d non-finite: %+v", preset, p.MeshID, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %d normal %d not unit length: len=%v", preset, p.MeshID, i, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshSewingMachineFinishesClothSpoolsAndScale(t *testing.T) {
	finishes := []string{"blackgold", "white", "mint", "industrial", "weathered"}
	for _, fin := range finishes {
		_, rep, err := mswgBuild(mswgOptions{
			Preset: "vintage",
			Finish: fin,
			Scale:  1.0,
			Cloth:  true,
			Spools: 2,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
		if rep.Finish != fin {
			t.Fatalf("got finish %q, want %q", rep.Finish, fin)
		}
	}

	_, repNoCloth, err := mswgBuild(mswgOptions{Preset: "treadle", Cloth: false, Spools: 2, Seed: 1})
	if err != nil {
		t.Fatalf("no-cloth build: %v", err)
	}
	_, repWithCloth, err := mswgBuild(mswgOptions{Preset: "treadle", Cloth: true, Spools: 2, Seed: 1})
	if err != nil {
		t.Fatalf("with-cloth build: %v", err)
	}
	if repWithCloth.Triangles <= repNoCloth.Triangles {
		t.Fatalf("expected cloth=true (%d tris) > cloth=false (%d tris)", repWithCloth.Triangles, repNoCloth.Triangles)
	}

	_, repOneSpool, err := mswgBuild(mswgOptions{Preset: "serger", Cloth: false, Spools: 1, Seed: 1})
	if err != nil {
		t.Fatalf("1-spool build: %v", err)
	}
	_, repSixSpools, err := mswgBuild(mswgOptions{Preset: "serger", Cloth: false, Spools: 6, Seed: 1})
	if err != nil {
		t.Fatalf("6-spool build: %v", err)
	}
	if repSixSpools.Triangles <= repOneSpool.Triangles {
		t.Fatalf("expected spools=6 (%d tris) > spools=1 (%d tris)", repSixSpools.Triangles, repOneSpool.Triangles)
	}

	_, repS1, err := mswgBuild(mswgOptions{Preset: "modern", Scale: 1.0, Cloth: true, Spools: 2, Seed: 3})
	if err != nil {
		t.Fatalf("scale 1 build: %v", err)
	}
	_, repS2, err := mswgBuild(mswgOptions{Preset: "modern", Scale: 2.0, Cloth: true, Spools: 2, Seed: 3})
	if err != nil {
		t.Fatalf("scale 2 build: %v", err)
	}
	if math.Abs(repS2.BoundsMax[1]-repS1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height: s1=%v s2=%v", repS1.BoundsMax[1], repS2.BoundsMax[1])
	}
}

func TestMeshSewingMachineDeterminismAndCLI(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "treadle_a.glb")
	outB := filepath.Join(dir, "treadle_b.glb")

	var stdoutA, stderrA bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sewingmachine",
		"-preset", "treadle",
		"-finish", "blackgold",
		"-scale", "1.1",
		"-cloth=true",
		"-spools", "3",
		"-seed", "99",
		"-json",
		"-out", outA,
	}, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A exit %d: stderr=%s stdout=%s", code, stderrA.String(), stdoutA.String())
	}

	var doc mswgSewResult
	if err := json.Unmarshal(stdoutA.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdoutA.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outA ||
		doc.Preset != "treadle" || doc.Finish != "blackgold" || !doc.Cloth ||
		doc.Spools != 3 || doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json report: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded model, boundsMin=%v", doc.BoundsMin)
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sewingmachine",
		"-preset", "treadle",
		"-finish", "blackgold",
		"-scale", "1.1",
		"-cloth=true",
		"-spools", "3",
		"-seed", "99",
		"-out", outB,
	}, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B exit %d: stderr=%s", code, stderrB.String())
	}
	if !strings.Contains(stdoutB.String(), outB) || !strings.Contains(stdoutB.String(), "preset=treadle") {
		t.Fatalf("unexpected plain stdout: %q", stdoutB.String())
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
		t.Fatalf("expected deterministic GLB output, byte lengths %d vs %d", len(bytesA), len(bytesB))
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 7 {
		t.Fatalf("expected >= 7 materials in GLB, got %d", len(g.Materials))
	}
}

func TestMeshSewingMachineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sewingmachine"},
		{"gen", "mesh", "sewingmachine", "extra.glb", "-out", outPath},
		{"gen", "mesh", "sewingmachine", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "sewingmachine", "-finish", "chrome", "-out", outPath},
		{"gen", "mesh", "sewingmachine", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "sewingmachine", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "sewingmachine", "-spools", "0", "-out", outPath},
		{"gen", "mesh", "sewingmachine", "-spools", "7", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
