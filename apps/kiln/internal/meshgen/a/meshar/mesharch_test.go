package meshar

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshArchCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTorii := filepath.Join(dir, "torii.glb")

	// JSON run with torii style and custom overrides.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "arch",
		"-style", "torii",
		"-span", "3.4",
		"-height", "4.5",
		"-depth", "0.9",
		"-segments", "16",
		"-body-color", "#d03020",
		"-trim-color", "#202226",
		"-seed", "3",
		"-json",
		"-o", outTorii,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh arch exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc marcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTorii ||
		doc.Style != "torii" || doc.Span != 3.4 || doc.Height != 4.5 ||
		doc.Depth != 0.9 || doc.Segments != 16 || doc.Submeshes != 2 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.BoundsMin[1] != 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outTorii)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials, got %d", len(g.Materials))
	}

	// Plain text run with default roman style.
	outRoman := filepath.Join(dir, "roman.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "arch",
		"-o", outRoman,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh arch roman exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRoman) || !strings.Contains(stdout.String(), "style=roman") || !strings.Contains(stdout.String(), "submeshes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshArchCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "arch"},
		{"gen", "mesh", "arch", "extra.glb", "-o", outPath},
		{"gen", "mesh", "arch", "-style", "baroque", "-o", outPath},
		{"gen", "mesh", "arch", "-span", "0", "-o", outPath},
		{"gen", "mesh", "arch", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "arch", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "arch", "-segments", "3", "-o", outPath},
		{"gen", "mesh", "arch", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "arch", "-body-color", "badhex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
