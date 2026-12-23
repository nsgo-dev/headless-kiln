package meshst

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

func TestMeshStadiumCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFootball := filepath.Join(dir, "football.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "stadium",
		"-preset", "football",
		"-length", "180",
		"-width", "140",
		"-height", "36",
		"-tiers", "3",
		"-light-towers", "4",
		"-roof-cover", "0.75",
		"-segments", "48",
		"-concrete-color", "#9ea4ad",
		"-seat-color", "#c42820",
		"-turf-color", "#2d7a36",
		"-roof-color", "#e4e9ef",
		"-light-color", "#fff4d6",
		"-seed", "7",
		"-json",
		"-o", outFootball,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stadium football exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mstdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFootball ||
		doc.Preset != "football" || doc.Tiers != 3 || doc.LightTowers != 4 ||
		doc.Segments != 48 || doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outFootball)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for baseball ballpark.
	outBaseball := filepath.Join(dir, "baseball.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "stadium",
		"-preset", "baseball",
		"-tiers", "2",
		"-light-towers", "4",
		"-o", outBaseball,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stadium baseball exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBaseball) || !strings.Contains(stdout.String(), "preset=baseball") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshStadiumCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "stadium"},
		{"gen", "mesh", "stadium", "extra.glb", "-o", outPath},
		{"gen", "mesh", "stadium", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "stadium", "-length", "0", "-o", outPath},
		{"gen", "mesh", "stadium", "-width", "-5", "-o", outPath},
		{"gen", "mesh", "stadium", "-height", "0", "-o", outPath},
		{"gen", "mesh", "stadium", "-tiers", "0", "-o", outPath},
		{"gen", "mesh", "stadium", "-tiers", "5", "-o", outPath},
		{"gen", "mesh", "stadium", "-light-towers", "-1", "-o", outPath},
		{"gen", "mesh", "stadium", "-light-towers", "9", "-o", outPath},
		{"gen", "mesh", "stadium", "-roof-cover", "-0.1", "-o", outPath},
		{"gen", "mesh", "stadium", "-roof-cover", "1.5", "-o", outPath},
		{"gen", "mesh", "stadium", "-segments", "15", "-o", outPath},
		{"gen", "mesh", "stadium", "-segments", "97", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "stadium", "-seat-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad seat-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
