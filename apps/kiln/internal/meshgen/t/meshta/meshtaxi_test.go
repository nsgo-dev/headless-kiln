package meshta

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

func TestMeshTaxiCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outNYC := filepath.Join(dir, "nyc_cab.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "taxi",
		"-preset", "nyc",
		"-length", "4.75",
		"-width", "1.90",
		"-height", "1.58",
		"-wheel-radius", "0.34",
		"-roof-sign=true",
		"-checkered=true",
		"-segments", "20",
		"-paint-color", "#f5b800",
		"-trim-color", "#181a1e",
		"-chrome-color", "#d6dce2",
		"-tire-color", "#1c1d20",
		"-light-color", "#ffe270",
		"-seed", "7",
		"-json",
		"-o", outNYC,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh taxi nyc exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtaxResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outNYC ||
		doc.Preset != "nyc" || doc.Segments != 20 || !doc.RoofSign || !doc.Checkered ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded taxi at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outNYC)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for tuktuk without roof sign.
	outTukTuk := filepath.Join(dir, "tuktuk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "taxi",
		"-preset", "tuktuk",
		"-roof-sign=false",
		"-checkered=false",
		"-o", outTukTuk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh taxi tuktuk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTukTuk) ||
		!strings.Contains(stdout.String(), "preset=tuktuk") ||
		!strings.Contains(stdout.String(), "roofSign=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTaxiCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "taxi"},
		{"gen", "mesh", "taxi", "extra.glb", "-o", outPath},
		{"gen", "mesh", "taxi", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "taxi", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "taxi", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "taxi", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "taxi", "-wheel-radius", "-0.1", "-o", outPath},
		{"gen", "mesh", "taxi", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "taxi", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "taxi", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
