package meshsu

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

func TestMeshSurfboardAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		minSubmeshes int
		defaultFins  int
	}{
		{"shortboard", 4, 3},
		{"longboard", 3, 1},
		{"fish", 4, 2},
		{"sup", 5, 1},
		{"windsurf", 6, 1},
		{"rack", 5, 3},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "surfboard",
				"-preset", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshsurfboard %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msrfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Fins != tc.defaultFins {
				t.Fatalf("preset %s: got default fins %d, want %d", tc.name, doc.Fins, tc.defaultFins)
			}
			if doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("preset %s: got %d submeshes, want >= %d", tc.name, doc.Submeshes, tc.minSubmeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("preset %s: empty mesh verts=%d tris=%d", tc.name, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded minY=0, got %v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0 {
				t.Fatalf("preset %s: expected maxY > 0, got %v", tc.name, doc.BoundsMax[1])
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
				t.Fatalf("preset %s: gltf materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshSurfboardMeshValidity(t *testing.T) {
	presets := []string{"shortboard", "longboard", "fish", "sup", "windsurf", "rack"}
	for _, preset := range presets {
		for _, stand := range []bool{false, true} {
			if preset == "rack" && stand {
				continue
			}
			built, rep, err := msrfBuild(msrfOptions{
				Preset: preset,
				Scale:  1.0,
				Fins:   3,
				Boards: 4,
				Stand:  stand,
				Stripe: "tropical",
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("msrfBuild(%s, stand=%t): %v", preset, stand, err)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s stand=%t: minY=%v, want 0", preset, stand, rep.BoundsMin[1])
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid counts pos=%d idx=%d", preset, p.Material.Name, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("preset %s part %s: mismatched attribute lengths", preset, p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite position at %d", preset, p.Material.Name, i)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s: non-unit normal at %d (len=%v)", preset, p.Material.Name, i, l)
						}
					}
					for i := 0; i < len(p.Mesh.Indices); i += 3 {
						a, b, c := p.Mesh.Indices[i], p.Mesh.Indices[i+1], p.Mesh.Indices[i+2]
						if int(a) >= nPos || int(b) >= nPos || int(c) >= nPos {
							t.Fatalf("preset %s part %s: index out of bounds", preset, p.Material.Name)
						}
						if a == b || b == c || c == a {
							t.Fatalf("preset %s part %s: degenerate index triple (%d,%d,%d)", preset, p.Material.Name, a, b, c)
						}
					}
				}
			}
		}
	}
}

func TestMeshSurfboardFlagsAndDeterminism(t *testing.T) {
	// Test all fin counts (1..4) produce distinct triangle counts.
	finTris := make(map[int]int)
	for fins := 1; fins <= 4; fins++ {
		_, rep, err := msrfBuild(msrfOptions{
			Preset:       "shortboard",
			Scale:        1.0,
			Fins:         fins,
			FinsExplicit: true,
			Boards:       4,
			Stripe:       "classic",
			Seed:         1,
		})
		if err != nil {
			t.Fatalf("fins=%d: %v", fins, err)
		}
		if rep.Fins != fins {
			t.Fatalf("fins=%d: report.Fins=%d", fins, rep.Fins)
		}
		finTris[fins] = rep.Triangles
	}
	if !(finTris[1] < finTris[2] && finTris[2] < finTris[3] && finTris[3] < finTris[4]) {
		t.Fatalf("expected strictly increasing triangles with fin count, got %v", finTris)
	}

	// Test all stripe themes.
	for _, stripe := range []string{"classic", "tropical", "wood", "neon", "vintage"} {
		_, rep, err := msrfBuild(msrfOptions{
			Preset: "longboard",
			Scale:  1.0,
			Fins:   1,
			Boards: 4,
			Stripe: stripe,
			Seed:   3,
		})
		if err != nil {
			t.Fatalf("stripe=%s: %v", stripe, err)
		}
		if rep.Stripe != stripe || rep.Triangles <= 0 {
			t.Fatalf("stripe=%s: unexpected report %+v", stripe, rep)
		}
	}

	// Test rack -boards 2..6 increases geometry monotonically.
	prevTris := 0
	for boards := 2; boards <= 6; boards++ {
		_, rep, err := msrfBuild(msrfOptions{
			Preset: "rack",
			Scale:  1.0,
			Fins:   3,
			Boards: boards,
			Stripe: "vintage",
			Seed:   9,
		})
		if err != nil {
			t.Fatalf("rack boards=%d: %v", boards, err)
		}
		if rep.Boards != boards {
			t.Fatalf("rack boards=%d: report.Boards=%d", boards, rep.Boards)
		}
		if rep.Triangles <= prevTris {
			t.Fatalf("rack boards=%d: expected triangles > %d, got %d", boards, prevTris, rep.Triangles)
		}
		prevTris = rep.Triangles
	}

	// Test -stand adds wood submesh and raises board vertically.
	_, flatRep, err := msrfBuild(msrfOptions{Preset: "shortboard", Scale: 1.0, Fins: 3, Boards: 4, Stand: false, Stripe: "classic", Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, standRep, err := msrfBuild(msrfOptions{Preset: "shortboard", Scale: 1.0, Fins: 3, Boards: 4, Stand: true, Stripe: "classic", Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if standRep.Submeshes != flatRep.Submeshes+1 {
		t.Fatalf("stand should add wood submesh: flat=%d stand=%d", flatRep.Submeshes, standRep.Submeshes)
	}
	if standRep.BoundsMax[1] <= flatRep.BoundsMax[1]*2.0 {
		t.Fatalf("standing board should be much taller than flat board: flat=%v stand=%v", flatRep.BoundsMax[1], standRep.BoundsMax[1])
	}

	// Test -scale scales bounds proportionally.
	_, scale2Rep, err := msrfBuild(msrfOptions{Preset: "fish", Scale: 2.0, Fins: 2, Boards: 4, Stripe: "neon", Seed: 5})
	if err != nil {
		t.Fatal(err)
	}
	_, scale1Rep, err := msrfBuild(msrfOptions{Preset: "fish", Scale: 1.0, Fins: 2, Boards: 4, Stripe: "neon", Seed: 5})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(scale2Rep.BoundsMax[1]-scale1Rep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scale height: 1x=%v 2x=%v", scale1Rep.BoundsMax[1], scale2Rep.BoundsMax[1])
	}

	// Test determinism: identical CLI runs produce byte-identical GLB files.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	argsBase := []string{"gen", "mesh", "surfboard", "-preset", "rack", "-boards", "5", "-stripe", "tropical", "-seed", "42"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, argsBase...), "-out", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %s", stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshSurfboardCLIPlainAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "windsurf.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "surfboard",
		"-preset", "windsurf",
		"-fins", "1",
		"-stripe", "neon",
		"-scale", "1.2",
		"-out", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "preset=windsurf") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	cases := [][]string{
		{"gen", "mesh", "surfboard"},
		{"gen", "mesh", "surfboard", "extra.glb", "-out", outPath},
		{"gen", "mesh", "surfboard", "-preset", "kayak", "-out", outPath},
		{"gen", "mesh", "surfboard", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "surfboard", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "surfboard", "-fins", "0", "-out", outPath},
		{"gen", "mesh", "surfboard", "-fins", "5", "-out", outPath},
		{"gen", "mesh", "surfboard", "-boards", "1", "-out", outPath},
		{"gen", "mesh", "surfboard", "-boards", "7", "-out", outPath},
		{"gen", "mesh", "surfboard", "-stripe", "plaid", "-out", outPath},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
