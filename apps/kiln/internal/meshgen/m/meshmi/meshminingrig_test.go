package meshmi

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

func TestMeshMiningrigCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBagger := filepath.Join(dir, "bucketwheel.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "miningrig",
		"-preset", "bucketwheel",
		"-length", "30",
		"-width", "10",
		"-height", "15",
		"-wheel-radius", "3.5",
		"-boom-angle", "18",
		"-buckets", "14",
		"-segments", "16",
		"-steel-color", "#4c5664",
		"-paint-color", "#e0a020",
		"-accent-color", "#f5cf28",
		"-track-color", "#262a30",
		"-glow-color", "#ffdd88",
		"-seed", "7",
		"-json",
		"-o", outBagger,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh miningrig bucketwheel exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmngResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBagger ||
		doc.Preset != "bucketwheel" || doc.Buckets != 14 || doc.Segments != 16 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outBagger)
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

	// Plain text run for headframe preset.
	outHeadframe := filepath.Join(dir, "headframe.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "miningrig",
		"-preset", "headframe",
		"-o", outHeadframe,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh miningrig headframe exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHeadframe) || !strings.Contains(stdout.String(), "preset=headframe") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMiningrigCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	for _, preset := range []string{"bucketwheel", "headframe", "drillrig", "scifi", "stampmill"} {
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "miningrig", "-preset", preset, "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("preset %s failed with exit %d: %s", preset, code, stderr.String())
		}
		var doc mmngResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("preset %s invalid json: %v", preset, err)
		}
		if !doc.OK || doc.Preset != preset || doc.Submeshes != 6 {
			t.Fatalf("preset %s unexpected doc: %+v", preset, doc)
		}
	}
}

func TestMeshMiningrigCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "miningrig"},
		{"gen", "mesh", "miningrig", "extra.glb", "-o", outPath},
		{"gen", "mesh", "miningrig", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "miningrig", "-length", "0", "-o", outPath},
		{"gen", "mesh", "miningrig", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "miningrig", "-height", "0", "-o", outPath},
		{"gen", "mesh", "miningrig", "-wheel-radius", "-1", "-o", outPath},
		{"gen", "mesh", "miningrig", "-boom-angle", "90", "-o", outPath},
		{"gen", "mesh", "miningrig", "-buckets", "2", "-o", outPath},
		{"gen", "mesh", "miningrig", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "miningrig", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "miningrig", "-steel-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad steel-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
