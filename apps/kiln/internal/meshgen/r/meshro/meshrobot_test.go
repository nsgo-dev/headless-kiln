package meshro

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshRobotCLIAllStylesAndJSON(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authormeshchair.MeshRobotStyles() {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "robot",
				"-style", style,
				"-seed", "19",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh robot %s exit %d: stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mrbtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			wantH := authormeshchair.DefaultMeshRobotHeight(style)
			if !doc.OK || doc.Command != "gen" || doc.Style != style ||
				doc.Output != outPath || doc.Submeshes != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 || !doc.Glow {
				t.Fatalf("unexpected json report: %+v", doc)
			}
			if math.Abs(doc.Height-wantH) > 1e-6 {
				t.Fatalf("%s height=%v, want %v", style, doc.Height, wantH)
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
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != 3 {
				t.Fatalf("%s gltf meshes=%d materials=%d", style, len(parsed.Meshes), len(parsed.Materials))
			}
		})
	}
}

func TestMeshRobotCLITextOutputAndOptions(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "helper.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "robot",
		"-style", "helper",
		"-height", "1.5",
		"-glow=false",
		"-body-color", "#d0dce8",
		"-joint-color", "#2b3038",
		"-glow-color", "#00ff88",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh robot exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=helper") || !strings.Contains(stdout.String(), "3 submeshes") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshRobotCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "robot"}},
		{"extra positional", []string{"gen", "mesh", "robot", "extra.glb", "-o", outPath}},
		{"unknown style", []string{"gen", "mesh", "robot", "-style", "android", "-o", outPath}},
		{"negative height", []string{"gen", "mesh", "robot", "-height", "-1", "-o", outPath}},
		{"invalid body color", []string{"gen", "mesh", "robot", "-body-color", "nope", "-o", outPath}},
		{"invalid joint color", []string{"gen", "mesh", "robot", "-joint-color", "#123", "-o", outPath}},
		{"invalid glow color", []string{"gen", "mesh", "robot", "-glow-color", "#gggggg", "-o", outPath}},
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
	if code := Run([]string{"gen", "mesh", "robot", "-style", "bad", "-json", "-o", outPath}, nil, &stdout, &stderr); code != ExitUsage {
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
