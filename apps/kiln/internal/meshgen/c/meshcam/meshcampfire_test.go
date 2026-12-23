package meshcam

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCampfireCLIAllStylesJSON(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authormeshcatapult.MeshCampfireStyles() {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "campfire",
				"-style", style,
				"-radius", "0.75",
				"-stones", "10",
				"-logs", "5",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh campfire -style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mcmpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc.Result)
			}
			if doc.Style != style || doc.Triangles == 0 || doc.Vertices == 0 || !doc.HasEmissive {
				t.Fatalf("unexpected report: %+v", doc.MeshCampfireReport)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output: %v", err)
			}
			if _, err := gltf.Load(raw, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", outPath, err)
			}
		})
	}
}

func TestMeshCampfireCLIUnlitAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "unlit.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "campfire",
		"-style", "brazier",
		"-lit=false",
		"-stone-color", "#666666",
		"-wood-color", "#553311",
		"-ember-color", "#ff6600",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen mesh campfire exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=brazier") || !strings.Contains(stdout.String(), "lit=false") {
		t.Errorf("unexpected text output: %s", stdout.String())
	}
}

func TestMeshCampfireCLIUsageAndValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	usageCases := [][]string{
		{"gen", "mesh", "campfire"},
		{"gen", "mesh", "campfire", "extra.glb", "-o", outPath},
		{"gen", "mesh", "campfire", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "campfire", "-stones", "2", "-o", outPath},
		{"gen", "mesh", "campfire", "-logs", "-1", "-o", outPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "campfire", "-style", "unknown", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid style exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("failure json decode: %v\nstdout=%s", err, stdout.String())
	}
	if env.OK || env.Error == "" {
		t.Errorf("expected ok=false with error message, got %+v", env)
	}
}
