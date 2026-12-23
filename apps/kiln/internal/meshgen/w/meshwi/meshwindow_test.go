package meshwi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshWindowCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outArched := filepath.Join(dir, "arched_window.glb")

	// JSON arched window run with custom dimensions, panes, and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "window",
		"-style", "arched",
		"-width", "1.6",
		"-height", "2.0",
		"-depth", "0.24",
		"-panes-x", "3",
		"-panes-y", "2",
		"-frame-color", "#4a3828",
		"-glass-color", "#88c4e8",
		"-json",
		"-o", outArched,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh window exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwndResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outArched ||
		doc.Style != "arched" || doc.PanesX != 3 || doc.PanesY != 2 ||
		!doc.IncludeGlass || doc.Submeshes != 3 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outArched)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials (frame, sill, glass), got %d", len(g.Materials))
	}

	// Plain text industrial window with -glass=false.
	outNoGlass := filepath.Join(dir, "industrial_open.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "window",
		"-style", "industrial",
		"-panes-x", "3",
		"-panes-y", "3",
		"-glass=false",
		"-o", outNoGlass,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh window no-glass exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outNoGlass) ||
		!strings.Contains(stdout.String(), "style=industrial") ||
		!strings.Contains(stdout.String(), "glass=false") ||
		!strings.Contains(stdout.String(), "submeshes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	dataNoGlass, err := os.ReadFile(outNoGlass)
	if err != nil {
		t.Fatalf("read no-glass glb: %v", err)
	}
	gNoGlass, err := gltf.Load(dataNoGlass, nil)
	if err != nil {
		t.Fatalf("gltf.Load no-glass failed: %v", err)
	}
	if len(gNoGlass.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials without glass, got %d", len(gNoGlass.Materials))
	}
}

func TestMeshWindowCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "window"},
		{"gen", "mesh", "window", "extra.glb", "-o", outPath},
		{"gen", "mesh", "window", "-style", "bay", "-o", outPath},
		{"gen", "mesh", "window", "-width", "0", "-o", outPath},
		{"gen", "mesh", "window", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "window", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "window", "-panes-x", "0", "-o", outPath},
		{"gen", "mesh", "window", "-panes-x", "9", "-o", outPath},
		{"gen", "mesh", "window", "-panes-y", "0", "-o", outPath},
		{"gen", "mesh", "window", "-panes-y", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "window", "-frame-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad frame-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "window", "-glass-color", "#123", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad glass-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
