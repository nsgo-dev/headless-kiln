package mesho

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

func TestMeshOilrigCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOffshore := filepath.Join(dir, "offshore.glb")

	// JSON run for offshore drilling platform.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "oilrig",
		"-preset", "offshore",
		"-length", "38",
		"-width", "28",
		"-deck-height", "18",
		"-derrick-height", "26",
		"-legs", "4",
		"-flare=true",
		"-helipad=true",
		"-segments", "14",
		"-steel-color", "#58636d",
		"-hull-color", "#b83228",
		"-deck-color", "#6b7278",
		"-warning-color", "#e8b21a",
		"-flame-color", "#ff6a18",
		"-seed", "7",
		"-json",
		"-o", outOffshore,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh oilrig offshore exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc moilResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outOffshore ||
		doc.Preset != "offshore" || doc.Legs != 4 || !doc.Flare || !doc.Helipad ||
		doc.Segments != 14 || doc.Submeshes != 5 || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] <= 30 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outOffshore)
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

	// -preset pumpjack forwards to gen mesh oilpumpjack -style classic, writing its bytes, and rejects the rig's own flags.
	outPumpjack := filepath.Join(dir, "pumpjack.glb")
	outClassic := filepath.Join(dir, "classic.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "oilrig",
		"-preset", "pumpjack",
		"-length", "8",
		"-o", outPumpjack,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh oilrig pumpjack exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPumpjack) || !strings.Contains(stdout.String(), "style=classic") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	if code := Run([]string{"gen", "mesh", "oilpumpjack", "-length", "8", "-o", outClassic}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh oilpumpjack exit %d, stderr=%s", code, stderr.String())
	}
	jack, err := os.ReadFile(outPumpjack)
	if err != nil {
		t.Fatal(err)
	}
	classic, err := os.ReadFile(outClassic)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(jack, classic) {
		t.Fatalf("gen mesh oilrig -preset pumpjack wrote %d bytes that differ from gen mesh oilpumpjack's %d", len(jack), len(classic))
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "oilrig", "-preset", "pumpjack", "-flare=false", "-o", outPumpjack}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("gen mesh oilrig -preset pumpjack -flare=false exit %d, want ExitUsage; stderr=%s", code, stderr.String())
	}
}

func TestMeshOilrigCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "oilrig"},
		{"gen", "mesh", "oilrig", "extra.glb", "-o", outPath},
		{"gen", "mesh", "oilrig", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "oilrig", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "oilrig", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "oilrig", "-deck-height", "-3", "-o", outPath},
		{"gen", "mesh", "oilrig", "-derrick-height", "-4", "-o", outPath},
		{"gen", "mesh", "oilrig", "-legs", "2", "-o", outPath},
		{"gen", "mesh", "oilrig", "-legs", "9", "-o", outPath},
		{"gen", "mesh", "oilrig", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "oilrig", "-segments", "33", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "oilrig", "-steel-color", "notacolor", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad steel-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
