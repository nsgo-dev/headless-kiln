package meshte

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTentCLIAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"aframe", "pavilion", "yurt", "stall", "tarp"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "tent",
				"-style", style,
				"-width", "2.8",
				"-depth", "3.4",
				"-height", "2.2",
				"-sag", "0.14",
				"-segments", "10",
				"-seed", "7",
				"-fabric-color", "#dcd0bc",
				"-wood-color", "#6b472d",
				"-stripe-color", "#922d24",
				"-out", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshtent %s failed (exit %d): stdout=%s stderr=%s", style, code, stdout.String(), stderr.String())
			}

			var res mtntResult
			if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
				t.Fatalf("unmarshal JSON stdout: %v\nraw: %s", err, stdout.String())
			}
			if !res.OK || res.Command != "gen" || res.Style != style {
				t.Fatalf("unexpected JSON result: %+v", res)
			}
			if res.Vertices <= 0 || res.Triangles <= 0 || len(res.Materials) < 3 {
				t.Fatalf("expected non-empty multi-material result, got %+v", res)
			}
			if res.Output != outPath || res.Format != "glb" {
				t.Fatalf("unexpected output metadata: output=%q format=%q", res.Output, res.Format)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			if _, err := gltf.Load(raw, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
		})
	}
}

func TestMeshTentCLIJSONSceneAndToggles(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "camp.json")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"gen", "mesh", "tent",
		"-style", "aframe",
		"-open-front=false",
		"-ropes=false",
		"-sag", "0.25",
		"-out", outJSON,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("meshtent json scene failed (exit %d): stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "aframe") || !strings.Contains(stdout.String(), "tris") {
		t.Errorf("unexpected human summary: %q", stdout.String())
	}
	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read json scene: %v", err)
	}
	var sceneDoc map[string]any
	if err := json.Unmarshal(data, &sceneDoc); err != nil {
		t.Fatalf("unmarshal scene json: %v", err)
	}
	if sceneDoc["style"] != "aframe" {
		t.Fatalf("scene json style = %v, want aframe", sceneDoc["style"])
	}
}

func TestMeshTentCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "tent.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "mesh", "tent", "-style", "aframe"}},
		{"bad ext", []string{"gen", "mesh", "tent", "-out", filepath.Join(dir, "tent.obj")}},
		{"positional arg", []string{"gen", "mesh", "tent", "extra", "-out", outPath}},
		{"bad style", []string{"gen", "mesh", "tent", "-style", "bunker", "-out", outPath}},
		{"non-positive width", []string{"gen", "mesh", "tent", "-width", "0", "-out", outPath}},
		{"sag out of range", []string{"gen", "mesh", "tent", "-sag", "0.5", "-out", outPath}},
		{"segments out of range", []string{"gen", "mesh", "tent", "-segments", "1", "-out", outPath}},
		{"bad fabric color", []string{"gen", "mesh", "tent", "-fabric-color", "red", "-out", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit = %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
