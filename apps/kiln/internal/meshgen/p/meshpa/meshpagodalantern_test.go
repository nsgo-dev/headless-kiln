package meshpa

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

func TestMeshPagodaLanternAllPresetsAndValidity(t *testing.T) {
	presets := []string{
		mpglPresetKasuga,
		mpglPresetYukimi,
		mpglPresetOribe,
		mpglPresetBronze,
		mpglPresetPagoda,
		mpglPresetMossy,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mpglBuild(mpglOptions{
				Preset: preset,
				Scale:  1.0,
				Lit:    true,
				Moss:   false,
				Tiers:  3,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mpglBuild(%s) failed: %v", preset, err)
			}
			if rep.Preset != preset || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: BoundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s height too small: BoundsMax=%v", preset, rep.BoundsMax)
			}

			// Validate every part's vertex/normal/UV/index integrity.
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %s has invalid geometry counts", preset, part.Material.Name)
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
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("%s part %s non-unit normal at %d: %v (len=%v)", preset, part.Material.Name, i, n, l)
					}
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %s index %d out of range (%d >= %d)", preset, part.Material.Name, i, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshPagodaLanternFlagsAndTiers(t *testing.T) {
	// Pagoda tiers 1..3 should strictly increase height and triangle count.
	var prevHeight float64
	var prevTris int
	for tiers := 1; tiers <= 3; tiers++ {
		_, rep, err := mpglBuild(mpglOptions{
			Preset: mpglPresetPagoda,
			Scale:  1.0,
			Lit:    true,
			Moss:   false,
			Tiers:  tiers,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("pagoda tiers=%d failed: %v", tiers, err)
		}
		if rep.Tiers != tiers {
			t.Fatalf("got tiers=%d, want %d", rep.Tiers, tiers)
		}
		if rep.BoundsMax[1] <= prevHeight {
			t.Fatalf("expected height to grow with tiers: tiers=%d height=%v prev=%v", tiers, rep.BoundsMax[1], prevHeight)
		}
		if rep.Triangles <= prevTris {
			t.Fatalf("expected triangles to grow with tiers: tiers=%d tris=%d prev=%d", tiers, rep.Triangles, prevTris)
		}
		prevHeight = rep.BoundsMax[1]
		prevTris = rep.Triangles
	}

	// Lit=false removes lantern_core submesh; moss=true adds lantern_moss submesh.
	_, unlitRep, err := mpglBuild(mpglOptions{
		Preset: mpglPresetKasuga,
		Scale:  1.0,
		Lit:    false,
		Moss:   false,
		Tiers:  3,
		Finish: mpglFinishGranite,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("unlit kasuga failed: %v", err)
	}
	if unlitRep.Submeshes != 3 {
		t.Fatalf("expected 3 submeshes for unlit/no-moss kasuga, got %d (%v)", unlitRep.Submeshes, unlitRep.Materials)
	}

	_, litMossRep, err := mpglBuild(mpglOptions{
		Preset: mpglPresetKasuga,
		Scale:  2.0,
		Lit:    true,
		Moss:   true,
		Tiers:  3,
		Finish: mpglFinishBasalt,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("lit+moss kasuga failed: %v", err)
	}
	if litMossRep.Submeshes != 5 {
		t.Fatalf("expected 5 submeshes for lit+moss kasuga, got %d (%v)", litMossRep.Submeshes, litMossRep.Materials)
	}
	if litMossRep.Finish != mpglFinishBasalt {
		t.Fatalf("expected finish=basalt, got %q", litMossRep.Finish)
	}
	if math.Abs(litMossRep.BoundsMax[1]-unlitRep.BoundsMax[1]*2.0) > 0.05 {
		t.Fatalf("expected scale=2.0 to double height: unlit=%v scaled=%v", unlitRep.BoundsMax[1], litMossRep.BoundsMax[1])
	}
}

func TestMeshPagodaLanternDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mpglOptions{
		Preset: mpglPresetMossy,
		Scale:  1.25,
		Lit:    true,
		Moss:   true,
		Tiers:  3,
		Finish: mpglFinishMossy,
		Seed:   99,
	}
	if _, err := mpglWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mpglWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("non-deterministic GLB output for identical seed/options (%d vs %d bytes)", len(aBytes), len(bBytes))
	}
}

func TestMeshPagodaLanternCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outKasuga := filepath.Join(dir, "kasuga.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pagodalantern",
		"-preset", "kasuga",
		"-scale", "1.5",
		"-lit=true",
		"-moss=true",
		"-finish", "sandstone",
		"-seed", "123",
		"-json",
		"-out", outKasuga,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpagodalantern kasuga exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpglResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outKasuga ||
		doc.Preset != "kasuga" || doc.Finish != "sandstone" || !doc.Lit || !doc.Moss ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded bounds, got min=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outKasuga)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for 3-tier pagoda lantern.
	outPagoda := filepath.Join(dir, "pagoda.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pagodalantern",
		"-preset", "pagoda",
		"-tiers", "3",
		"-out", outPagoda,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpagodalantern pagoda exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPagoda) ||
		!strings.Contains(stdout.String(), "preset=pagoda") ||
		!strings.Contains(stdout.String(), "tiers=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPagodaLanternCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pagodalantern"},
		{"gen", "mesh", "pagodalantern", "extra.glb", "-out", outPath},
		{"gen", "mesh", "pagodalantern", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "pagodalantern", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "pagodalantern", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "pagodalantern", "-tiers", "0", "-out", outPath},
		{"gen", "mesh", "pagodalantern", "-tiers", "4", "-out", outPath},
		{"gen", "mesh", "pagodalantern", "-finish", "marble", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
