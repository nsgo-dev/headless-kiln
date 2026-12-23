package meshch

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshChandelierCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "gothic.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "chandelier",
		"-style", "gothic",
		"-radius", "1.1",
		"-drop", "1.6",
		"-lights", "10",
		"-tiers", "2",
		"-lit=true",
		"-frame-color", "#202228",
		"-candle-color", "#f4ecd8",
		"-glow-color", "#ff9933",
		"-seed", "7",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chandelier exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mchdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.Style != "gothic" || doc.Lights != 10 || doc.Tiers != 2 || !doc.Lit || doc.Submeshes != 3 || doc.Triangles == 0 {
		t.Fatalf("unexpected gothic report: %+v", doc)
	}
	if math.Abs(doc.BoundsMax[1]) > 1e-5 {
		t.Fatalf("expected ceiling mount at Y=0, got BoundsMax[1]=%v", doc.BoundsMax[1])
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gdoc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s) failed: %v", outPath, err)
	}
	if len(gdoc.Materials) != 3 {
		t.Fatalf("expected 3 materials in GLB, got %d", len(gdoc.Materials))
	}

	// Plain text output for grounded candelabra, unlit.
	candOut := filepath.Join(dir, "candelabra.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "chandelier",
		"-style", "candelabra",
		"-lights", "5",
		"-lit=false",
		"-o", candOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chandelier candelabra exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=candelabra") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestMeshChandelierCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "chandelier", "-style", "wheel"}},
		{"extra positional arg", []string{"gen", "mesh", "chandelier", "extra.glb", "-o", outPath}},
		{"unknown style", []string{"gen", "mesh", "chandelier", "-style", "baroque", "-o", outPath}},
		{"non-positive radius", []string{"gen", "mesh", "chandelier", "-radius", "0", "-o", outPath}},
		{"non-positive drop", []string{"gen", "mesh", "chandelier", "-drop", "-0.5", "-o", outPath}},
		{"lights out of range", []string{"gen", "mesh", "chandelier", "-lights", "20", "-o", outPath}},
		{"tiers out of range", []string{"gen", "mesh", "chandelier", "-tiers", "5", "-o", outPath}},
		{"bad frame color", []string{"gen", "mesh", "chandelier", "-frame-color", "brass", "-o", outPath}},
		{"bad glow color", []string{"gen", "mesh", "chandelier", "-glow-color", "#1234", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
