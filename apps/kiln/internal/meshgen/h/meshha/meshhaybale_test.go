package meshha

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

func TestMeshHayBalePresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name          string
		wantMinSub    int
		wantDefaultCt int
		wantFork      bool
	}{
		{"round", 2, 1, false},
		{"rectangular", 2, 1, false},
		{"stack", 4, 6, true},
		{"haystack", 3, 1, false},
		{"silage", 3, 3, false},
		{"wagon", 6, 4, false},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "haybale",
				"-preset", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshhaybale %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhybResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Count != tc.wantDefaultCt {
				t.Fatalf("preset %s default count=%d, want %d", tc.name, doc.Count, tc.wantDefaultCt)
			}
			if doc.Fork != tc.wantFork {
				t.Fatalf("preset %s default fork=%v, want %v", tc.name, doc.Fork, tc.wantFork)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.wantMinSub {
				t.Fatalf("preset %s invalid mesh counts: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s degenerate vertical bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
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
				t.Fatalf("preset %s GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("preset %s GLB has no meshes", tc.name)
			}
		})
	}
}

func TestMeshHayBaleFlagsAndScaling(t *testing.T) {
	dir := t.TempDir()

	// Test custom count, scale, twine=false, fork=true, and finish=weathered.
	outCustom := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "haybale",
		"-preset", "round",
		"-count", "5",
		"-scale", "1.5",
		"-twine=false",
		"-fork=true",
		"-finish", "weathered",
		"-seed", "42",
		"-json",
		"-out", outCustom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshhaybale custom exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhybResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !doc.OK || doc.Count != 5 || doc.Scale != 1.5 || doc.Twine || !doc.Fork || doc.Finish != "weathered" || doc.Seed != 42 {
		t.Fatalf("unexpected custom doc: %+v", doc)
	}
	// straw + wood + iron (no twine) = 3 submeshes
	if doc.Submeshes != 3 {
		t.Fatalf("expected 3 submeshes (straw+wood+iron, no twine), got %d", doc.Submeshes)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	// Verify all finishes are accepted.
	for _, fin := range []string{"golden", "dry", "weathered", "silage", "autumn"} {
		outFin := filepath.Join(dir, "fin_"+fin+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "haybale",
			"-preset", "rectangular",
			"-finish", fin,
			"-out", outFin,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed: exit %d stderr=%s", fin, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outFin) || !strings.Contains(stdout.String(), "finish="+fin) {
			t.Fatalf("unexpected plain stdout for finish %s: %q", fin, stdout.String())
		}
	}

	// Verify scale doubles bounding box height.
	_, rep1, err := mhybBuild(mhybOptions{Preset: "rectangular", Scale: 1.0, Count: 1, Twine: true, Finish: "golden", Seed: 7})
	if err != nil {
		t.Fatalf("mhybBuild scale 1: %v", err)
	}
	_, rep2, err := mhybBuild(mhybOptions{Preset: "rectangular", Scale: 2.0, Count: 1, Twine: true, Finish: "golden", Seed: 7})
	if err != nil {
		t.Fatalf("mhybBuild scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-2.0*rep1.BoundsMax[1]) > 1e-4 {
		t.Fatalf("scale=2 height %.6f != 2 * scale=1 height %.6f", rep2.BoundsMax[1], rep1.BoundsMax[1])
	}
}

func TestMeshHayBaleDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "haybale", "-preset", "wagon", "-count", "4", "-seed", "99", "-out", outA}
	argsB := []string{"gen", "mesh", "haybale", "-preset", "wagon", "-count", "4", "-seed", "99", "-out", outB}

	var stdout, stderr bytes.Buffer
	if code := Run(argsA, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsB, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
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
		t.Fatalf("expected deterministic byte-identical GLB output for same seed")
	}
}

func TestMeshHayBaleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "haybale"},
		{"gen", "mesh", "haybale", "extra.glb", "-out", outPath},
		{"gen", "mesh", "haybale", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "haybale", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "haybale", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "haybale", "-scale", "101", "-out", outPath},
		{"gen", "mesh", "haybale", "-count", "0", "-out", outPath},
		{"gen", "mesh", "haybale", "-count", "10", "-out", outPath},
		{"gen", "mesh", "haybale", "-finish", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
