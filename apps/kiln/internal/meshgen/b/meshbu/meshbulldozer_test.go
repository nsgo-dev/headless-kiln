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

func TestMeshBulldozerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCrawler := filepath.Join(dir, "crawler.glb")

	// JSON run for crawler preset with custom colors and blade lift.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bulldozer",
		"-preset", "crawler",
		"-length", "5.6",
		"-width", "2.9",
		"-height", "3.2",
		"-blade-width", "3.8",
		"-blade-height", "1.45",
		"-blade-lift", "0.35",
		"-ripper=true",
		"-segments", "20",
		"-paint-color", "#e2a814",
		"-track-color", "#25282d",
		"-steel-color", "#4a515b",
		"-glass-color", "#355568",
		"-light-color", "#ffaa22",
		"-seed", "7",
		"-json",
		"-o", outCrawler,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bulldozer crawler exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbldResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCrawler ||
		doc.Preset != "crawler" || doc.Segments != 20 || !doc.Ripper ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCrawler)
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

	// Plain text run for wheeled preset without ripper.
	outWheeled := filepath.Join(dir, "wheeled.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bulldozer",
		"-preset", "wheeled",
		"-ripper=false",
		"-o", outWheeled,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bulldozer wheeled exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWheeled) || !strings.Contains(stdout.String(), "preset=wheeled") || !strings.Contains(stdout.String(), "ripper=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBulldozerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bulldozer"},
		{"gen", "mesh", "bulldozer", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-blade-width", "-1", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-blade-height", "-1", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-blade-lift", "-0.1", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-blade-lift", "5.0", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "bulldozer", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "bulldozer", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
