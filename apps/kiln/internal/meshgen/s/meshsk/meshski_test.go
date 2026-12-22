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
)

func TestMeshSkiAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"alpine", "vintage", "chairlift", "rack", "slalom", "jumpramp"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mskiOptions{
				Preset: preset,
				Scale:  1.0,
				Poles:  true,
				Pairs:  3,
				Seats:  4,
				Theme:  "alpine",
				Seed:   42,
			}
			built, rep, err := mskiBuild(opts)
			if err != nil {
				t.Fatalf("mskiBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s: empty geometry: %+v", preset, rep)
			}
			if rep.Submeshes < 3 || len(rep.Materials) != rep.Submeshes {
				t.Fatalf("preset %s: expected >= 3 material slots, got submeshes=%d mats=%v", preset, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded minY=0, got %v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("preset %s: invalid vertical bounds min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			// Verify mesh validity: finite coordinates, unit normals, in-bounds indices.
			if len(built.Drawables) != 1 {
				t.Fatalf("preset %s: expected 1 drawable, got %d", preset, len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %s: invalid counts pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("preset %s part %s: mismatched attribute lengths", preset, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("preset %s part %s vert %d: non-finite position %v", preset, part.Material.Name, i, p)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("preset %s part %s vert %d: non-unit normal len=%f", preset, part.Material.Name, i, nLen)
					}
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("preset %s part %s index %d out of bounds (%d >= %d)", preset, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		})
	}
}

func TestMeshSkiDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsBase := []string{"gen", "mesh", "ski", "-preset", "rack", "-pairs", "4", "-theme", "racing", "-seed", "99", "-scale", "1.25"}

	var stdout, stderr bytes.Buffer
	if code := Run(append(append([]string{}, argsBase...), "-out", outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A exit %d: %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(append(append([]string{}, argsBase...), "-out", outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B exit %d: %s", code, stderr.String())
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

	// Verify -poles=false reduces triangle count on alpine, rack, slalom, jumpramp.
	for _, preset := range []string{"alpine", "vintage", "rack", "slalom", "jumpramp"} {
		_, repWith, err := mskiBuild(mskiOptions{Preset: preset, Scale: 1, Poles: true, Pairs: 3, Seats: 4, Theme: "alpine", Seed: 1})
		if err != nil {
			t.Fatalf("%s with poles: %v", preset, err)
		}
		_, repWithout, err := mskiBuild(mskiOptions{Preset: preset, Scale: 1, Poles: false, Pairs: 3, Seats: 4, Theme: "alpine", Seed: 1})
		if err != nil {
			t.Fatalf("%s without poles: %v", preset, err)
		}
		if repWithout.Triangles >= repWith.Triangles {
			t.Fatalf("%s: expected fewer triangles without poles (%d >= %d)", preset, repWithout.Triangles, repWith.Triangles)
		}
	}

	// Verify -pairs scales rack geometry width and triangle count.
	_, rack1, err := mskiBuild(mskiOptions{Preset: "rack", Scale: 1, Poles: true, Pairs: 1, Seats: 4, Theme: "alpine", Seed: 1})
	if err != nil {
		t.Fatalf("rack 1 pair: %v", err)
	}
	_, rack5, err := mskiBuild(mskiOptions{Preset: "rack", Scale: 1, Poles: true, Pairs: 5, Seats: 4, Theme: "alpine", Seed: 1})
	if err != nil {
		t.Fatalf("rack 5 pairs: %v", err)
	}
	if rack5.Triangles <= rack1.Triangles || (rack5.BoundsMax[0]-rack5.BoundsMin[0]) <= (rack1.BoundsMax[0]-rack1.BoundsMin[0]) {
		t.Fatalf("expected 5-pair rack wider & denser than 1-pair rack")
	}

	// Verify -seats scales chairlift width and triangle count.
	_, chair2, err := mskiBuild(mskiOptions{Preset: "chairlift", Scale: 1, Poles: true, Pairs: 3, Seats: 2, Theme: "neon", Seed: 1})
	if err != nil {
		t.Fatalf("chairlift 2 seats: %v", err)
	}
	_, chair4, err := mskiBuild(mskiOptions{Preset: "chairlift", Scale: 1, Poles: true, Pairs: 3, Seats: 4, Theme: "neon", Seed: 1})
	if err != nil {
		t.Fatalf("chairlift 4 seats: %v", err)
	}
	if chair4.Triangles <= chair2.Triangles || (chair4.BoundsMax[0]-chair4.BoundsMin[0]) <= (chair2.BoundsMax[0]-chair2.BoundsMin[0]) {
		t.Fatalf("expected 4-seat chairlift wider & denser than 2-seat chairlift")
	}

	// Verify -scale scales bounds linearly.
	_, s1, err := mskiBuild(mskiOptions{Preset: "alpine", Scale: 1.0, Poles: true, Pairs: 3, Seats: 4, Theme: "alpine", Seed: 1})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, s2, err := mskiBuild(mskiOptions{Preset: "alpine", Scale: 2.5, Poles: true, Pairs: 3, Seats: 4, Theme: "alpine", Seed: 1})
	if err != nil {
		t.Fatalf("scale 2.5: %v", err)
	}
	ratio := s2.BoundsMax[1] / s1.BoundsMax[1]
	if math.Abs(ratio-2.5) > 1e-3 {
		t.Fatalf("expected height ratio 2.5, got %f", ratio)
	}
}

func TestMeshSkiCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlpine := filepath.Join(dir, "alpine_skis.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ski",
		"-preset", "alpine",
		"-theme", "racing",
		"-scale", "1.1",
		"-poles=true",
		"-seed", "7",
		"-json",
		"-out", outAlpine,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshski alpine exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mskiResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outAlpine ||
		doc.Preset != "alpine" || doc.Theme != "racing" || !doc.Poles ||
		doc.Seed != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outAlpine)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 4 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}

	// Plain text run across themes (vintage, neon) and chairlift preset.
	outLift := filepath.Join(dir, "chairlift.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "ski",
		"-preset", "chairlift",
		"-seats", "3",
		"-theme", "vintage",
		"-out", outLift,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshski chairlift exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLift) ||
		!strings.Contains(stdout.String(), "preset=chairlift") ||
		!strings.Contains(stdout.String(), "theme=vintage") ||
		!strings.Contains(stdout.String(), "seats=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSkiCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -out", []string{"gen", "mesh", "ski"}},
		{"extra positional arg", []string{"gen", "mesh", "ski", "-out", out, "extra"}},
		{"bad preset", []string{"gen", "mesh", "ski", "-preset", "snowboard", "-out", out}},
		{"bad theme", []string{"gen", "mesh", "ski", "-theme", "pastel", "-out", out}},
		{"scale zero", []string{"gen", "mesh", "ski", "-scale", "0", "-out", out}},
		{"scale too high", []string{"gen", "mesh", "ski", "-scale", "12", "-out", out}},
		{"pairs too low", []string{"gen", "mesh", "ski", "-pairs", "0", "-out", out}},
		{"pairs too high", []string{"gen", "mesh", "ski", "-pairs", "6", "-out", out}},
		{"seats too low", []string{"gen", "mesh", "ski", "-seats", "1", "-out", out}},
		{"seats too high", []string{"gen", "mesh", "ski", "-seats", "5", "-out", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
