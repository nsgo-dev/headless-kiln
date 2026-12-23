package meshci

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

func TestMeshCinemaCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outArtDeco := filepath.Join(dir, "artdeco.glb")

	// JSON run for Art Deco movie palace.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cinema",
		"-preset", "artdeco",
		"-width", "16",
		"-depth", "14",
		"-height", "11",
		"-marquee-depth", "3.0",
		"-blade-height", "7.0",
		"-posters", "6",
		"-segments", "20",
		"-wall-color", "#dcc6a4",
		"-marquee-color", "#8f221d",
		"-trim-color", "#d8ab40",
		"-glass-color", "#203848",
		"-neon-color", "#ffb038",
		"-seed", "7",
		"-json",
		"-o", outArtDeco,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cinema artdeco exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcnmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outArtDeco ||
		doc.Preset != "artdeco" || doc.Posters != 6 || doc.Segments != 20 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outArtDeco)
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

	// Plain text run for drive-in preset.
	outDriveIn := filepath.Join(dir, "drivein.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cinema",
		"-preset", "drivein",
		"-blade-height", "0",
		"-o", outDriveIn,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cinema drivein exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDriveIn) || !strings.Contains(stdout.String(), "preset=drivein") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCinemaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cinema"},
		{"gen", "mesh", "cinema", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cinema", "-preset", "opera", "-o", outPath},
		{"gen", "mesh", "cinema", "-width", "0", "-o", outPath},
		{"gen", "mesh", "cinema", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "cinema", "-height", "0", "-o", outPath},
		{"gen", "mesh", "cinema", "-marquee-depth", "0", "-o", outPath},
		{"gen", "mesh", "cinema", "-blade-height", "-1", "-o", outPath},
		{"gen", "mesh", "cinema", "-posters", "-1", "-o", outPath},
		{"gen", "mesh", "cinema", "-posters", "13", "-o", outPath},
		{"gen", "mesh", "cinema", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "cinema", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "cinema", "-neon-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad neon-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
