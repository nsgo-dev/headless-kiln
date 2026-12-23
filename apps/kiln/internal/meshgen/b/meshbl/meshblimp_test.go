package meshbl

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBlimpCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStadium := filepath.Join(dir, "stadium.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "blimp",
		"-preset", "stadium",
		"-length", "26.0",
		"-radius", "4.5",
		"-fin-span", "4.8",
		"-prop-angle", "22.5",
		"-led-sign=true",
		"-segments", "24",
		"-hull-color", "#1f4e8c",
		"-stripe-color", "#e8b923",
		"-gondola-color", "#d6dce2",
		"-metal-color", "#adb5bd",
		"-light-color", "#ffcf38",
		"-seed", "7",
		"-json",
		"-o", outStadium,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh blimp stadium exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mblpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStadium ||
		doc.Preset != "stadium" || doc.Segments != 24 || !doc.LEDSign || !doc.HasEmissive ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outStadium)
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

	// Plain text run for survey preset with led-sign disabled.
	outSurvey := filepath.Join(dir, "survey.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "blimp",
		"-preset", "survey",
		"-led-sign=false",
		"-o", outSurvey,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh blimp survey exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSurvey) || !strings.Contains(stdout.String(), "preset=survey") || !strings.Contains(stdout.String(), "ledSign=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBlimpCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "blimp"},
		{"gen", "mesh", "blimp", "extra.glb", "-o", outPath},
		{"gen", "mesh", "blimp", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "blimp", "-length", "0", "-o", outPath},
		{"gen", "mesh", "blimp", "-length", "-5", "-o", outPath},
		{"gen", "mesh", "blimp", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "blimp", "-fin-span", "-1", "-o", outPath},
		{"gen", "mesh", "blimp", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "blimp", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "blimp", "-hull-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad hull-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
