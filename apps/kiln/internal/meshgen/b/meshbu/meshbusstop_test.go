package meshbu

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBusstopCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCyber := filepath.Join(dir, "cyber_stop.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "busstop",
		"-style", "cyberpunk",
		"-width", "3.8",
		"-depth", "1.7",
		"-height", "2.6",
		"-bench=true",
		"-lit=true",
		"-frame-color", "#1a202c",
		"-roof-color", "#2d3748",
		"-glow-color", "#00ffcc",
		"-seed", "7",
		"-json",
		"-o", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh busstop exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCyber ||
		doc.Style != "cyberpunk" || !doc.Bench || !doc.Lit ||
		doc.FrameColor != "#1a202c" || doc.RoofColor != "#2d3748" || doc.GlowColor != "#00ffcc" ||
		doc.Seed != 7 || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin[1])
	}

	raw, err := os.ReadFile(outCyber)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 glTF materials, got %d", len(g.Materials))
	}

	// Plain text run with default modern style and toggles disabled.
	outModern := filepath.Join(dir, "modern_stop.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "busstop",
		"-bench=false",
		"-lit=false",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh busstop plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outModern) ||
		!strings.Contains(stdout.String(), "style=modern") ||
		!strings.Contains(stdout.String(), "bench=false") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBusstopCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "busstop"},
		{"gen", "mesh", "busstop", "extra.glb", "-o", outPath},
		{"gen", "mesh", "busstop", "-style", "monorail", "-o", outPath},
		{"gen", "mesh", "busstop", "-width", "0", "-o", outPath},
		{"gen", "mesh", "busstop", "-depth", "-1.2", "-o", outPath},
		{"gen", "mesh", "busstop", "-height", "-2.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	for _, badFlag := range [][]string{
		{"gen", "mesh", "busstop", "-frame-color", "nothex", "-o", outPath},
		{"gen", "mesh", "busstop", "-roof-color", "#12345", "-o", outPath},
		{"gen", "mesh", "busstop", "-glow-color", "#gggggg", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(badFlag, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", badFlag, code, ExitFailed, stderr.String())
		}
	}
}
