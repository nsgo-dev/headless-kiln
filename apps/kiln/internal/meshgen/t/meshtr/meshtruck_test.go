package meshtr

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

func TestMeshTruckCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "dump-truck.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "truck",
		"-style", "dump",
		"-length", "7.5",
		"-bed-angle", "30",
		"-lit",
		"-body-color", "#e0a21c",
		"-trim-color", "#3a4046",
		"-wheel-color", "#1d2024",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh truck exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mthkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "dump" || math.Abs(doc.Length-7.5) > 1e-6 ||
		math.Abs(doc.BedAngle-30) > 1e-6 || !doc.Lit || !doc.HasEmissive ||
		doc.Vertices == 0 || doc.Triangles == 0 ||
		math.Abs(doc.BoundsMin[1]) > 1e-5 {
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
	if len(gdoc.Materials) != 7 {
		t.Fatalf("expected 7 materials, got %d", len(gdoc.Materials))
	}

	// Plain text run with fire engine style and -lit=false.
	outPlain := filepath.Join(dir, "fire-engine.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "truck",
		"-style", "fire",
		"-lit=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh truck plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "fire") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTruckCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "truck"},
		{"gen", "mesh", "truck", "extra.glb", "-o", outPath},
		{"gen", "mesh", "truck", "-style", "spaceship", "-o", outPath},
		{"gen", "mesh", "truck", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "truck", "-length", "1.0", "-o", outPath},
		{"gen", "mesh", "truck", "-bed-angle", "-5", "-o", outPath},
		{"gen", "mesh", "truck", "-bed-angle", "50", "-o", outPath},
		{"gen", "mesh", "truck", "-body-color", "bad", "-o", outPath},
		{"gen", "mesh", "truck", "-trim-color", "#zzzzzz", "-o", outPath},
		{"gen", "mesh", "truck", "-wheel-color", "#123", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
