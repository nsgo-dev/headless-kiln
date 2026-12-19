package meshmi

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

func TestMeshMicroscopeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLab := filepath.Join(dir, "lab.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshmicroscope",
		"-preset", "lab",
		"-height", "0.40",
		"-scale", "1.25",
		"-objectives", "4",
		"-arm-angle", "10",
		"-slide=true",
		"-segments", "24",
		"-body-color", "#EEF2F6",
		"-metal-color", "#C8D0D8",
		"-stage-color", "#1E2228",
		"-glass-color", "#A8DCF4",
		"-light-color", "#FFF2D6",
		"-seed", "7",
		"-json",
		"-o", outLab,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmicroscope lab exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmcrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshmicroscope" || doc.Output != outLab ||
		doc.Preset != "lab" || doc.Objectives != 4 || !doc.Slide || doc.Segments != 24 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-0.50) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outLab)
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

	// Plain text run for scifi holo-microscope without slide.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshmicroscope",
		"-preset", "scifi",
		"-slide=false",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmicroscope scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "slide=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMicroscopeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshmicroscope"},
		{"meshmicroscope", "extra.glb", "-o", outPath},
		{"meshmicroscope", "-preset", "unknown", "-o", outPath},
		{"meshmicroscope", "-scale", "0", "-o", outPath},
		{"meshmicroscope", "-scale", "-1", "-o", outPath},
		{"meshmicroscope", "-height", "-0.5", "-o", outPath},
		{"meshmicroscope", "-objectives", "7", "-o", outPath},
		{"meshmicroscope", "-arm-angle", "45", "-o", outPath},
		{"meshmicroscope", "-segments", "7", "-o", outPath},
		{"meshmicroscope", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshmicroscope", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
