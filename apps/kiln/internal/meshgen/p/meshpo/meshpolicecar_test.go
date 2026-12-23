package meshpo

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

func TestMeshPolicecarCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCruiser := filepath.Join(dir, "cruiser.glb")

	// JSON run for classic black-and-white patrol cruiser.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "policecar",
		"-preset", "cruiser",
		"-length", "5.20",
		"-width", "1.98",
		"-height", "1.60",
		"-wheel-radius", "0.36",
		"-push-bar=true",
		"-antennas", "2",
		"-segments", "24",
		"-primary-color", "#14161a",
		"-secondary-color", "#f0f2f5",
		"-trim-color", "#30363e",
		"-tire-color", "#16171a",
		"-red-light-color", "#ff2026",
		"-blue-light-color", "#1a6eff",
		"-seed", "7",
		"-json",
		"-o", outCruiser,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh policecar cruiser exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpcrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCruiser ||
		doc.Preset != "cruiser" || doc.Segments != 24 || !doc.PushBar || doc.Antennas != 2 ||
		doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected grounding: min=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCruiser)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 8 {
		t.Fatalf("expected 8 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for cyberpunk spinner without push-bar.
	outSpinner := filepath.Join(dir, "spinner.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "policecar",
		"-preset", "spinner",
		"-push-bar=false",
		"-antennas", "1",
		"-o", outSpinner,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh policecar spinner exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSpinner) || !strings.Contains(stdout.String(), "preset=spinner") || !strings.Contains(stdout.String(), "pushBar=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPolicecarCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "policecar"},
		{"gen", "mesh", "policecar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "policecar", "-preset", "tank", "-o", outPath},
		{"gen", "mesh", "policecar", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "policecar", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "policecar", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "policecar", "-wheel-radius", "-0.1", "-o", outPath},
		{"gen", "mesh", "policecar", "-antennas", "-1", "-o", outPath},
		{"gen", "mesh", "policecar", "-antennas", "7", "-o", outPath},
		{"gen", "mesh", "policecar", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "policecar", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "policecar", "-primary-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad primary-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
