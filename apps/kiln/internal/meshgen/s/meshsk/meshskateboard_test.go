package meshsk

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

func TestMeshSkateboardCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStreet := filepath.Join(dir, "street.glb")

	// JSON run for classic street popsicle skateboard.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "skateboard",
		"-preset", "street",
		"-length", "0.82",
		"-width", "0.21",
		"-kick-angle", "19",
		"-wheel-radius", "0.028",
		"-truck-height", "0.056",
		"-segments", "24",
		"-deck-color", "#d6a365",
		"-grip-color", "#1c1e21",
		"-truck-color", "#c4c9cf",
		"-wheel-color", "#f0ece1",
		"-accent-color", "#d93829",
		"-seed", "7",
		"-json",
		"-o", outStreet,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh skateboard street exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mskbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStreet ||
		doc.Preset != "street" || doc.Segments != 24 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outStreet)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for hoverboard preset.
	outHover := filepath.Join(dir, "hoverboard.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "skateboard",
		"-preset", "hoverboard",
		"-o", outHover,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh skateboard hoverboard exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHover) || !strings.Contains(stdout.String(), "preset=hoverboard") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSkateboardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "skateboard"},
		{"gen", "mesh", "skateboard", "extra.glb", "-o", outPath},
		{"gen", "mesh", "skateboard", "-preset", "snowboard", "-o", outPath},
		{"gen", "mesh", "skateboard", "-length", "0.10", "-o", outPath},
		{"gen", "mesh", "skateboard", "-width", "0.05", "-o", outPath},
		{"gen", "mesh", "skateboard", "-thickness", "0.50", "-o", outPath},
		{"gen", "mesh", "skateboard", "-kick-angle", "60", "-o", outPath},
		{"gen", "mesh", "skateboard", "-wheel-radius", "0.005", "-o", outPath},
		{"gen", "mesh", "skateboard", "-truck-height", "0.50", "-o", outPath},
		{"gen", "mesh", "skateboard", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "skateboard", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "skateboard", "-deck-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad deck-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
