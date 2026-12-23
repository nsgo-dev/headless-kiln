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

func TestMeshSnowplowCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHighway := filepath.Join(dir, "highway.glb")

	// JSON run for municipal highway dump-truck snowplow.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "snowplow",
		"-preset", "highway",
		"-length", "8.4",
		"-width", "2.7",
		"-height", "3.4",
		"-blade-width", "3.6",
		"-blade-angle", "20",
		"-blade-lift", "0.25",
		"-segments", "16",
		"-paint-color", "#ea580c",
		"-blade-color", "#f59e0b",
		"-steel-color", "#475569",
		"-tire-color", "#1d2024",
		"-glass-color", "#172636",
		"-light-color", "#ff9914",
		"-seed", "7",
		"-json",
		"-o", outHighway,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh snowplow highway exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msnpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHighway ||
		doc.Preset != "highway" || doc.Segments != 16 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outHighway)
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

	// Plain text run for Alpine snowcat groomer.
	outSnowcat := filepath.Join(dir, "snowcat.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "snowplow",
		"-preset", "snowcat",
		"-o", outSnowcat,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh snowplow snowcat exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSnowcat) || !strings.Contains(stdout.String(), "preset=snowcat") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSnowplowCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "snowplow"},
		{"gen", "mesh", "snowplow", "extra.glb", "-o", outPath},
		{"gen", "mesh", "snowplow", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "snowplow", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "snowplow", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "snowplow", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "snowplow", "-blade-width", "-1", "-o", outPath},
		{"gen", "mesh", "snowplow", "-blade-angle", "60", "-o", outPath},
		{"gen", "mesh", "snowplow", "-blade-lift", "1.5", "-o", outPath},
		{"gen", "mesh", "snowplow", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "snowplow", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "snowplow", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
