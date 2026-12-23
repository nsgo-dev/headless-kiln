package meshgr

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

func TestMeshGraveCLIAllStylesAndJSON(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authorcore.MeshGraveStyles() {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "grave",
				"-style", style,
				"-height", "1.4",
				"-width", "0.7",
				"-tilt", "8.5",
				"-wear", "0.3",
				"-mound",
				"-stone-color", "#6d726c",
				"-mound-color", "#3e3729",
				"-seed", "17",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh grave %s exit %d: stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mgrvResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style ||
				doc.Output != outPath || doc.Submeshes != 2 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected json report: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: minY=%v", style, doc.BoundsMin[1])
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s: %v", style, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != 2 {
				t.Fatalf("%s gltf meshes=%d materials=%d", style, len(parsed.Meshes), len(parsed.Materials))
			}
		})
	}
}

func TestMeshGraveCLITextOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "headstone.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "grave", "-o", outPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh grave exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=headstone") || !strings.Contains(stdout.String(), "1 submeshes") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshGraveCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "grave"}},
		{"extra positional", []string{"gen", "mesh", "grave", "extra.glb", "-o", outPath}},
		{"unknown style", []string{"gen", "mesh", "grave", "-style", "statue", "-o", outPath}},
		{"tilt out of range", []string{"gen", "mesh", "grave", "-tilt", "40", "-o", outPath}},
		{"wear out of range", []string{"gen", "mesh", "grave", "-wear", "1.5", "-o", outPath}},
		{"invalid stone color", []string{"gen", "mesh", "grave", "-stone-color", "nope", "-o", outPath}},
		{"invalid mound color", []string{"gen", "mesh", "grave", "-mound-color", "#zzzzzz", "-o", outPath}},
		{"non-positive height", []string{"gen", "mesh", "grave", "-height", "-1", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "grave", "-style", "bad", "-json", "-o", outPath}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage, got %d", code)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}
}
