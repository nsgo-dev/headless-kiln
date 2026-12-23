package meshsa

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

func TestMeshSaxophoneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlto := filepath.Join(dir, "alto.glb")

	// JSON run for alto saxophone on folding tripod stand.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "saxophone",
		"-preset", "alto",
		"-scale", "1.1",
		"-bell-radius", "1.05",
		"-keys=true",
		"-stand=true",
		"-segments", "20",
		"-brass-color", "#d8aa38",
		"-pearl-color", "#f2efe6",
		"-mouthpiece-color", "#16161a",
		"-cork-color", "#c69862",
		"-stand-color", "#222428",
		"-seed", "7",
		"-json",
		"-o", outAlto,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh saxophone alto exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msaxResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outAlto ||
		doc.Preset != "alto" || doc.Segments != 20 || !doc.Keys || !doc.Stand ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin.Y: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outAlto)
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

	// Plain text run for baritone without stand.
	outBari := filepath.Join(dir, "baritone.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "saxophone",
		"-preset", "baritone",
		"-stand=false",
		"-o", outBari,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh saxophone baritone exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBari) || !strings.Contains(stdout.String(), "preset=baritone") || !strings.Contains(stdout.String(), "stand=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSaxophoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "saxophone"},
		{"gen", "mesh", "saxophone", "extra.glb", "-o", outPath},
		{"gen", "mesh", "saxophone", "-preset", "clarinet", "-o", outPath},
		{"gen", "mesh", "saxophone", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "saxophone", "-scale", "-1", "-o", outPath},
		{"gen", "mesh", "saxophone", "-bell-radius", "0", "-o", outPath},
		{"gen", "mesh", "saxophone", "-bell-radius", "-0.5", "-o", outPath},
		{"gen", "mesh", "saxophone", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "saxophone", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "saxophone", "-brass-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad brass-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
