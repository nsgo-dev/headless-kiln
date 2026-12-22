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

func TestMeshLifeguardChairStylesAndValidity(t *testing.T) {
	styles := []string{"beach", "pool", "tower"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mlfgcBuild(mlfgcOptions{
				Style:    style,
				Umbrella: true,
				Gear:     true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mlfgcBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 6 {
				t.Fatalf("unexpected mesh stats for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("%s invalid Y bounds: min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("%s part %d mismatched attribute counts", style, p.MeshID)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid index count %d", style, p.MeshID, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("%s part %d index %d out of range %d", style, p.MeshID, idx, nPos)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %d vertex %d non-finite: %+v", style, p.MeshID, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %d normal %d not unit length: len=%v", style, p.MeshID, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %d uv %d non-finite: %+v", style, p.MeshID, i, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshLifeguardChairUmbrellaGearAndDimensions(t *testing.T) {
	for _, style := range []string{"beach", "pool", "tower"} {
		t.Run(style, func(t *testing.T) {
			_, repBase, err := mlfgcBuild(mlfgcOptions{Style: style, Umbrella: false, Gear: false, Seed: 7})
			if err != nil {
				t.Fatalf("base build: %v", err)
			}
			_, repUmbrella, err := mlfgcBuild(mlfgcOptions{Style: style, Umbrella: true, Gear: false, Seed: 7})
			if err != nil {
				t.Fatalf("umbrella build: %v", err)
			}
			_, repFull, err := mlfgcBuild(mlfgcOptions{Style: style, Umbrella: true, Gear: true, Seed: 7})
			if err != nil {
				t.Fatalf("full build: %v", err)
			}
			if repUmbrella.Triangles <= repBase.Triangles {
				t.Fatalf("%s: expected umbrella=true (%d tris) > umbrella=false (%d tris)", style, repUmbrella.Triangles, repBase.Triangles)
			}
			if repUmbrella.BoundsMax[1] <= repBase.BoundsMax[1] {
				t.Fatalf("%s: expected umbrella=true to increase height (%v vs %v)", style, repUmbrella.BoundsMax[1], repBase.BoundsMax[1])
			}
			if repFull.Triangles <= repUmbrella.Triangles {
				t.Fatalf("%s: expected gear=true (%d tris) > gear=false (%d tris)", style, repFull.Triangles, repUmbrella.Triangles)
			}
		})
	}

	_, repTall, err := mlfgcBuild(mlfgcOptions{Style: "beach", Width: 1.4, Depth: 1.6, Height: 2.6, Umbrella: false, Gear: false, Seed: 3})
	if err != nil {
		t.Fatalf("custom dimensions build: %v", err)
	}
	_, repShort, err := mlfgcBuild(mlfgcOptions{Style: "beach", Width: 0.9, Depth: 1.1, Height: 1.7, Umbrella: false, Gear: false, Seed: 3})
	if err != nil {
		t.Fatalf("short dimensions build: %v", err)
	}
	if repTall.BoundsMax[1] <= repShort.BoundsMax[1] {
		t.Fatalf("expected taller chair (%v) > shorter chair (%v)", repTall.BoundsMax[1], repShort.BoundsMax[1])
	}
}

func TestMeshLifeguardChairDeterminismAndCLI(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "beach_a.glb")
	outB := filepath.Join(dir, "beach_b.glb")

	var stdoutA, stderrA bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "lifeguardchair",
		"-style", "beach",
		"-width", "1.15",
		"-depth", "1.40",
		"-height", "2.10",
		"-umbrella=true",
		"-gear=true",
		"-seed", "99",
		"-json",
		"-o", outA,
	}, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A exit %d: stderr=%s stdout=%s", code, stderrA.String(), stdoutA.String())
	}

	var doc mlfgcResult
	if err := json.Unmarshal(stdoutA.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdoutA.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outA ||
		doc.Style != "beach" || !doc.Umbrella || !doc.Gear ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json report: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded model, boundsMin=%v", doc.BoundsMin)
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "lifeguardchair",
		"-style", "beach",
		"-width", "1.15",
		"-depth", "1.40",
		"-height", "2.10",
		"-umbrella=true",
		"-gear=true",
		"-seed", "99",
		"-o", outB,
	}, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B exit %d: stderr=%s", code, stderrB.String())
	}
	if !strings.Contains(stdoutB.String(), outB) || !strings.Contains(stdoutB.String(), "style=beach") {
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

	// Verify pool and tower styles also export valid GLBs via CLI.
	for _, style := range []string{"pool", "tower"} {
		outStyle := filepath.Join(dir, style+".glb")
		var outBuf, errBuf bytes.Buffer
		if code := Run([]string{"gen", "mesh", "lifeguardchair", "-style", style, "-o", outStyle}, nil, &outBuf, &errBuf); code != ExitOK {
			t.Fatalf("style %s exit %d: stderr=%s", style, code, errBuf.String())
		}
		raw, err := os.ReadFile(outStyle)
		if err != nil {
			t.Fatalf("read %s glb: %v", style, err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load(%s) failed: %v", style, err)
		}
	}
}

func TestMeshLifeguardChairCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "lifeguardchair"},
		{"gen", "mesh", "lifeguardchair", "extra.glb", "-o", outPath},
		{"gen", "mesh", "lifeguardchair", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "lifeguardchair", "-width", "0", "-o", outPath},
		{"gen", "mesh", "lifeguardchair", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "lifeguardchair", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "lifeguardchair", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "lifeguardchair", "-height", "0", "-o", outPath},
		{"gen", "mesh", "lifeguardchair", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
