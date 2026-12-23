package meshst

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshStageCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outConcert := filepath.Join(dir, "festival.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "stage",
		"-style", "concert",
		"-width", "10.5",
		"-depth", "6.8",
		"-height", "5.8",
		"-lit",
		"-deck-color", "#24262c",
		"-truss-color", "#c2cad2",
		"-glow-color", "#ffcc33",
		"-json",
		"-o", outConcert,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stage exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mstgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outConcert ||
		doc.Style != "concert" || !doc.Lit || doc.Materials != 3 ||
		doc.Vertices == 0 || doc.Triangles == 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Width != 10.5 || doc.Depth != 6.8 || doc.Height != 5.8 {
		t.Fatalf("unexpected dimensions: %+v", doc)
	}

	data, err := os.ReadFile(outConcert)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// Plain-text runs for all remaining styles, including -lit=false.
	for _, tc := range []struct {
		style string
		lit   string
	}{
		{"ring", "true"},
		{"medieval", "true"},
		{"podium", "false"},
		{"dj", "true"},
	} {
		out := filepath.Join(dir, tc.style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "stage",
			"-style", tc.style,
			"-lit=" + tc.lit,
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh stage %s exit %d, stderr=%s", tc.style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style="+tc.style) {
			t.Fatalf("unexpected plain stdout for %s: %q", tc.style, stdout.String())
		}
	}
}

func TestMeshStageCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "stage"},
		{"gen", "mesh", "stage", "extra.glb", "-o", outPath},
		{"gen", "mesh", "stage", "-style", "circus", "-o", outPath},
		{"gen", "mesh", "stage", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "stage", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "stage", "-height", "-3", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "stage", "-glow-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
