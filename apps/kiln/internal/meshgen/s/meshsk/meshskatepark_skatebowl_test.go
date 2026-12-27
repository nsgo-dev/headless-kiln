package meshsk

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

func TestMeshSkateBowlStylesAndMeshValidity(t *testing.T) {
	styles := []string{
		msktbStyleHalfpipe,
		msktbStyleConcrete,
		msktbStyleFunbox,
	}

	dir := t.TempDir()
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := msktbOptions{
				Style:  style,
				Width:  msktbDefaultWidth,
				Depth:  msktbDefaultDepth,
				Height: msktbDefaultHeight,
				Board:  true,
				Seed:   7,
			}
			built, rep, err := msktbBuild(opts)
			if err != nil {
				t.Fatalf("msktbBuild(%s): %v", style, err)
			}
			if rep.Style != style || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 9 || !rep.Board {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			for axis := 0; axis < 3; axis++ {
				if rep.BoundsMax[axis] <= rep.BoundsMin[axis] {
					t.Fatalf("style %s degenerate bounds on axis %d: min=%v max=%v", style, axis, rep.BoundsMin, rep.BoundsMax)
				}
			}

			// Verify every part's mesh geometry has finite vertices/UVs, unit normals, and in-range indices.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid counts: pos=%d idx=%d", style, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s part %s mismatched vertex attributes", style, p.Material.Name)
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s non-finite position at %d: %v", style, p.Material.Name, i, v)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s non-finite uv at %d: %v", style, p.Material.Name, i, uv)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("style %s part %s non-unit normal at %d: len=%v", style, p.Material.Name, i, nl)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s part %s out-of-range index %d >= %d", style, p.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}

			// Verify CLI JSON execution and exported GLB load cleanly via gltf.Load.
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := clikit.Run([]*clikit.Command{msktbCommand}, []string{
				"gen", "mesh", "skatepark",
				"-style", style,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh skatepark %s exit %d: stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc msktbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json (%s): %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style ||
				doc.Vertices != rep.Vertices || doc.Triangles != rep.Triangles || doc.Submeshes != rep.Submeshes {
				t.Fatalf("unexpected json doc for %s: %+v", style, doc)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, want %d", style, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshSkateBowlBoardToggleAndCustomDimensions(t *testing.T) {
	styles := []string{msktbStyleHalfpipe, msktbStyleConcrete, msktbStyleFunbox}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			_, repWith, err := msktbBuild(msktbOptions{
				Style:  style,
				Width:  8.5,
				Depth:  14.0,
				Height: 3.2,
				Board:  true,
				Seed:   19,
			})
			if err != nil {
				t.Fatalf("build with board (%s): %v", style, err)
			}
			_, repNoBoard, err := msktbBuild(msktbOptions{
				Style:  style,
				Width:  8.5,
				Depth:  14.0,
				Height: 3.2,
				Board:  false,
				Seed:   19,
			})
			if err != nil {
				t.Fatalf("build without board (%s): %v", style, err)
			}

			if repWith.Vertices <= repNoBoard.Vertices || repWith.Triangles <= repNoBoard.Triangles {
				t.Fatalf("style %s: expected board=true to add geometry: with=(%d,%d) without=(%d,%d)",
					style, repWith.Vertices, repWith.Triangles, repNoBoard.Vertices, repNoBoard.Triangles)
			}
			if repWith.Submeshes <= repNoBoard.Submeshes {
				t.Fatalf("style %s: expected board=true to add skateboard materials: with=%d without=%d",
					style, repWith.Submeshes, repNoBoard.Submeshes)
			}
			if math.Abs(repNoBoard.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s without board not grounded at Y=0: boundsMin=%v", style, repNoBoard.BoundsMin)
			}

			spanX := repNoBoard.BoundsMax[0] - repNoBoard.BoundsMin[0]
			spanZ := repNoBoard.BoundsMax[2] - repNoBoard.BoundsMin[2]
			if spanX < 8.0 || spanZ < 13.5 {
				t.Fatalf("style %s custom dimensions not reflected in bounds: spanX=%.2f spanZ=%.2f", style, spanX, spanZ)
			}
		})
	}
}

func TestMeshSkateBowlDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "bowl_a.glb")
	outB := filepath.Join(dir, "bowl_b.glb")

	argsA := []string{
		"gen", "mesh", "skatepark",
		"-style", "concrete",
		"-width", "7.2",
		"-depth", "9.6",
		"-height", "2.8",
		"-board=true",
		"-seed", "42",
		"-json",
		"-o", outA,
	}
	argsB := []string{
		"gen", "mesh", "skatepark",
		"-style", "concrete",
		"-width", "7.2",
		"-depth", "9.6",
		"-height", "2.8",
		"-board=true",
		"-seed", "42",
		"-json",
		"-o", outB,
	}

	var stdoutA, stderrA, stdoutB, stderrB bytes.Buffer
	if code := clikit.Run([]*clikit.Command{msktbCommand}, argsA, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A exit %d: %s", code, stderrA.String())
	}
	if code := clikit.Run([]*clikit.Command{msktbCommand}, argsB, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B exit %d: %s", code, stderrB.String())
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
		t.Fatalf("expected byte-for-byte deterministic GLB output for identical flags and seed")
	}

	outPlain := filepath.Join(dir, "funbox_plain.glb")
	var stdoutP, stderrP bytes.Buffer
	if code := clikit.Run([]*clikit.Command{msktbCommand}, []string{
		"gen", "mesh", "skatepark",
		"-style", "funbox",
		"-board=false",
		"-o", outPlain,
	}, nil, &stdoutP, &stderrP); code != ExitOK {
		t.Fatalf("plain run exit %d: %s", code, stderrP.String())
	}
	if !strings.Contains(stdoutP.String(), outPlain) || !strings.Contains(stdoutP.String(), "style=funbox") || !strings.Contains(stdoutP.String(), "board=false") {
		t.Fatalf("unexpected plain output: %q", stdoutP.String())
	}
}

func TestMeshSkateBowlUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "skatepark"},
		{"gen", "mesh", "skatepark", "extra.glb", "-o", outPath},
		{"gen", "mesh", "skatepark", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "skatepark", "-width", "1.0", "-o", outPath},
		{"gen", "mesh", "skatepark", "-width", "30.0", "-o", outPath},
		{"gen", "mesh", "skatepark", "-depth", "2.0", "-o", outPath},
		{"gen", "mesh", "skatepark", "-depth", "40.0", "-o", outPath},
		{"gen", "mesh", "skatepark", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "skatepark", "-height", "8.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{msktbCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
