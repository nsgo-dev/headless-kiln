package meshsp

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

func TestMeshSpyglassAllPresetsAndFinishes(t *testing.T) {
	dir := t.TempDir()

	presets := []struct {
		name         string
		minSubmeshes int
	}{
		{"pirate", 4},
		{"stand", 5},
		{"binoculars", 4},
		{"lookout", 4},
		{"steampunk", 4},
		{"cased", 6},
	}

	for _, tc := range presets {
		t.Run("preset_"+tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "spyglass",
				"-preset", tc.name,
				"-extend", "0.8",
				"-draws", "4",
				"-scale", "1.0",
				"-finish", "brass",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshspyglass %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mspgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Draws != 4 || doc.Submeshes < tc.minSubmeshes || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected metrics for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected %s grounded at y=0, bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0 {
				t.Fatalf("expected %s positive height, bounds_max=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minSubmeshes {
				t.Fatalf("%s: expected >= %d materials, got %d", tc.name, tc.minSubmeshes, len(g.Materials))
			}
		})
	}

	finishes := []string{"brass", "aged", "chrome", "black", "steampunk"}
	for _, fin := range finishes {
		t.Run("finish_"+fin, func(t *testing.T) {
			outPath := filepath.Join(dir, "finish_"+fin+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "spyglass",
				"-preset", "pirate",
				"-finish", fin,
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("finish %s exit %d: stderr=%s", fin, code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "finish="+fin) || !strings.Contains(stdout.String(), outPath) {
				t.Fatalf("unexpected plain stdout: %q", stdout.String())
			}
		})
	}
}

func TestMeshSpyglassDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Byte-identical determinism check.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "spyglass",
			"-preset", "steampunk",
			"-extend", "0.65",
			"-draws", "3",
			"-finish", "steampunk",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB outputs for identical seed and options")
	}

	// Extension and draw-count affect geometry bounds cleanly.
	_, repCollapsed, err := mspgBuildScene(mspgOptions{
		Preset: "pirate", Scale: 1.0, Extend: 0.0, Draws: 2, Finish: "brass", Seed: 1,
	})
	if err != nil {
		t.Fatalf("collapsed build: %v", err)
	}
	_, repExtended, err := mspgBuildScene(mspgOptions{
		Preset: "pirate", Scale: 1.0, Extend: 1.0, Draws: 4, Finish: "brass", Seed: 1,
	})
	if err != nil {
		t.Fatalf("extended build: %v", err)
	}
	lenCollapsed := repCollapsed.BoundsMax[2] - repCollapsed.BoundsMin[2]
	lenExtended := repExtended.BoundsMax[2] - repExtended.BoundsMin[2]
	if lenExtended <= lenCollapsed*1.3 {
		t.Fatalf("expected extended 4-draw spyglass (%.3f) significantly longer than collapsed 2-draw (%.3f)", lenExtended, lenCollapsed)
	}
	if repExtended.Triangles <= repCollapsed.Triangles {
		t.Fatalf("expected 4 draws to have more triangles than 2 draws (%d vs %d)", repExtended.Triangles, repCollapsed.Triangles)
	}

	// Uniform scale doubles bounding height.
	_, repScaled, err := mspgBuildScene(mspgOptions{
		Preset: "stand", Scale: 2.0, Extend: 0.75, Draws: 4, Finish: "brass", Seed: 1,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	_, repUnit, err := mspgBuildScene(mspgOptions{
		Preset: "stand", Scale: 1.0, Extend: 0.75, Draws: 4, Finish: "brass", Seed: 1,
	})
	if err != nil {
		t.Fatalf("unit build: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repUnit.BoundsMax[1]*2.0) > 1e-4 {
		t.Fatalf("expected 2x scale height: got %.5f, want %.5f", repScaled.BoundsMax[1], repUnit.BoundsMax[1]*2.0)
	}

	// Mesh integrity: finite positions/normals/UVs and in-range indices.
	built, _, err := mspgBuildScene(mspgOptions{
		Preset: "cased", Scale: 1.0, Extend: 0.5, Draws: 3, Finish: "aged", Seed: 7,
	})
	if err != nil {
		t.Fatalf("cased build: %v", err)
	}
	for _, dr := range built.Drawables {
		for _, part := range dr.Parts {
			m := part.Mesh
			if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
				t.Fatalf("invalid mesh counts: pos=%d idx=%d", len(m.Positions), len(m.Indices))
			}
			if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
				t.Fatalf("mismatched attribute lengths: pos=%d nrm=%d uv=%d", len(m.Positions), len(m.Normals), len(m.UVs))
			}
			for i, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) {
					t.Fatalf("NaN position at vertex %d", i)
				}
			}
			for _, idx := range m.Indices {
				if int(idx) >= len(m.Positions) {
					t.Fatalf("index %d out of range [0,%d)", idx, len(m.Positions))
				}
			}
		}
	}
}

func TestMeshSpyglassCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "spyglass"},
		{"gen", "mesh", "spyglass", "extra.glb", "-out", outPath},
		{"gen", "mesh", "spyglass", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "spyglass", "-finish", "gold", "-out", outPath},
		{"gen", "mesh", "spyglass", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "spyglass", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "spyglass", "-extend", "-0.1", "-out", outPath},
		{"gen", "mesh", "spyglass", "-extend", "1.2", "-out", outPath},
		{"gen", "mesh", "spyglass", "-draws", "1", "-out", outPath},
		{"gen", "mesh", "spyglass", "-draws", "5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
