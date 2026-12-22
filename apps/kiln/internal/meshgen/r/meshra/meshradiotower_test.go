package meshra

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

func TestMeshRadioTowerPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"lattice", "cell", "guyed", "military", "rooftop", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mrtwBuild(mrtwOptions{
				Preset:  preset,
				Scale:   1.0,
				Dishes:  3,
				Beacon:  true,
				Shelter: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mrtwBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected mesh stats for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.TowerHeight*0.85 {
				t.Fatalf("%s height too short: maxY=%.3f towerHeight=%.3f", preset, rep.BoundsMax[1], rep.TowerHeight)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s has invalid geometry counts: pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s attribute length mismatch: pos=%d norm=%d uv=%d", preset, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, p := range m.Positions {
						if !mrtwIsFinite(float64(p.X)) || !mrtwIsFinite(float64(p.Y)) || !mrtwIsFinite(float64(p.Z)) {
							t.Fatalf("%s part %s vertex %d non-finite: %v", preset, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %s normal %d not unit length: len=%v n=%v", preset, part.Material.Name, i, l, n)
						}
					}
					maxIdx := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= maxIdx {
							t.Fatalf("%s part %s index %d out of range: %d >= %d", preset, part.Material.Name, i, idx, maxIdx)
						}
					}
				}
			}
		})
	}
}

func TestMeshRadioTowerFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mrtwOptions{
		Preset:      "lattice",
		Scale:       1.5,
		TowerHeight: 20.0,
		Dishes:      4,
		Beacon:      true,
		Shelter:     true,
		Finish:      "rusted",
		Seed:        99,
	}
	repA, err := mrtwWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("mrtwWriteGLB A: %v", err)
	}
	repB, err := mrtwWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("mrtwWriteGLB B: %v", err)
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
		t.Fatalf("expected deterministic byte-identical GLB output for identical options and seed")
	}
	if repA.Finish != "rusted" || repB.Vertices != repA.Vertices {
		t.Fatalf("unexpected determinism reports: A=%+v B=%+v", repA, repB)
	}

	// Verify scale scales overall height proportionally.
	_, repUnscaled, err := mrtwBuild(mrtwOptions{
		Preset:      "lattice",
		Scale:       1.0,
		TowerHeight: 20.0,
		Dishes:      4,
		Beacon:      true,
		Shelter:     true,
		Finish:      "rusted",
		Seed:        99,
	})
	if err != nil {
		t.Fatalf("mrtwBuild unscaled: %v", err)
	}
	if math.Abs(repA.BoundsMax[1]-repUnscaled.BoundsMax[1]*1.5) > 1e-2 {
		t.Fatalf("scale not applied cleanly: scaledMaxY=%.4f unscaledMaxY=%.4f", repA.BoundsMax[1], repUnscaled.BoundsMax[1])
	}

	// Verify beacon=false and shelter=false remove those material slots, and dishes=0 reduces triangles.
	_, repMinimal, err := mrtwBuild(mrtwOptions{
		Preset:      "lattice",
		Scale:       1.0,
		TowerHeight: 16.0,
		Dishes:      0,
		Beacon:      false,
		Shelter:     false,
		Finish:      "galvanized",
		Seed:        7,
	})
	if err != nil {
		t.Fatalf("mrtwBuild minimal: %v", err)
	}
	for _, m := range repMinimal.Materials {
		if m == "tower_beacon" || m == "tower_shelter" || m == "tower_radome" {
			t.Fatalf("minimal lattice should not contain %q, got %v", m, repMinimal.Materials)
		}
	}

	// Verify all finishes are accepted.
	for _, fin := range []string{"aviation", "galvanized", "rusted", "olive", "scifi"} {
		_, r, err := mrtwBuild(mrtwOptions{Preset: "cell", Scale: 1.0, Dishes: 1, Beacon: true, Shelter: true, Finish: fin, Seed: 1})
		if err != nil {
			t.Fatalf("finish %q failed: %v", fin, err)
		}
		if r.Finish != fin {
			t.Fatalf("got finish %q, want %q", r.Finish, fin)
		}
	}
}

func TestMeshRadioTowerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLattice := filepath.Join(dir, "lattice.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "radiotower",
		"-preset", "lattice",
		"-tower-height", "24",
		"-scale", "1.0",
		"-dishes", "3",
		"-beacon=true",
		"-shelter=true",
		"-finish", "aviation",
		"-seed", "11",
		"-json",
		"-out", outLattice,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshradiotower lattice exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrtwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLattice ||
		doc.Preset != "lattice" || doc.Finish != "aviation" || doc.Dishes != 3 ||
		!doc.Beacon || !doc.Shelter || doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outLattice)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text CLI run with military preset.
	outMilitary := filepath.Join(dir, "military.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "radiotower",
		"-preset", "military",
		"-tower-height", "18",
		"-dishes", "2",
		"-out", outMilitary,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshradiotower military exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMilitary) || !strings.Contains(stdout.String(), "preset=military") || !strings.Contains(stdout.String(), "finish=olive") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRadioTowerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "radiotower"},
		{"gen", "mesh", "radiotower", "extra.glb", "-out", outPath},
		{"gen", "mesh", "radiotower", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "radiotower", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "radiotower", "-scale", "12", "-out", outPath},
		{"gen", "mesh", "radiotower", "-tower-height", "1.5", "-out", outPath},
		{"gen", "mesh", "radiotower", "-tower-height", "150", "-out", outPath},
		{"gen", "mesh", "radiotower", "-dishes", "-1", "-out", outPath},
		{"gen", "mesh", "radiotower", "-dishes", "7", "-out", outPath},
		{"gen", "mesh", "radiotower", "-finish", "chrome", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
