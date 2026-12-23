package meshan

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshAnvilCLIAllStylesJSON(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authormeshbathtub.MeshAnvilStyles() {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, "anvil-"+style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "anvil",
				"-style", style,
				"-hammer",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh anvil %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK        bool       `json:"ok"`
				Command   string     `json:"command"`
				Output    string     `json:"output"`
				Style     string     `json:"style"`
				Hammer    bool       `json:"hammer"`
				Vertices  int        `json:"vertices"`
				Triangles int        `json:"triangles"`
				Bytes     int        `json:"bytes"`
				BoundsMin [3]float64 `json:"boundsMin"`
				BoundsMax [3]float64 `json:"boundsMax"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != style || !doc.Hammer || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected report: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("not grounded at Y=0: BoundsMin=%v", doc.BoundsMin)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output GLB: %v", err)
			}
			if len(raw) != doc.Bytes {
				t.Fatalf("file size %d != json bytes %d", len(raw), doc.Bytes)
			}
			if _, err := gltf.Load(raw, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
		})
	}
}

func TestMeshAnvilCLITextAndStand(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "dwarven-stand.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "anvil",
		"-style", "dwarven",
		"-stand",
		"-length", "0.85",
		"-height", "0.90",
		"-iron-color", "#2d3138",
		"-face-color", "#cfd6df",
		"-wood-color", "#5a3b22",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "style=dwarven") || !strings.Contains(stdout.String(), "stand=true") {
		t.Fatalf("unexpected stdout: %s", stdout.String())
	}
}

func TestMeshAnvilCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_output", []string{"gen", "mesh", "anvil"}},
		{"extra_positional", []string{"gen", "mesh", "anvil", "extra.glb", "-o", outPath}},
		{"bad_style", []string{"gen", "mesh", "anvil", "-style", "unknown", "-o", outPath}},
		{"bad_length", []string{"gen", "mesh", "anvil", "-length", "-1", "-o", outPath}},
		{"bad_height", []string{"gen", "mesh", "anvil", "-height", "-0.5", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
