package meshz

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

func TestMeshZeppelinCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTrans := filepath.Join(dir, "transatlantic.glb")

	// JSON run for 1930s transatlantic rigid zeppelin.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "zeppelin",
		"-preset", "transatlantic",
		"-length", "52",
		"-radius", "7.2",
		"-fin-span", "6.8",
		"-engines", "4",
		"-ribs", "16",
		"-prop-angle", "30",
		"-segments", "24",
		"-hull-color", "#d2d8de",
		"-stripe-color", "#9e2424",
		"-gondola-color", "#48525e",
		"-metal-color", "#bcc4cc",
		"-light-color", "#ffe098",
		"-seed", "7",
		"-json",
		"-o", outTrans,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh zeppelin transatlantic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mzplResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTrans ||
		doc.Preset != "transatlantic" || doc.Engines != 4 || doc.Ribs != 16 ||
		doc.Segments != 24 || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outTrans)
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

	// Plain text run for cyberpunk neon holographic blimp.
	outCyber := filepath.Join(dir, "cyberpunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "zeppelin",
		"-preset", "cyberpunk",
		"-engines", "2",
		"-o", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh zeppelin cyberpunk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCyber) || !strings.Contains(stdout.String(), "preset=cyberpunk") || !strings.Contains(stdout.String(), "engines=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshZeppelinCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "zeppelin"},
		{"gen", "mesh", "zeppelin", "extra.glb", "-o", outPath},
		{"gen", "mesh", "zeppelin", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "zeppelin", "-length", "0", "-o", outPath},
		{"gen", "mesh", "zeppelin", "-radius", "-1", "-o", outPath},
		{"gen", "mesh", "zeppelin", "-fin-span", "0", "-o", outPath},
		{"gen", "mesh", "zeppelin", "-engines", "9", "-o", outPath},
		{"gen", "mesh", "zeppelin", "-ribs", "3", "-o", outPath},
		{"gen", "mesh", "zeppelin", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "zeppelin", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "zeppelin", "-hull-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad hull-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
