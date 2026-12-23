package meshpu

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

func TestMeshPumpAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"gas", "pumpjack", "centrifugal", "handpump", "dewatering", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mpmpBuild(mpmpOptions{
				Preset: preset,
				Scale:  1.0,
				Hose:   true,
				Gauges: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mpmpBuild(%s) failed: %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s produced empty geometry: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("preset %s expected at least 5 material slots, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s unexpectedly flat: boundsMax=%v", preset, rep.BoundsMax)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("unexpected drawables/parts count for %s", preset)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("preset %s part %q attribute length mismatch", preset, part.Material.Name)
				}
				if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %q invalid index count %d", preset, part.Material.Name, len(m.Indices))
				}
				nVerts := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("preset %s part %q index %d out of range [0,%d)", preset, part.Material.Name, idx, nVerts)
					}
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("preset %s part %q vertex %d has non-finite position %+v", preset, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("preset %s part %q normal %d not unit length: len=%v (%+v)", preset, part.Material.Name, i, l, n)
					}
				}
			}
		})
	}
}

func TestMeshPumpFlagsAndDeterminism(t *testing.T) {
	// Determinism: two runs with identical options produce byte-identical GLBs.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mpmpOptions{
		Preset: "gas",
		Scale:  1.25,
		Hose:   true,
		Gauges: true,
		Color:  "red",
		Seed:   99,
	}
	if _, err := mpmpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mpmpWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Toggling -hose and -gauges reduces triangle count.
	_, repFull, err := mpmpBuild(mpmpOptions{Preset: "centrifugal", Scale: 1.0, Hose: true, Gauges: true, Seed: 7})
	if err != nil {
		t.Fatalf("build full: %v", err)
	}
	_, repNoHose, err := mpmpBuild(mpmpOptions{Preset: "centrifugal", Scale: 1.0, Hose: false, Gauges: true, Seed: 7})
	if err != nil {
		t.Fatalf("build no-hose: %v", err)
	}
	_, repNoGauges, err := mpmpBuild(mpmpOptions{Preset: "centrifugal", Scale: 1.0, Hose: true, Gauges: false, Seed: 7})
	if err != nil {
		t.Fatalf("build no-gauges: %v", err)
	}
	if repNoHose.Triangles >= repFull.Triangles {
		t.Fatalf("expected -hose=false to reduce triangles: full=%d noHose=%d", repFull.Triangles, repNoHose.Triangles)
	}
	if repNoGauges.Triangles >= repFull.Triangles {
		t.Fatalf("expected -gauges=false to reduce triangles: full=%d noGauges=%d", repFull.Triangles, repNoGauges.Triangles)
	}

	// Scale doubles bounding height.
	_, repS1, err := mpmpBuild(mpmpOptions{Preset: "handpump", Scale: 1.0, Hose: true, Gauges: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, repS2, err := mpmpBuild(mpmpOptions{Preset: "handpump", Scale: 2.0, Hose: true, Gauges: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(repS2.BoundsMax[1]-repS1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scale height: s1=%v s2=%v", repS1.BoundsMax[1], repS2.BoundsMax[1])
	}

	// All color schemes work cleanly.
	for _, col := range []string{"red", "yellow", "blue", "rusted", "green", "scifi"} {
		_, repCol, err := mpmpBuild(mpmpOptions{Preset: "dewatering", Scale: 1.0, Hose: true, Gauges: true, Color: col, Seed: 3})
		if err != nil {
			t.Fatalf("color %s failed: %v", col, err)
		}
		if repCol.Color != col {
			t.Fatalf("got color %q, want %q", repCol.Color, col)
		}
	}
}

func TestMeshPumpCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGas := filepath.Join(dir, "gas_pump.glb")

	// JSON run with explicit flags.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pump",
		"-preset", "gas",
		"-scale", "1.1",
		"-hose=true",
		"-gauges=true",
		"-color", "red",
		"-seed", "11",
		"-json",
		"-o", outGas,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pump gas exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpmpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGas ||
		doc.Preset != "gas" || doc.Color != "red" || !doc.Hose || !doc.Gauges ||
		doc.Seed != 11 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outGas)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// -preset pumpjack forwards to the classic pumpjack of gen mesh oilpumpjack and rejects the pump's own flags.
	outJack := filepath.Join(dir, "pumpjack.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pump",
		"-preset", "pumpjack",
		"-seed", "3",
		"-o", outJack,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pump pumpjack exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outJack) || !strings.Contains(stdout.String(), "style=classic") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "pump", "-preset", "pumpjack", "-hose=false", "-o", outJack}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("gen mesh pump -preset pumpjack -hose=false exit %d, want ExitUsage; stderr=%s", code, stderr.String())
	}
}

func TestMeshPumpCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pump"},
		{"gen", "mesh", "pump", "extra.glb", "-o", outPath},
		{"gen", "mesh", "pump", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "pump", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "pump", "-scale", "-1", "-o", outPath},
		{"gen", "mesh", "pump", "-scale", "100", "-o", outPath},
		{"gen", "mesh", "pump", "-color", "purple", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
