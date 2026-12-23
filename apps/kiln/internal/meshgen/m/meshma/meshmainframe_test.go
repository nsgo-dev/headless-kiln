package meshma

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

func TestMeshMainframeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outIBM := filepath.Join(dir, "ibm360.glb")

	// JSON run for IBM System/360 mainframe bank.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mainframe",
		"-preset", "ibm360",
		"-width", "3.0",
		"-depth", "1.1",
		"-height", "2.1",
		"-bays", "3",
		"-reels", "2",
		"-lights", "16",
		"-segments", "20",
		"-seed", "7",
		"-chassis-color", "#2255a4",
		"-accent-color", "#e8e2d2",
		"-metal-color", "#cfd4da",
		"-glass-color", "#88b4cc",
		"-led-a-color", "#ff3322",
		"-led-b-color", "#ffbf40",
		"-json",
		"-o", outIBM,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mainframe ibm360 exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmfrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outIBM ||
		doc.Preset != "ibm360" || doc.Bays != 3 || doc.Reels != 2 || doc.Lights != 16 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-2.1) > 0.08 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outIBM)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for DEC PDP-11 preset.
	outPDP := filepath.Join(dir, "pdp.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "mainframe",
		"-preset", "pdp",
		"-bays", "2",
		"-o", outPDP,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mainframe pdp exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPDP) || !strings.Contains(stdout.String(), "preset=pdp") || !strings.Contains(stdout.String(), "bays=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMainframeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mainframe"},
		{"gen", "mesh", "mainframe", "extra.glb", "-o", outPath},
		{"gen", "mesh", "mainframe", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "mainframe", "-width", "0", "-o", outPath},
		{"gen", "mesh", "mainframe", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "mainframe", "-height", "0", "-o", outPath},
		{"gen", "mesh", "mainframe", "-bays", "0", "-o", outPath},
		{"gen", "mesh", "mainframe", "-bays", "9", "-o", outPath},
		{"gen", "mesh", "mainframe", "-reels", "-1", "-o", outPath},
		{"gen", "mesh", "mainframe", "-reels", "9", "-o", outPath},
		{"gen", "mesh", "mainframe", "-lights", "-1", "-o", outPath},
		{"gen", "mesh", "mainframe", "-lights", "65", "-o", outPath},
		{"gen", "mesh", "mainframe", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "mainframe", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "mainframe", "-chassis-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad chassis-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
