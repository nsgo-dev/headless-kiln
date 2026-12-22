package meshho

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

func TestMeshHopperAllPresetsValidAndGrounded(t *testing.T) {
	presets := []string{"ore", "forklift", "grain", "concrete", "rail", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mhprBuild(mhprOptions{
				Preset: preset,
				Scale:  1.0,
				Grate:  true,
				Fill:   true,
				Ladder: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mhprBuild(%s) failed: %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("preset mismatch: got %q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			wantMinSub := 5
			if preset == "scifi" {
				wantMinSub = 6
			}
			if rep.Submeshes < wantMinSub {
				t.Fatalf("expected at least %d submeshes for %s, got %d (%v)", wantMinSub, preset, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded at Y=0, got boundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("invalid vertical bounds: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			// Validate every part's buffers and indices.
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %s has invalid buffer sizes: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %s attribute count mismatch: pos=%d norm=%d uv=%d", part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mhprIsFinite(float64(p.X)) || !mhprIsFinite(float64(p.Y)) || !mhprIsFinite(float64(p.Z)) {
						t.Fatalf("part %s vertex %d non-finite: %v", part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("part %s normal %d not unit length: len=%v", part.Material.Name, i, l)
					}
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %s index %d out of range: %d >= %d", part.Material.Name, i, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshHopperFlagsAndColors(t *testing.T) {
	// Turning off grate, fill, and ladder should reduce triangle count.
	_, fullRep, err := mhprBuild(mhprOptions{
		Preset: "ore",
		Scale:  1.0,
		Grate:  true,
		Fill:   true,
		Ladder: true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, bareRep, err := mhprBuild(mhprOptions{
		Preset: "ore",
		Scale:  1.0,
		Grate:  false,
		Fill:   false,
		Ladder: false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected bare tris (%d) < full tris (%d)", bareRep.Triangles, fullRep.Triangles)
	}

	// Scale factor should scale bounding box height proportionally.
	_, scaledRep, err := mhprBuild(mhprOptions{
		Preset: "ore",
		Scale:  2.0,
		Grate:  true,
		Fill:   true,
		Ladder: true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMax[1]-fullRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", fullRep.BoundsMax[1]*2.0, scaledRep.BoundsMax[1])
	}

	// Every named color palette should succeed.
	for _, c := range []string{"yellow", "blue", "rusted", "galvanized", "scifi"} {
		_, rep, err := mhprBuild(mhprOptions{
			Preset: "forklift",
			Scale:  1.0,
			Grate:  true,
			Fill:   true,
			Ladder: true,
			Color:  c,
			Seed:   3,
		})
		if err != nil {
			t.Fatalf("color %s failed: %v", c, err)
		}
		if rep.Color != c {
			t.Fatalf("expected color %q, got %q", c, rep.Color)
		}
	}
}

func TestMeshHopperDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mhprOptions{
		Preset: "rail",
		Scale:  1.25,
		Grate:  true,
		Fill:   true,
		Ladder: true,
		Color:  "yellow",
		Seed:   12345,
	}
	if _, err := mhprWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhprWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic identical GLB output across runs (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshHopperCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOre := filepath.Join(dir, "ore.glb")

	// JSON run for ore hopper.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hopper",
		"-preset", "ore",
		"-scale", "1.2",
		"-grate=true",
		"-fill=true",
		"-ladder=true",
		"-color", "yellow",
		"-seed", "9",
		"-json",
		"-out", outOre,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshhopper ore exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhprResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outOre ||
		doc.Preset != "ore" || doc.Color != "yellow" || !doc.Grate || !doc.Fill || !doc.Ladder ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outOre)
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

	// Plain text run for scifi hopper.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hopper",
		"-preset", "scifi",
		"-grate=true",
		"-fill=false",
		"-ladder=false",
		"-out", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshhopper scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "fill=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHopperCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hopper"},
		{"gen", "mesh", "hopper", "extra.glb", "-out", outPath},
		{"gen", "mesh", "hopper", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "hopper", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "hopper", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "hopper", "-color", "magenta", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
