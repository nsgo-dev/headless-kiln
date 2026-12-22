package meshsn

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

func TestMeshSnowboardPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		minSubmeshes int
	}{
		{"freestyle", 5},
		{"powder", 5},
		{"alpine", 5},
		{"rack", 7},
		{"rail", 7},
		{"boots", 5},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "snowboard",
				"-preset", tc.name,
				"-theme", "alpine",
				"-stance", "duck",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mswbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Preset != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s invalid height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("preset %s: expected non-empty meshes", tc.name)
			}

			// Verify mesh buffers directly via mswbBuildScene.
			built, _, err := mswbBuildScene(mswbOptions{
				Preset:   tc.name,
				Scale:    1.0,
				Bindings: true,
				Boards:   4,
				Stance:   "duck",
				Theme:    "alpine",
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mswbBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("preset %s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshSnowboardFlagsThemesAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "snowboard", "-preset", "rack", "-boards", "5", "-theme", "retro", "-stance", "regular", "-seed", "42", "-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("rack run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset=rack") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical seed and options")
	}

	// Bindings toggle changes geometry count.
	_, repWith, err := mswbBuildScene(mswbOptions{Preset: "freestyle", Scale: 1.0, Bindings: true, Boards: 4, Stance: "duck", Theme: "alpine", Seed: 1})
	if err != nil {
		t.Fatalf("build with bindings: %v", err)
	}
	_, repWithout, err := mswbBuildScene(mswbOptions{Preset: "freestyle", Scale: 1.0, Bindings: false, Boards: 4, Stance: "duck", Theme: "alpine", Seed: 1})
	if err != nil {
		t.Fatalf("build without bindings: %v", err)
	}
	if repWith.Triangles <= repWithout.Triangles {
		t.Fatalf("expected bindings=true (%d tris) > bindings=false (%d tris)", repWith.Triangles, repWithout.Triangles)
	}

	// Boards count on rack scales geometry and width.
	_, repRack2, err := mswbBuildScene(mswbOptions{Preset: "rack", Scale: 1.0, Bindings: true, Boards: 2, Stance: "goofy", Theme: "wood", Seed: 3})
	if err != nil {
		t.Fatalf("build rack 2: %v", err)
	}
	_, repRack6, err := mswbBuildScene(mswbOptions{Preset: "rack", Scale: 1.0, Bindings: true, Boards: 6, Stance: "goofy", Theme: "wood", Seed: 3})
	if err != nil {
		t.Fatalf("build rack 6: %v", err)
	}
	if repRack6.Triangles <= repRack2.Triangles {
		t.Fatalf("expected 6-board rack (%d tris) > 2-board rack (%d tris)", repRack6.Triangles, repRack2.Triangles)
	}
	if (repRack6.BoundsMax[0] - repRack6.BoundsMin[0]) <= (repRack2.BoundsMax[0] - repRack2.BoundsMin[0]) {
		t.Fatalf("expected 6-board rack wider than 2-board rack")
	}

	// Uniform scale multiplier scales bounds linearly.
	_, repScale1, _ := mswbBuildScene(mswbOptions{Preset: "powder", Scale: 1.0, Bindings: true, Boards: 4, Stance: "regular", Theme: "neon", Seed: 1})
	_, repScale2, _ := mswbBuildScene(mswbOptions{Preset: "powder", Scale: 2.0, Bindings: true, Boards: 4, Stance: "regular", Theme: "neon", Seed: 1})
	if math.Abs(repScale2.BoundsMax[2]-repScale1.BoundsMax[2]*2.0) > 1e-3 {
		t.Fatalf("scale=2 did not double Z extent: s1=%v s2=%v", repScale1.BoundsMax, repScale2.BoundsMax)
	}

	// Verify all themes and stances build cleanly.
	for _, theme := range []string{"alpine", "neon", "wood", "stealth", "retro"} {
		for _, stance := range []string{"regular", "goofy", "duck"} {
			_, rep, err := mswbBuildScene(mswbOptions{
				Preset:   "alpine",
				Scale:    1.0,
				Bindings: true,
				Boards:   4,
				Stance:   stance,
				Theme:    theme,
				Seed:     9,
			})
			if err != nil || rep.Triangles <= 0 {
				t.Fatalf("theme=%s stance=%s failed: err=%v tris=%d", theme, stance, err, rep.Triangles)
			}
		}
	}
}

func TestMeshSnowboardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "snowboard"},
		{"gen", "mesh", "snowboard", "extra.glb", "-out", out},
		{"gen", "mesh", "snowboard", "-preset", "unknown", "-out", out},
		{"gen", "mesh", "snowboard", "-scale", "0", "-out", out},
		{"gen", "mesh", "snowboard", "-scale", "11", "-out", out},
		{"gen", "mesh", "snowboard", "-boards", "1", "-out", out},
		{"gen", "mesh", "snowboard", "-boards", "7", "-out", out},
		{"gen", "mesh", "snowboard", "-stance", "sideways", "-out", out},
		{"gen", "mesh", "snowboard", "-theme", "lava", "-out", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
