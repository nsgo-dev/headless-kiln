package meshsc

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

func TestMeshScaffoldingCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "steel-scaffolding.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "scaffolding",
		"-style", "steel",
		"-bays", "3",
		"-floors", "2",
		"-bay-width", "2.4",
		"-depth", "1.3",
		"-floor-height", "2.1",
		"-ladder",
		"-rails",
		"-frame-color", "#7c858e",
		"-plank-color", "#a58255",
		"-seed", "7",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh scaffolding exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mscfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "steel" || doc.Bays != 3 || doc.Floors != 2 ||
		!doc.Ladder || !doc.Rails || doc.Seed != 7 ||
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
	if len(gdoc.Materials) != 3 {
		t.Fatalf("expected 3 materials, got %d", len(gdoc.Materials))
	}

	// Plain text run with rolling tower style and -ladder=false.
	outPlain := filepath.Join(dir, "rolling.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "scaffolding",
		"-style", "rolling",
		"-bays", "1",
		"-floors", "2",
		"-ladder=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh scaffolding plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "rolling") ||
		!strings.Contains(stdout.String(), "ladder=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshScaffoldingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "scaffolding"},
		{"gen", "mesh", "scaffolding", "extra.glb", "-o", outPath},
		{"gen", "mesh", "scaffolding", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "scaffolding", "-bays", "0", "-o", outPath},
		{"gen", "mesh", "scaffolding", "-bays", "7", "-o", outPath},
		{"gen", "mesh", "scaffolding", "-floors", "0", "-o", outPath},
		{"gen", "mesh", "scaffolding", "-floors", "7", "-o", outPath},
		{"gen", "mesh", "scaffolding", "-bay-width", "0", "-o", outPath},
		{"gen", "mesh", "scaffolding", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "scaffolding", "-floor-height", "0", "-o", outPath},
		{"gen", "mesh", "scaffolding", "-frame-color", "bad", "-o", outPath},
		{"gen", "mesh", "scaffolding", "-plank-color", "#zzzzzz", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
