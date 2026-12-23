package meshpr

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshProjectorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCinema := filepath.Join(dir, "cinema.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "projector",
		"-preset", "cinema",
		"-scale", "1.2",
		"-reel-radius", "0.18",
		"-lens-length", "0.16",
		"-beam-length", "0.75",
		"-tilt-angle", "10",
		"-segments", "24",
		"-body-color", "#2C3036",
		"-metal-color", "#C6B282",
		"-reel-color", "#A8B0B8",
		"-glass-color", "#9AD0E8",
		"-light-color", "#FFE2A8",
		"-seed", "7",
		"-json",
		"-o", outCinema,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh projector cinema exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mprjResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCinema ||
		doc.Preset != "cinema" || doc.Segments != 24 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outCinema)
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

	// Plain text run for holo preset with beam disabled.
	outHolo := filepath.Join(dir, "holo.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "projector",
		"-preset", "holo",
		"-beam-length", "0",
		"-o", outHolo,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh projector holo exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHolo) || !strings.Contains(stdout.String(), "preset=holo") || !strings.Contains(stdout.String(), "submeshes=5") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshProjectorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "projector"},
		{"gen", "mesh", "projector", "extra.glb", "-o", outPath},
		{"gen", "mesh", "projector", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "projector", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "projector", "-reel-radius", "0.01", "-o", outPath},
		{"gen", "mesh", "projector", "-lens-length", "1.5", "-o", outPath},
		{"gen", "mesh", "projector", "-beam-length", "-1", "-o", outPath},
		{"gen", "mesh", "projector", "-tilt-angle", "90", "-o", outPath},
		{"gen", "mesh", "projector", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "projector", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "projector", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
