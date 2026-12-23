package meshbi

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

func TestMeshBikeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCycle := filepath.Join(dir, "lightcycle.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bike",
		"-style", "lightcycle",
		"-length", "2.30",
		"-lit=true",
		"-frame-color", "#141820",
		"-trim-color", "#c0c8d2",
		"-glow-color", "#38e8ff",
		"-json",
		"-o", outCycle,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bike lightcycle exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbikResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCycle ||
		doc.Style != "lightcycle" || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs((doc.BoundsMax[2]-doc.BoundsMin[2])-2.30) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCycle)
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

	// Plain text run for commuter bicycle with basket and unlit optics.
	outBike := filepath.Join(dir, "bicycle.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bike",
		"-style", "bicycle",
		"-basket=true",
		"-lit=false",
		"-o", outBike,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bike bicycle exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBike) || !strings.Contains(stdout.String(), "style=bicycle") || !strings.Contains(stdout.String(), "basket=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBikeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bike"},
		{"gen", "mesh", "bike", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bike", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "bike", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "bike", "-length", "0.2", "-o", outPath},
		{"gen", "mesh", "bike", "-length", "12", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "bike", "-frame-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad frame-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
