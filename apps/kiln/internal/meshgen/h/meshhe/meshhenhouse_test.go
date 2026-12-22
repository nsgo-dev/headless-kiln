package meshhe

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

func TestMeshHenhousePresetsAndMeshValidity(t *testing.T) {
	presets := []string{
		mhnhPresetCoop,
		mhnhPresetRun,
		mhnhPresetRedBarn,
		mhnhPresetTractor,
		mhnhPresetMedieval,
		mhnhPresetModern,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mhnhBuild(mhnhOptions{
				Preset: preset,
				Scale:  1.0,
				Ramp:   true,
				Eggs:   true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mhnhBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			for axis := 0; axis < 3; axis++ {
				if rep.BoundsMax[axis] <= rep.BoundsMin[axis] {
					t.Fatalf("preset %s degenerate bounds on axis %d: min=%v max=%v", preset, axis, rep.BoundsMin, rep.BoundsMax)
				}
			}

			// Verify every part's mesh geometry is finite, well-indexed, and has unit normals.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s has invalid counts: pos=%d idx=%d", preset, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %s mismatched vertex attributes", preset, p.Material.Name)
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %s non-finite position at %d: %v", preset, p.Material.Name, i, v)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("preset %s part %s non-unit normal at %d: len=%v", preset, p.Material.Name, i, nl)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("preset %s part %s out-of-range index %d >= %d", preset, p.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshHenhouseFlagsAndFinishes(t *testing.T) {
	finishes := []string{
		mhnhFinishWood,
		mhnhFinishRedBarn,
		mhnhFinishCedar,
		mhnhFinishWeathered,
		mhnhFinishWhite,
	}
	for _, fin := range finishes {
		_, rep, err := mhnhBuild(mhnhOptions{
			Preset: mhnhPresetCoop,
			Finish: fin,
			Scale:  1.0,
			Ramp:   true,
			Eggs:   true,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
		if rep.Finish != fin {
			t.Fatalf("finish mismatch: got %q want %q", rep.Finish, fin)
		}
	}

	// Compare coop with and without -run, -ramp, -eggs, and -scale.
	_, baseRep, err := mhnhBuild(mhnhOptions{Preset: mhnhPresetCoop, Scale: 1.0, Run: false, Ramp: false, Eggs: false, Seed: 3})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	for _, mat := range baseRep.Materials {
		if mat == "henhouse_eggs" {
			t.Fatalf("expected no henhouse_eggs material when Eggs=false, got %v", baseRep.Materials)
		}
	}

	_, fullRep, err := mhnhBuild(mhnhOptions{Preset: mhnhPresetCoop, Scale: 1.0, Run: true, Ramp: true, Eggs: true, Seed: 3})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	if fullRep.Triangles <= baseRep.Triangles {
		t.Fatalf("expected more triangles with run+ramp+eggs: full=%d base=%d", fullRep.Triangles, baseRep.Triangles)
	}
	if fullRep.BoundsMax[0] <= baseRep.BoundsMax[0]+1.0 {
		t.Fatalf("expected attached run to extend +X bounds: full=%v base=%v", fullRep.BoundsMax, baseRep.BoundsMax)
	}

	_, scaledRep, err := mhnhBuild(mhnhOptions{Preset: mhnhPresetCoop, Scale: 2.0, Run: false, Ramp: false, Eggs: false, Seed: 3})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	baseH := baseRep.BoundsMax[1] - baseRep.BoundsMin[1]
	scaledH := scaledRep.BoundsMax[1] - scaledRep.BoundsMin[1]
	if math.Abs(scaledH-2.0*baseH) > 1e-3 {
		t.Fatalf("scale 2.0 height mismatch: got %.4f want %.4f", scaledH, 2.0*baseH)
	}
}

func TestMeshHenhouseDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mhnhOptions{
		Preset: mhnhPresetRedBarn,
		Finish: mhnhFinishRedBarn,
		Scale:  1.25,
		Run:    true,
		Ramp:   true,
		Eggs:   true,
		Seed:   42,
	}
	if _, err := mhnhWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhnhWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("non-deterministic GLB output for identical options and seed")
	}
}

func TestMeshHenhouseCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCoop := filepath.Join(dir, "coop.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "henhouse",
		"-preset", "coop",
		"-finish", "white",
		"-scale", "1.1",
		"-run=true",
		"-ramp=true",
		"-eggs=true",
		"-seed", "9",
		"-json",
		"-out", outCoop,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshhenhouse coop exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhnhResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCoop ||
		doc.Preset != "coop" || doc.Finish != "white" || !doc.Run || !doc.Ramp || !doc.Eggs ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("coop not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCoop)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("GLB materials=%d want %d", len(g.Materials), doc.Submeshes)
	}

	// Plain text run for modern preset.
	outModern := filepath.Join(dir, "modern.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "henhouse",
		"-preset", "modern",
		"-ramp=false",
		"-out", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshhenhouse modern exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outModern) || !strings.Contains(stdout.String(), "preset=modern") || !strings.Contains(stdout.String(), "ramp=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHenhouseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "henhouse"},
		{"gen", "mesh", "henhouse", "extra.glb", "-out", outPath},
		{"gen", "mesh", "henhouse", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "henhouse", "-finish", "neon", "-out", outPath},
		{"gen", "mesh", "henhouse", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "henhouse", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "henhouse", "-scale", "25", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
