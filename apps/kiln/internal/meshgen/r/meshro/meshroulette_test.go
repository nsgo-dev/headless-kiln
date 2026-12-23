package meshro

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

func TestMeshRouletteCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCasino := filepath.Join(dir, "casino.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "roulette",
		"-preset", "casino",
		"-length", "2.45",
		"-width", "1.25",
		"-height", "0.90",
		"-wheel-radius", "0.42",
		"-pockets", "37",
		"-spin-angle", "18.5",
		"-chips", "12",
		"-segments", "28",
		"-seed", "7",
		"-wood-color", "#5a2414",
		"-felt-color", "#0f6b3a",
		"-brass-color", "#d4a842",
		"-red-color", "#b81d24",
		"-black-color", "#181a1e",
		"-green-color", "#148844",
		"-json",
		"-o", outCasino,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh roulette casino exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCasino ||
		doc.Preset != "casino" || doc.Pockets != 37 || doc.Chips != 12 ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCasino)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for standalone wheel preset.
	outWheel := filepath.Join(dir, "wheel.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "roulette",
		"-preset", "wheel",
		"-wheel-radius", "0.40",
		"-pockets", "38",
		"-chips", "0",
		"-o", outWheel,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh roulette wheel exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWheel) || !strings.Contains(stdout.String(), "preset=wheel") || !strings.Contains(stdout.String(), "pockets=38") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRouletteCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "roulette"},
		{"gen", "mesh", "roulette", "extra.glb", "-o", outPath},
		{"gen", "mesh", "roulette", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "roulette", "-length", "0", "-o", outPath},
		{"gen", "mesh", "roulette", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "roulette", "-height", "0", "-o", outPath},
		{"gen", "mesh", "roulette", "-wheel-radius", "-0.2", "-o", outPath},
		{"gen", "mesh", "roulette", "-pockets", "11", "-o", outPath},
		{"gen", "mesh", "roulette", "-pockets", "49", "-o", outPath},
		{"gen", "mesh", "roulette", "-chips", "-1", "-o", outPath},
		{"gen", "mesh", "roulette", "-chips", "49", "-o", outPath},
		{"gen", "mesh", "roulette", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "roulette", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "roulette", "-wood-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wood-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
