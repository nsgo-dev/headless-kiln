package meshcau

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

func TestMeshCauldronCLIAllStylesJSON(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authorcore.CauldronStyleNames() {
		t.Run(style, func(t *testing.T) {
			out := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cauldron",
				"-style", style,
				"-o", out,
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("exit=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
			}

			var doc mcldResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Bytes == 0 {
				t.Fatalf("empty output stats: %+v", doc)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("not grounded at Y=0: boundsMin=%v", doc.Bounds.Min)
			}
			if !doc.Liquid || !doc.Glow || doc.Bubbles == 0 {
				t.Fatalf("expected liquid+glow+bubbles, got %+v", doc)
			}

			raw, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			gdoc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(gdoc.Meshes) == 0 {
				t.Fatalf("expected glTF meshes in %s", out)
			}
		})
	}
}

func TestMeshCauldronCLILiquidGlowAndColorFlags(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "cauldron",
		"-style", "alchemy",
		"-radius", "0.45",
		"-height", "0.70",
		"-segments", "24",
		"-liquid=false",
		"-glow=false",
		"-body-color", "#1f2328",
		"-liquid-color", "#00ff88",
		"-trim-color", "#d4a843",
		"-seed", "7",
		"-o", out,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "generated alchemy cauldron") || !strings.Contains(stdout.String(), "liquid=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("output file missing: %v", err)
	}
}

func TestMeshCauldronCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing-output", []string{"gen", "mesh", "cauldron"}},
		{"bad-ext", []string{"gen", "mesh", "cauldron", "-o", filepath.Join(dir, "bad.obj")}},
		{"positional-arg", []string{"gen", "mesh", "cauldron", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad-style", []string{"gen", "mesh", "cauldron", "-style", "invalid", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive-height", []string{"gen", "mesh", "cauldron", "-height", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"bad-color", []string{"gen", "mesh", "cauldron", "-body-color", "nope", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(append(tc.args, "-json"), strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("exit=%d want ExitUsage (%d); stderr=%q stdout=%q", code, ExitUsage, stderr.String(), stdout.String())
			}
			var env clikit.Result
			if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
				t.Fatalf("expected valid JSON error envelope: %v\nraw: %s", err, stdout.String())
			}
			if env.OK || env.Error == "" {
				t.Fatalf("expected ok=false with error message, got %+v", env)
			}
		})
	}
}
