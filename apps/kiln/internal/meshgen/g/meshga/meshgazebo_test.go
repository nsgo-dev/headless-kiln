package meshga

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshGazeboCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVictorian := filepath.Join(dir, "victorian_gazebo.glb")

	// JSON victorian run with custom dimensions and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gazebo",
		"-style", "victorian",
		"-radius", "2.6",
		"-height", "4.5",
		"-sides", "8",
		"-body-color", "#f4f0ea",
		"-roof-color", "#45525c",
		"-floor-color", "#9b754f",
		"-json",
		"-o", outVictorian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gazebo victorian exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgzbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVictorian ||
		doc.Style != "victorian" || doc.Sides != 8 || !doc.Railings || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outVictorian)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material victorian gazebo GLB, got %d materials", len(g.Materials))
	}

	// Plain text pavilion run verifying style default sides=6 and -railings=false.
	outPavilion := filepath.Join(dir, "pavilion.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gazebo",
		"-style", "pavilion",
		"-railings=false",
		"-o", outPavilion,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gazebo pavilion exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPavilion) ||
		!strings.Contains(stdout.String(), "style=pavilion") ||
		!strings.Contains(stdout.String(), "sides=6") ||
		!strings.Contains(stdout.String(), "railings=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Verify remaining styles via CLI JSON output.
	for _, tc := range []struct {
		style         string
		expectedSides int
	}{
		{"rotunda", 8},
		{"pergola", 4},
		{"bandstand", 8},
	} {
		outPath := filepath.Join(dir, tc.style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "gazebo",
			"-style", tc.style,
			"-json",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh gazebo %s exit %d, stderr=%s", tc.style, code, stderr.String())
		}
		var res mgzbResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal %s json: %v", tc.style, err)
		}
		if res.Style != tc.style || res.Sides != tc.expectedSides || res.Triangles <= 0 {
			t.Fatalf("unexpected %s doc: %+v", tc.style, res)
		}
	}
}

func TestMeshGazeboCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "gazebo"}},
		{"extra positional arg", []string{"gen", "mesh", "gazebo", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "gazebo", "-style", "igloo", "-o", out}},
		{"radius too small", []string{"gen", "mesh", "gazebo", "-radius", "0.2", "-o", out}},
		{"height too large", []string{"gen", "mesh", "gazebo", "-height", "25", "-o", out}},
		{"sides too small", []string{"gen", "mesh", "gazebo", "-sides", "3", "-o", out}},
		{"sides too large", []string{"gen", "mesh", "gazebo", "-sides", "14", "-o", out}},
		{"bad body color", []string{"gen", "mesh", "gazebo", "-body-color", "nothex", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("expected non-zero exit for %s, got ExitOK (stdout=%s)", tc.name, stdout.String())
			}
		})
	}
}
