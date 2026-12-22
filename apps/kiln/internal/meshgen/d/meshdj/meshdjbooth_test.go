package meshdj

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

func TestMeshDJBoothAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"club", "vinyl", "festival", "lounge", "portable", "cyber"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mdjbOptions{
				Preset:   preset,
				Scale:    1.0,
				Lit:      true,
				Monitors: true,
				Laptop:   true,
				Color:    "neon",
				Seed:     42,
			}
			built, rep, err := mdjbBuildScene(opts)
			if err != nil {
				t.Fatalf("mdjbBuildScene(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s: empty geometry verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("preset %s: expected at least 5 material submeshes, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded BoundsMin.Y=0, got %v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.8 {
				t.Fatalf("preset %s: unexpectedly short booth height %v", preset, rep.BoundsMax[1])
			}

			// Verify every submesh has finite vertices, unit normals, valid UVs, and in-range indices.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("preset %s part %s: attribute length mismatch pos=%d norm=%d uv=%d",
							preset, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite vertex[%d]=%v", preset, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s part %s: non-unit normal[%d]=%v (len=%v)", preset, p.Material.Name, i, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("preset %s part %s: index %d out of range %d", preset, p.Material.Name, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshDJBoothFlagsAndColors(t *testing.T) {
	colors := []string{"neon", "cyan", "magenta", "amber", "wood"}
	for _, c := range colors {
		_, rep, err := mdjbBuildScene(mdjbOptions{
			Preset:   "club",
			Scale:    1.0,
			Lit:      true,
			Monitors: true,
			Laptop:   true,
			Color:    c,
			Seed:     7,
		})
		if err != nil {
			t.Fatalf("color %s failed: %v", c, err)
		}
		if rep.Color != c || rep.Vertices == 0 {
			t.Fatalf("unexpected report for color %s: %+v", c, rep)
		}
	}

	// Verify -lit controls emissive material factors.
	builtLit, _, err := mdjbBuildScene(mdjbOptions{Preset: "club", Scale: 1, Lit: true, Monitors: true, Laptop: true, Color: "neon", Seed: 1})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtDark, _, err := mdjbBuildScene(mdjbOptions{Preset: "club", Scale: 1, Lit: false, Monitors: true, Laptop: true, Color: "neon", Seed: 1})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	hasEmissive := func(partsLen int, check func(i int) bool) bool {
		for i := 0; i < partsLen; i++ {
			if check(i) {
				return true
			}
		}
		return false
	}
	litParts := builtLit.Drawables[0].Parts
	darkParts := builtDark.Drawables[0].Parts
	if !hasEmissive(len(litParts), func(i int) bool {
		e := litParts[i].Material.Emissive
		return e.X > 0.1 || e.Y > 0.1 || e.Z > 0.1
	}) {
		t.Fatalf("expected emissive material when -lit=true")
	}
	if hasEmissive(len(darkParts), func(i int) bool {
		e := darkParts[i].Material.Emissive
		return e.X > 0 || e.Y > 0 || e.Z > 0
	}) {
		t.Fatalf("expected zero emissive when -lit=false")
	}

	// Verify -monitors and -laptop toggle geometry.
	_, repAll, _ := mdjbBuildScene(mdjbOptions{Preset: "club", Scale: 1, Lit: true, Monitors: true, Laptop: true, Color: "neon", Seed: 1})
	_, repNoMon, _ := mdjbBuildScene(mdjbOptions{Preset: "club", Scale: 1, Lit: true, Monitors: false, Laptop: true, Color: "neon", Seed: 1})
	_, repNoLap, _ := mdjbBuildScene(mdjbOptions{Preset: "club", Scale: 1, Lit: true, Monitors: true, Laptop: false, Color: "neon", Seed: 1})
	if repNoMon.Vertices >= repAll.Vertices {
		t.Fatalf("expected -monitors=false to reduce vertices: with=%d without=%d", repAll.Vertices, repNoMon.Vertices)
	}
	if repNoLap.Vertices >= repAll.Vertices {
		t.Fatalf("expected -laptop=false to reduce vertices: with=%d without=%d", repAll.Vertices, repNoLap.Vertices)
	}

	// Verify -scale scales bounds proportionally and keeps y=0 grounding.
	_, repHalf, _ := mdjbBuildScene(mdjbOptions{Preset: "club", Scale: 0.5, Lit: true, Monitors: true, Laptop: true, Color: "neon", Seed: 1})
	if math.Abs(repHalf.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled booth not grounded: %v", repHalf.BoundsMin)
	}
	if math.Abs(repHalf.BoundsMax[1]-repAll.BoundsMax[1]*0.5) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", repAll.BoundsMax[1]*0.5, repHalf.BoundsMax[1])
	}
}

func TestMeshDJBoothCLIOperationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "club_a.glb")
	outB := filepath.Join(dir, "club_b.glb")
	outDiffSeed := filepath.Join(dir, "club_seed99.glb")

	runArgs := func(out string, extra ...string) (int, string, string) {
		args := append([]string{"gen", "mesh", "djbooth", "-out", out}, extra...)
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	// JSON output run.
	code, stdout, stderr := runArgs(outA, "-preset", "club", "-color", "neon", "-scale", "1.1", "-lit=true", "-monitors=true", "-laptop=true", "-seed", "11", "-json")
	if code != ExitOK {
		t.Fatalf("meshdjbooth club exit %d, stderr=%s stdout=%s", code, stderr, stdout)
	}
	var doc mdjbResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout)
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outA ||
		doc.Preset != "club" || doc.Color != "neon" || !doc.Lit || !doc.Monitors || !doc.Laptop ||
		doc.Seed != 11 || doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin.Y=0, got %v", doc.BoundsMin)
	}

	// Load generated GLB with gltf.Load.
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read %s: %v", outA, err)
	}
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Determinism: identical args produce byte-identical GLB.
	if code, _, stderr := runArgs(outB, "-preset", "club", "-color", "neon", "-scale", "1.1", "-lit=true", "-monitors=true", "-laptop=true", "-seed", "11"); code != ExitOK {
		t.Fatalf("second run failed: exit %d stderr=%s", code, stderr)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read %s: %v", outB, err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("meshdjbooth output is not deterministic for identical seed and options")
	}

	// Different seed produces distinct GLB.
	if code, _, stderr := runArgs(outDiffSeed, "-preset", "club", "-color", "neon", "-scale", "1.1", "-lit=true", "-monitors=true", "-laptop=true", "-seed", "99"); code != ExitOK {
		t.Fatalf("diff seed run failed: exit %d stderr=%s", code, stderr)
	}
	bytesDiff, err := os.ReadFile(outDiffSeed)
	if err != nil {
		t.Fatalf("read %s: %v", outDiffSeed, err)
	}
	if bytes.Equal(bytesA, bytesDiff) {
		t.Fatalf("expected different seed to produce distinct GLB")
	}

	// Plain text output run for festival preset.
	outFest := filepath.Join(dir, "festival.glb")
	code, stdout, stderr = runArgs(outFest, "-preset", "festival", "-color", "magenta")
	if code != ExitOK {
		t.Fatalf("festival run failed: exit %d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, outFest) || !strings.Contains(stdout, "preset=festival") || !strings.Contains(stdout, "color=magenta") {
		t.Fatalf("unexpected plain stdout: %q", stdout)
	}
}

func TestMeshDJBoothCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "djbooth"},
		{"gen", "mesh", "djbooth", "extra.glb", "-out", outPath},
		{"gen", "mesh", "djbooth", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "djbooth", "-color", "rainbow", "-out", outPath},
		{"gen", "mesh", "djbooth", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "djbooth", "-scale", "-1.5", "-out", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
