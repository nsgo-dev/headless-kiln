package meshma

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

func TestMeshMannequinAllPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		minMaterials int
		wantEmissive bool
	}{
		{"fashion", 4, false},
		{"tailor", 4, false},
		{"artist", 3, false},
		{"crashtest", 4, false},
		{"horror", 4, false},
		{"cyber", 5, true},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "mannequin",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mmnqResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded BoundsMin.Y=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.2 {
				t.Fatalf("expected positive height, got BoundsMax=%v", doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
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

			hasEmissive := false
			for _, m := range doc.Materials {
				if m == "mannequin_emissive" {
					hasEmissive = true
				}
			}
			if hasEmissive != tc.wantEmissive {
				t.Fatalf("preset %s emissive=%v, want %v (materials=%v)", tc.name, hasEmissive, tc.wantEmissive, doc.Materials)
			}

			// Verify mesh buffers directly via mmnqBuild.
			built, _, err := mmnqBuild(mmnqOptions{
				Preset: tc.name,
				Scale:  1.0,
				Stand:  true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mmnqBuild(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh part %d: verts=%d idx=%d", part.MeshID, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute count mismatch: pos=%d norm=%d uv=%d", len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("non-finite vertex %d: %+v", i, p)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("index %d out of range: %d >= %d", i, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshMannequinPosesStandFinishesAndScale(t *testing.T) {
	dir := t.TempDir()

	// Test all poses with stand=true and stand=false.
	for _, pose := range []string{"neutral", "contrapposto", "action", "seated"} {
		for _, stand := range []bool{true, false} {
			built, rep, err := mmnqBuild(mmnqOptions{
				Preset: "fashion",
				Scale:  1.0,
				Pose:   pose,
				Stand:  stand,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("pose=%s stand=%t: %v", pose, stand, err)
			}
			if built == nil || rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("pose=%s stand=%t: empty mesh %+v", pose, stand, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("pose=%s stand=%t: expected grounded y=0, got %v", pose, stand, rep.BoundsMin[1])
			}
		}
	}

	// Test all finishes via CLI plain-text output.
	for _, finish := range []string{"white", "linen", "wood", "yellow", "chrome", "weathered"} {
		outPath := filepath.Join(dir, "finish-"+finish+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "mannequin",
			"-preset", "fashion",
			"-finish", finish,
			"-stand=false",
			"-out", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("finish %s exit %d, stderr=%s", finish, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "finish="+finish) || !strings.Contains(stdout.String(), "stand=false") {
			t.Fatalf("unexpected plain stdout for finish %s: %q", finish, stdout.String())
		}
	}

	// Test uniform scale doubles height cleanly.
	_, rep1, err := mmnqBuild(mmnqOptions{Preset: "crashtest", Scale: 1.0, Stand: true, Seed: 3})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, rep2, err := mmnqBuild(mmnqOptions{Preset: "crashtest", Scale: 2.0, Stand: true, Seed: 3})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scaled height %.4f, got %.4f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}
}

func TestMeshMannequinDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "mannequin",
			"-preset", "horror",
			"-pose", "contrapposto",
			"-finish", "weathered",
			"-scale", "1.15",
			"-stand=true",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}

	a, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	b, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("expected byte-identical GLB outputs for identical seed/flags (len %d vs %d)", len(a), len(b))
	}
}

func TestMeshMannequinCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mannequin"},
		{"gen", "mesh", "mannequin", "extra.glb", "-out", outPath},
		{"gen", "mesh", "mannequin", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "mannequin", "-pose", "tpose", "-out", outPath},
		{"gen", "mesh", "mannequin", "-finish", "marble", "-out", outPath},
		{"gen", "mesh", "mannequin", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "mannequin", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
