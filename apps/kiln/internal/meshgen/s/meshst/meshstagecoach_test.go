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

func TestMeshStagecoachCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWestern := filepath.Join(dir, "western.glb")

	// JSON run for iconic Wild West Concord stagecoach.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "stagecoach",
		"-preset", "western",
		"-length", "4.4",
		"-width", "2.1",
		"-height", "2.6",
		"-rear-wheel-radius", "0.75",
		"-front-wheel-radius", "0.58",
		"-spokes", "14",
		"-lanterns=true",
		"-luggage=true",
		"-segments", "20",
		"-body-color", "#9e1f1b",
		"-trim-color", "#d4a238",
		"-wood-color", "#6e4427",
		"-iron-color", "#282a2e",
		"-glass-color", "#22303c",
		"-light-color", "#ffbe55",
		"-seed", "7",
		"-json",
		"-o", outWestern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stagecoach western exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mstcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWestern ||
		doc.Preset != "western" || doc.Spokes != 14 || !doc.Lanterns || !doc.Luggage ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("stagecoach not grounded: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outWestern)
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

	// Plain text runs for remaining presets.
	for _, preset := range []string{"royal", "gothic", "armored", "mail"} {
		outPath := filepath.Join(dir, preset+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "stagecoach",
			"-preset", preset,
			"-lanterns=false",
			"-luggage=false",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh stagecoach %s exit %d, stderr=%s", preset, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "preset="+preset) || !strings.Contains(stdout.String(), "lanterns=false") {
			t.Fatalf("unexpected plain stdout for %s: %q", preset, stdout.String())
		}
	}
}

func TestMeshStagecoachCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "stagecoach"},
		{"gen", "mesh", "stagecoach", "extra.glb", "-o", outPath},
		{"gen", "mesh", "stagecoach", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "stagecoach", "-length", "1.0", "-o", outPath},
		{"gen", "mesh", "stagecoach", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "stagecoach", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "stagecoach", "-rear-wheel-radius", "0.1", "-o", outPath},
		{"gen", "mesh", "stagecoach", "-front-wheel-radius", "2.0", "-o", outPath},
		{"gen", "mesh", "stagecoach", "-spokes", "3", "-o", outPath},
		{"gen", "mesh", "stagecoach", "-segments", "6", "-o", outPath},
		{"gen", "mesh", "stagecoach", "-segments", "64", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "stagecoach", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
