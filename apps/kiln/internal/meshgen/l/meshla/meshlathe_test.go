package meshla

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

func TestMeshLatheAllPresetsAndValidity(t *testing.T) {
	presets := []string{"engine", "cnc", "vintage", "wood", "bench", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mlthBuild(mlthOptions{
				Preset:    preset,
				Scale:     1.0,
				Workpiece: true,
				Guard:     true,
				Color:     "industrial",
				Seed:      42,
			})
			if err != nil {
				t.Fatalf("mlthBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s drawable parts mismatch", preset)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %s invalid mesh counts: pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %s attribute length mismatch", preset, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %s non-finite position at %d: %v", preset, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || l < 0.9 || l > 1.1 {
						t.Fatalf("%s part %s non-unit normal at %d: len=%v", preset, part.Material.Name, i, l)
					}
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %s out-of-range index at %d: %d >= %d", preset, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		})
	}
}

func TestMeshLatheFlagsColorsAndScale(t *testing.T) {
	colors := []string{"industrial", "green", "blue", "rusted", "scifi"}
	for _, col := range colors {
		_, rep, err := mlthBuild(mlthOptions{
			Preset:    "engine",
			Scale:     1.0,
			Workpiece: true,
			Guard:     true,
			Color:     col,
			Seed:      7,
		})
		if err != nil {
			t.Fatalf("color %s failed: %v", col, err)
		}
		if rep.Color != col || rep.Vertices <= 0 {
			t.Fatalf("unexpected report for color %s: %+v", col, rep)
		}
	}

	_, repFull, err := mlthBuild(mlthOptions{Preset: "engine", Scale: 1.0, Workpiece: true, Guard: true, Color: "industrial", Seed: 1})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, repNoWork, err := mlthBuild(mlthOptions{Preset: "engine", Scale: 1.0, Workpiece: false, Guard: true, Color: "industrial", Seed: 1})
	if err != nil {
		t.Fatalf("no workpiece build: %v", err)
	}
	_, repNoGuard, err := mlthBuild(mlthOptions{Preset: "engine", Scale: 1.0, Workpiece: true, Guard: false, Color: "industrial", Seed: 1})
	if err != nil {
		t.Fatalf("no guard build: %v", err)
	}
	if repNoWork.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer triangles without workpiece: full=%d noWork=%d", repFull.Triangles, repNoWork.Triangles)
	}
	if repNoGuard.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer triangles without guard: full=%d noGuard=%d", repFull.Triangles, repNoGuard.Triangles)
	}

	_, repScaled, err := mlthBuild(mlthOptions{Preset: "engine", Scale: 2.0, Workpiece: true, Guard: true, Color: "industrial", Seed: 1})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repFull.BoundsMax[1]*2.0) > 1e-4 {
		t.Fatalf("scale=2.0 height mismatch: full=%v scaled=%v", repFull.BoundsMax[1], repScaled.BoundsMax[1])
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled build not grounded: minY=%v", repScaled.BoundsMin[1])
	}
}

func TestMeshLatheDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	run := func(out string, seed string) []byte {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "lathe",
			"-preset", "engine",
			"-color", "green",
			"-scale", "1.25",
			"-seed", seed,
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshlathe exit %d: stderr=%s", code, stderr.String())
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		return data
	}

	dataA := run(outA, "123")
	dataB := run(outB, "123")
	dataC := run(outC, "999")

	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("same seed produced different GLB bytes (%d vs %d)", len(dataA), len(dataB))
	}
	if bytes.Equal(dataA, dataC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshLatheCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCNC := filepath.Join(dir, "cnc.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "lathe",
		"-preset", "cnc",
		"-color", "industrial",
		"-scale", "1.0",
		"-workpiece=true",
		"-guard=true",
		"-seed", "7",
		"-json",
		"-out", outCNC,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlathe cnc exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mlthLatheResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCNC ||
		doc.Preset != "cnc" || doc.Color != "industrial" || !doc.Workpiece || !doc.Guard ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outCNC)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for wood preset.
	outWood := filepath.Join(dir, "wood.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "lathe",
		"-preset", "wood",
		"-color", "green",
		"-out", outWood,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlathe wood exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWood) || !strings.Contains(stdout.String(), "preset=wood") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLatheCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "lathe"},
		{"gen", "mesh", "lathe", "extra.glb", "-out", outPath},
		{"gen", "mesh", "lathe", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "lathe", "-color", "neon", "-out", outPath},
		{"gen", "mesh", "lathe", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "lathe", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
