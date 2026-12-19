package meshcan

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

func TestMeshCanoeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBirch := filepath.Join(dir, "birchbark.glb")

	// JSON run for traditional birchbark woodland canoe.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshcanoe",
		"-preset", "birchbark",
		"-length", "5.0",
		"-beam", "0.90",
		"-depth", "0.38",
		"-rocker", "0.12",
		"-seats", "2",
		"-paddles", "2",
		"-segments", "28",
		"-hull-color", "#dfd3b8",
		"-gunwale-color", "#7a4f2b",
		"-seed", "7",
		"-json",
		"-o", outBirch,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcanoe birchbark exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcnoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshcanoe" || doc.Output != outBirch ||
		doc.Preset != "birchbark" || doc.Segments != 28 || doc.Seats != 2 || doc.Paddles != 2 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outBirch)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for Polynesian outrigger canoe with sail.
	outOutrigger := filepath.Join(dir, "outrigger.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshcanoe",
		"-preset", "outrigger",
		"-sail=true",
		"-paddles", "1",
		"-o", outOutrigger,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcanoe outrigger exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outOutrigger) || !strings.Contains(stdout.String(), "preset=outrigger") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCanoeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshcanoe"},
		{"meshcanoe", "extra.glb", "-o", outPath},
		{"meshcanoe", "-preset", "unknown", "-o", outPath},
		{"meshcanoe", "-length", "0", "-o", outPath},
		{"meshcanoe", "-beam", "-1", "-o", outPath},
		{"meshcanoe", "-depth", "0", "-o", outPath},
		{"meshcanoe", "-rocker", "-0.1", "-o", outPath},
		{"meshcanoe", "-seats", "5", "-o", outPath},
		{"meshcanoe", "-paddles", "-1", "-o", outPath},
		{"meshcanoe", "-segments", "7", "-o", outPath},
		{"meshcanoe", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshcanoe", "-hull-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad hull-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
