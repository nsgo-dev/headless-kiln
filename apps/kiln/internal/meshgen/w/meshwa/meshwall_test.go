package meshwa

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

func TestMeshWallCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "doorway.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "wall",
		"-style", "doorway",
		"-width", "4.0",
		"-height", "3.0",
		"-thickness", "0.3",
		"-trim",
		"-uv-scale", "1.0",
		"-color", "#b8b0a4",
		"-trim-color", "#5a4a3c",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwall exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwllResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.Style != "doorway" || !doc.Trim || doc.Submeshes != 2 || doc.Triangles <= 12 {
		t.Fatalf("unexpected doorway report: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 || math.Abs(doc.BoundsMax[1]-3.0) > 1e-5 {
		t.Fatalf("unexpected Y bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gdoc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s) failed: %v", outPath, err)
	}
	if len(gdoc.Materials) != 2 {
		t.Fatalf("expected 2 materials in GLB, got %d", len(gdoc.Materials))
	}

	// Plain text output (non-JSON) for corner style.
	cornerOut := filepath.Join(dir, "corner.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "wall",
		"-style", "corner",
		"-o", cornerOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwall corner exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=corner") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestMeshWallCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "wall", "-style", "solid"}},
		{"extra positional arg", []string{"gen", "mesh", "wall", "extra.glb", "-o", outPath}},
		{"unknown style", []string{"gen", "mesh", "wall", "-style", "octagon", "-o", outPath}},
		{"non-positive width", []string{"gen", "mesh", "wall", "-width", "0", "-o", outPath}},
		{"opening wider than wall", []string{"gen", "mesh", "wall", "-style", "doorway", "-width", "2.0", "-opening-width", "2.5", "-o", outPath}},
		{"bad color", []string{"gen", "mesh", "wall", "-color", "notacolor", "-o", outPath}},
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
