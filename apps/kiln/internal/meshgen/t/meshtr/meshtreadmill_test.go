package meshtr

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

func TestMeshTreadmillAllPresetsJSON(t *testing.T) {
	presets := []string{"commercial", "curved", "folding", "vr", "rower", "elliptical"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "treadmill",
				"-out", outPath,
				"-preset", preset,
				"-scale", "1.0",
				"-incline", "5.0",
				"-console=true",
				"-bottle=true",
				"-finish", "charcoal",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshtreadmill %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mtrdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != preset || doc.Finish != "charcoal" || !doc.Console || !doc.Bottle || doc.Seed != 42 {
				t.Fatalf("unexpected options echo: %+v", doc)
			}
			if doc.Materials != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh counts: mats=%d verts=%d tris=%d", doc.Materials, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("expected positive height > 0.5m, got %v", doc.BoundsMax[1])
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != 6 {
				t.Fatalf("decoded materials = %d, want 6", len(parsed.Materials))
			}
		})
	}
}

func TestMeshTreadmillMeshValidity(t *testing.T) {
	presets := []string{"commercial", "curved", "folding", "vr", "rower", "elliptical"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mtrdBuildScene(mtrdOptions{
				preset:  preset,
				scale:   1.0,
				incline: 8.0,
				console: true,
				bottle:  true,
				finish:  "cyber",
				seed:    7,
			})
			if err != nil {
				t.Fatalf("mtrdBuildScene(%s): %v", preset, err)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s", preset)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid part mesh %q: verts=%d indices=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch in %q", p.Material.Name)
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite vertex %d in %q: %+v", i, p.Material.Name, v)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("non-unit normal %d in %q: len=%v", i, p.Material.Name, l)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("index %d out of range (%d >= %d) in %q", i, idx, nVerts, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshTreadmillFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "treadmill",
			"-out", out,
			"-preset", "commercial",
			"-incline", "6",
			"-bottle=true",
			"-finish", "red",
			"-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=commercial") || !strings.Contains(stdout.String(), "finish=red") {
			t.Fatalf("unexpected text output: %q", stdout.String())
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
		t.Fatalf("determinism failed: %d bytes vs %d bytes", len(bytesA), len(bytesB))
	}

	// Scale check: scale=2 doubles dimensions.
	_, rep1, err := mtrdBuildScene(mtrdOptions{preset: "folding", scale: 1.0, incline: 0, console: true, bottle: false, finish: "silver", seed: 1})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := mtrdBuildScene(mtrdOptions{preset: "folding", scale: 2.0, incline: 0, console: true, bottle: false, finish: "silver", seed: 1})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	h1 := rep1.BoundsMax[1] - rep1.BoundsMin[1]
	h2 := rep2.BoundsMax[1] - rep2.BoundsMin[1]
	if math.Abs(h2-2.0*h1) > 1e-3 {
		t.Fatalf("scale=2 height = %v, want 2*%v", h2, h1)
	}

	// Console toggle: disabling console removes screen material and lowers vertex count.
	_, repNoConsole, err := mtrdBuildScene(mtrdOptions{preset: "commercial", scale: 1.0, incline: 0, console: false, bottle: false, finish: "charcoal", seed: 1})
	if err != nil {
		t.Fatalf("no console: %v", err)
	}
	_, repWithConsole, err := mtrdBuildScene(mtrdOptions{preset: "commercial", scale: 1.0, incline: 0, console: true, bottle: false, finish: "charcoal", seed: 1})
	if err != nil {
		t.Fatalf("with console: %v", err)
	}
	if repNoConsole.Materials != 5 || repWithConsole.Materials != 6 {
		t.Fatalf("materials noConsole=%d withConsole=%d, want 5 and 6", repNoConsole.Materials, repWithConsole.Materials)
	}
	if repNoConsole.Vertices >= repWithConsole.Vertices {
		t.Fatalf("expected fewer verts without console: %d >= %d", repNoConsole.Vertices, repWithConsole.Vertices)
	}

	// Bottle toggle: enabling bottle adds geometry.
	_, repWithBottle, err := mtrdBuildScene(mtrdOptions{preset: "commercial", scale: 1.0, incline: 0, console: true, bottle: true, finish: "charcoal", seed: 1})
	if err != nil {
		t.Fatalf("with bottle: %v", err)
	}
	if repWithBottle.Vertices <= repWithConsole.Vertices {
		t.Fatalf("expected more verts with bottle: %d <= %d", repWithBottle.Vertices, repWithConsole.Vertices)
	}

	// Finishes: verify all 4 finishes build cleanly and differ in base color.
	finishes := []string{"charcoal", "silver", "red", "cyber"}
	seenColors := make(map[[3]float32]string)
	for _, fin := range finishes {
		built, _, err := mtrdBuildScene(mtrdOptions{preset: "vr", scale: 1.0, incline: 0, console: true, bottle: false, finish: fin, seed: 1})
		if err != nil {
			t.Fatalf("finish %s: %v", fin, err)
		}
		bc := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]float32{bc.X, bc.Y, bc.Z}
		if prev, ok := seenColors[key]; ok {
			t.Fatalf("finish %s shares identical frame color with %s", fin, prev)
		}
		seenColors[key] = fin
	}
}

func TestMeshTreadmillUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "treadmill"},
		{"gen", "mesh", "treadmill", "extra.glb", "-out", outPath},
		{"gen", "mesh", "treadmill", "-out", outPath, "-preset", "unknown"},
		{"gen", "mesh", "treadmill", "-out", outPath, "-finish", "gold"},
		{"gen", "mesh", "treadmill", "-out", outPath, "-scale", "0"},
		{"gen", "mesh", "treadmill", "-out", outPath, "-scale", "-1"},
		{"gen", "mesh", "treadmill", "-out", outPath, "-incline", "-0.5"},
		{"gen", "mesh", "treadmill", "-out", outPath, "-incline", "16"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
