package meshbe

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBedCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSciFi := filepath.Join(dir, "cryo_berth.glb")

	// JSON run for scifi berth with custom dimensions, 2 pillows, colors, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bed",
		"-style", "scifi",
		"-length", "2.2",
		"-width", "1.25",
		"-pillows", "2",
		"-blanket=true",
		"-frame-color", "#4b5563",
		"-sheet-color", "#e5e7eb",
		"-blanket-color", "#1d4ed8",
		"-seed", "11",
		"-json",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bed scifi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbedResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Style != "scifi" || doc.Pillows != 2 || !doc.Blanket ||
		doc.Vertices == 0 || doc.Triangles == 0 || doc.BoundsMin[1] != 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outSciFi)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) < 4 {
		t.Fatalf("expected >=4 materials on scifi berth, got %d", len(g.Materials))
	}

	// Plain text run for bunk bed with blanket disabled.
	outBunk := filepath.Join(dir, "barracks_bunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bed",
		"-style", "bunk",
		"-pillows", "1",
		"-blanket=false",
		"-o", outBunk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bed bunk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBunk) || !strings.Contains(stdout.String(), "style=bunk") || !strings.Contains(stdout.String(), "blanket=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBedCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bed.glb")

	cases := [][]string{
		{"gen", "mesh", "bed"},
		{"gen", "mesh", "bed", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bed", "-style", "futon", "-o", outPath},
		{"gen", "mesh", "bed", "-length", "0", "-o", outPath},
		{"gen", "mesh", "bed", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "bed", "-pillows", "3", "-o", outPath},
		{"gen", "mesh", "bed", "-pillows", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage; stderr=%s", args, code, stderr.String())
		}
	}

	// Invalid hex color fails with JSON error envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "bed", "-frame-color", "not-a-hex", "-json", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid color exit = %d, want ExitFailed", code)
	}
	var doc mbedResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Error == "" {
		t.Fatalf("expected failure JSON document, got %+v", doc)
	}
}
