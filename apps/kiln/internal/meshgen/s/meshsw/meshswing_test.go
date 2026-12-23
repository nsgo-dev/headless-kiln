package meshsw

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSwingCLIAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"park", "porch", "tire", "seesaw", "slide"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "swing",
				"-style", style,
				"-width", "3.6",
				"-height", "2.5",
				"-seats", "3",
				"-swing-angle", "15",
				"-frame-color", "#335544",
				"-seat-color", "#dd9922",
				"-o", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh swing %s failed (exit %d): stdout=%s stderr=%s", style, code, stdout.String(), stderr.String())
			}

			var res mswgResult
			if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
				t.Fatalf("unmarshal JSON stdout: %v\nraw: %s", err, stdout.String())
			}
			if !res.OK || res.Command != "gen" || res.Style != style {
				t.Fatalf("unexpected JSON result: %+v", res)
			}
			if res.Output != outPath || res.Vertices <= 0 || res.Triangles <= 0 || res.Submeshes != 3 {
				t.Fatalf("unexpected geometry summary: %+v", res)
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

func TestMeshSwingCLIHumanOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "park.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"gen", "mesh", "swing",
		"-style", "park",
		"-seats", "2",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen mesh swing failed (exit %d): stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=park") || !strings.Contains(stdout.String(), "tris=") {
		t.Errorf("unexpected human summary: %q", stdout.String())
	}
}

func TestMeshSwingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "swing.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing o", []string{"gen", "mesh", "swing", "-style", "park"}},
		{"positional arg", []string{"gen", "mesh", "swing", "extra", "-o", outPath}},
		{"bad style", []string{"gen", "mesh", "swing", "-style", "trampoline", "-o", outPath}},
		{"non-positive width", []string{"gen", "mesh", "swing", "-width", "0", "-o", outPath}},
		{"non-positive height", []string{"gen", "mesh", "swing", "-height", "-2", "-o", outPath}},
		{"seats too high", []string{"gen", "mesh", "swing", "-seats", "5", "-o", outPath}},
		{"seats too low", []string{"gen", "mesh", "swing", "-seats", "0", "-o", outPath}},
		{"angle out of range", []string{"gen", "mesh", "swing", "-swing-angle", "50", "-o", outPath}},
		{"bad frame color", []string{"gen", "mesh", "swing", "-frame-color", "blue", "-o", outPath}},
		{"bad seat color", []string{"gen", "mesh", "swing", "-seat-color", "#123", "-o", outPath}},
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
