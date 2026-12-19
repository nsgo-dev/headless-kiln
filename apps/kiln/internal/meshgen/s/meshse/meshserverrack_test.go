package meshse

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

func TestMeshServerrackCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDC := filepath.Join(dir, "datacenter.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshserverrack",
		"-preset", "datacenter",
		"-units", "42",
		"-door-open", "45",
		"-cables=true",
		"-segments", "16",
		"-chassis-color", "#1d2026",
		"-metal-color", "#b0b8c4",
		"-glass-color", "#5a88aa",
		"-led-a-color", "#28e868",
		"-led-b-color", "#2c9cff",
		"-seed", "7",
		"-json",
		"-o", outDC,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshserverrack datacenter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msvrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshserverrack" || doc.Output != outDC ||
		doc.Preset != "datacenter" || doc.Units != 42 || doc.DoorOpen != 45 ||
		!doc.Cables || doc.Segments != 16 || doc.Submeshes < 5 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-doc.Height) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v height=%v", doc.BoundsMin, doc.BoundsMax, doc.Height)
	}

	data, err := os.ReadFile(outDC)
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

	// Plain text run for quantum preset without cables.
	outQuantum := filepath.Join(dir, "quantum.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshserverrack",
		"-preset", "quantum",
		"-height", "2.30",
		"-cables=false",
		"-o", outQuantum,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshserverrack quantum exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outQuantum) || !strings.Contains(stdout.String(), "preset=quantum") || !strings.Contains(stdout.String(), "cables=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshServerrackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshserverrack"},
		{"meshserverrack", "extra.glb", "-o", outPath},
		{"meshserverrack", "-preset", "unknown", "-o", outPath},
		{"meshserverrack", "-width", "-1", "-o", outPath},
		{"meshserverrack", "-depth", "-0.5", "-o", outPath},
		{"meshserverrack", "-height", "-2", "-o", outPath},
		{"meshserverrack", "-units", "3", "-o", outPath},
		{"meshserverrack", "-units", "49", "-o", outPath},
		{"meshserverrack", "-door-open", "-10", "-o", outPath},
		{"meshserverrack", "-door-open", "140", "-o", outPath},
		{"meshserverrack", "-segments", "5", "-o", outPath},
		{"meshserverrack", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshserverrack", "-chassis-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad chassis-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
