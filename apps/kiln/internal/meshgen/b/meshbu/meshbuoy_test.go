package meshbu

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

func TestMeshBuoyPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name           string
		minSubmeshes   int
		expectedHeight float64
	}{
		{name: "channel", minSubmeshes: 6, expectedHeight: 3.5},
		{name: "weather", minSubmeshes: 6, expectedHeight: 3.5},
		{name: "mooring", minSubmeshes: 6, expectedHeight: 2.0},
		{name: "spar", minSubmeshes: 6, expectedHeight: 4.5},
		{name: "racing", minSubmeshes: 4, expectedHeight: 2.0},
		{name: "scifi", minSubmeshes: 6, expectedHeight: 3.2},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "buoy",
				"-preset", tc.name,
				"-lit=true",
				"-bell=true",
				"-scale", "1.0",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshbuoy %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbuyResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("%s: expected >= %d submeshes, got %d", tc.name, tc.minSubmeshes, doc.Submeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("%s: empty mesh verts=%d tris=%d", tc.name, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.expectedHeight {
				t.Fatalf("%s: expected height >= %.2f, got %.2f", tc.name, tc.expectedHeight, doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s: expected %d GLB materials, got %d", tc.name, doc.Submeshes, len(g.Materials))
			}

			// Verify mesh geometry integrity directly.
			built, _, err := mbuyBuildScene(mbuyOptions{
				Preset: tc.name,
				Scale:  1.0,
				Lit:    true,
				Bell:   true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mbuyBuildScene failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s/%s: invalid vertex/index counts", tc.name, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s/%s: mismatched attribute lengths", tc.name, part.Material.Name)
					}
					for i, pos := range m.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s/%s: non-finite position at %d: %v", tc.name, part.Material.Name, i, pos)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("%s/%s: non-unit normal at %d: len=%v", tc.name, part.Material.Name, i, nl)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s/%s: index %d out of range (%d >= %d)", tc.name, part.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshBuoyFlagsColorsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Test all color variants.
	for _, col := range []string{"red", "green", "yellow", "orange", "rusted"} {
		outPath := filepath.Join(dir, "channel_"+col+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "buoy",
			"-preset", "channel",
			"-color", col,
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s failed: exit %d stderr=%s", col, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "color="+col) {
			t.Fatalf("expected color=%s in stdout, got %q", col, stdout.String())
		}
	}

	// Test -lit=false and -bell=false reduce submesh count on channel buoy.
	_, repAll, err := mbuyBuildScene(mbuyOptions{Preset: "channel", Scale: 1.0, Lit: true, Bell: true, Seed: 7})
	if err != nil {
		t.Fatalf("build all: %v", err)
	}
	_, repNoLit, err := mbuyBuildScene(mbuyOptions{Preset: "channel", Scale: 1.0, Lit: false, Bell: true, Seed: 7})
	if err != nil {
		t.Fatalf("build no-lit: %v", err)
	}
	_, repNoBell, err := mbuyBuildScene(mbuyOptions{Preset: "channel", Scale: 1.0, Lit: true, Bell: false, Seed: 7})
	if err != nil {
		t.Fatalf("build no-bell: %v", err)
	}
	if repNoLit.Submeshes != repAll.Submeshes-1 {
		t.Fatalf("expected -lit=false to drop beacon submesh: all=%d noLit=%d", repAll.Submeshes, repNoLit.Submeshes)
	}
	if repNoBell.Submeshes != repAll.Submeshes-1 {
		t.Fatalf("expected -bell=false to drop bronze bell submesh: all=%d noBell=%d", repAll.Submeshes, repNoBell.Submeshes)
	}

	// Test -scale multiplies bounds accurately while staying grounded at Y=0.
	_, repScaled, err := mbuyBuildScene(mbuyOptions{Preset: "channel", Scale: 2.5, Lit: true, Bell: true, Seed: 7})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled buoy not grounded: %v", repScaled.BoundsMin)
	}
	wantH := repAll.BoundsMax[1] * 2.5
	if math.Abs(repScaled.BoundsMax[1]-wantH) > 1e-3 {
		t.Fatalf("scaled height mismatch: got %.4f want %.4f", repScaled.BoundsMax[1], wantH)
	}

	// Test byte-for-byte determinism across identical runs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")
	for _, pair := range []struct {
		path string
		seed string
	}{
		{outA, "123"},
		{outB, "123"},
		{outC, "456"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "buoy", "-preset", "channel", "-seed", pair.seed, "-out", pair.path}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run %s failed: %d %s", pair.path, code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("identical seeds produced non-deterministic GLB output")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds unexpectedly produced identical GLB output")
	}
}

func TestMeshBuoyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "buoy"},
		{"gen", "mesh", "buoy", "extra.glb", "-out", outPath},
		{"gen", "mesh", "buoy", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "buoy", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "buoy", "-scale", "-2", "-out", outPath},
		{"gen", "mesh", "buoy", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
