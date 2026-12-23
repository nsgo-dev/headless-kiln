package meshra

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

func TestMeshRadioCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCathedral := filepath.Join(dir, "cathedral.glb")

	// JSON run for 1930s wooden cathedral radio.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "radio",
		"-preset", "cathedral",
		"-width", "0.36",
		"-depth", "0.24",
		"-height", "0.44",
		"-knobs", "3",
		"-dial-glow", "1.4",
		"-segments", "24",
		"-body-color", "#5a3319",
		"-grille-color", "#8f7349",
		"-chrome-color", "#b89348",
		"-dial-color", "#ffb240",
		"-accent-color", "#261a14",
		"-seed", "7",
		"-json",
		"-o", outCathedral,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh radio cathedral exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mradResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCathedral ||
		doc.Preset != "cathedral" || doc.Knobs != 3 || doc.Segments != 24 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCathedral)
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

	// Plain text run for 1980s boombox with custom antenna length.
	outBoombox := filepath.Join(dir, "boombox.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "radio",
		"-preset", "boombox",
		"-antenna-length", "0.55",
		"-dial-glow", "0",
		"-o", outBoombox,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh radio boombox exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBoombox) || !strings.Contains(stdout.String(), "preset=boombox") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRadioCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "radio"},
		{"gen", "mesh", "radio", "extra.glb", "-o", outPath},
		{"gen", "mesh", "radio", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "radio", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "radio", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "radio", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "radio", "-antenna-length", "-0.2", "-o", outPath},
		{"gen", "mesh", "radio", "-knobs", "13", "-o", outPath},
		{"gen", "mesh", "radio", "-dial-glow", "-0.1", "-o", outPath},
		{"gen", "mesh", "radio", "-dial-glow", "5", "-o", outPath},
		{"gen", "mesh", "radio", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "radio", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "radio", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
