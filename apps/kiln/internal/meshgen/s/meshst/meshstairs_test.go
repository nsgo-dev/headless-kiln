package meshst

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

func TestMeshStairsCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "spiral-stairs.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "stairs",
		"-layout", "spiral",
		"-steps", "16",
		"-width", "1.4",
		"-height", "4.0",
		"-spiral-deg", "270",
		"-railings",
		"-base-color", "#a09b92",
		"-rail-color", "#2f343a",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stairs exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mstrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Layout != "spiral" || doc.Steps != 16 || !doc.Solid || !doc.Railings ||
		doc.Vertices == 0 || doc.Triangles == 0 ||
		math.Abs(doc.StepRise-0.25) > 1e-6 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(gdoc.Materials) != 2 {
		t.Fatalf("expected 2 materials (stairs + railing), got %d", len(gdoc.Materials))
	}

	// Plain text run with floating treads (-solid=false).
	outPlain := filepath.Join(dir, "lturn.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "stairs",
		"-layout", "l-turn",
		"-steps", "10",
		"-solid=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stairs plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "l-turn") ||
		!strings.Contains(stdout.String(), "solid=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshStairsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "stairs"},
		{"gen", "mesh", "stairs", "extra.glb", "-o", outPath},
		{"gen", "mesh", "stairs", "-layout", "bogus", "-o", outPath},
		{"gen", "mesh", "stairs", "-steps", "1", "-o", outPath},
		{"gen", "mesh", "stairs", "-width", "0", "-o", outPath},
		{"gen", "mesh", "stairs", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "stairs", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "stairs", "-layout", "spiral", "-spiral-deg", "0", "-o", outPath},
		{"gen", "mesh", "stairs", "-base-color", "bad", "-o", outPath},
		{"gen", "mesh", "stairs", "-rail-color", "#xyz123", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
