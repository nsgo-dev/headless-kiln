package meshst

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshStatueCLIAllStylesJSON(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authorcore.StatueStyleNames() {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "statue",
				"-style", style,
				"-height", "3.0",
				"-glow",
				"-wear", "0.25",
				"-seed", "7",
				"-statue-color", "#909498",
				"-plinth-color", "#4c5054",
				"-accent-color", "#40c8ff",
				"-o", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("exit %d, stderr: %s, stdout: %s", code, stderr.String(), stdout.String())
			}

			var doc msttResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: ok=%v cmd=%q", doc.OK, doc.Command)
			}
			if string(doc.Style) != style {
				t.Fatalf("style = %q, want %q", doc.Style, style)
			}
			if !doc.Plinth || !doc.Glow {
				t.Fatalf("expected plinth=true glow=true, got plinth=%v glow=%v", doc.Plinth, doc.Glow)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("expected grounded at Y=0, got minY=%.6f", doc.Bounds.Min[1])
			}
			if math.Abs(doc.Height-3.0) > 1e-3 {
				t.Fatalf("height = %.6f, want 3.0", doc.Height)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output GLB: %v", err)
			}
			loaded, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", outPath, err)
			}
			if len(loaded.Meshes) == 0 {
				t.Fatalf("expected meshes in loaded GLB")
			}
		})
	}
}

func TestMeshStatueCLITextAndNoPlinth(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bust_noplinth.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "statue",
		"-style", "bust",
		"-plinth=false",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "bust") || !strings.Contains(line, "plinth=false") {
		t.Fatalf("unexpected text output: %q", line)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected GLB file at %s: %v", outPath, err)
	}
}

func TestMeshStatueCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	goodOut := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "statue"}},
		{"bad ext", []string{"gen", "mesh", "statue", "-o", filepath.Join(dir, "out.obj")}},
		{"extra positional", []string{"gen", "mesh", "statue", "extra.glb", "-o", goodOut}},
		{"bad style", []string{"gen", "mesh", "statue", "-style", "griffin", "-o", goodOut}},
		{"bad height", []string{"gen", "mesh", "statue", "-height", "-2", "-o", goodOut}},
		{"bad wear", []string{"gen", "mesh", "statue", "-wear", "2.5", "-o", goodOut}},
		{"bad color", []string{"gen", "mesh", "statue", "-statue-color", "xyz", "-o", goodOut}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%q)", ExitUsage, code, stderr.String())
			}
		})
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "statue", "-style", "invalid", "-o", goodOut, "-json"}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage, got %d", code)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("expected JSON failure envelope: %v\n%s", err, stdout.String())
	}
	if env.OK || env.Command != "gen" || env.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", env)
	}
}
