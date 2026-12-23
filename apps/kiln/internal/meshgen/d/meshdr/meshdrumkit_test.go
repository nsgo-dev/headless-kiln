package meshdr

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

func TestMeshDrumkitCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRock := filepath.Join(dir, "rock.glb")

	// JSON run for 5-piece rock acoustic drum kit.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "drumkit",
		"-preset", "rock",
		"-scale", "1.0",
		"-bass-radius", "0.28",
		"-toms", "3",
		"-cymbals", "3",
		"-throne=true",
		"-segments", "20",
		"-shell-color", "#b81d24",
		"-head-color", "#f0ece1",
		"-chrome-color", "#d8dee4",
		"-cymbal-color", "#d6ab44",
		"-seat-color", "#1e1e22",
		"-seed", "7",
		"-json",
		"-o", outRock,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh drumkit rock exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdrmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRock ||
		doc.Preset != "rock" || doc.Toms != 3 || doc.Cymbals != 3 || !doc.Throne ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outRock)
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

	// Plain text run for taiko stage drum set without throne.
	outTaiko := filepath.Join(dir, "taiko.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "drumkit",
		"-preset", "taiko",
		"-throne=false",
		"-o", outTaiko,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh drumkit taiko exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTaiko) ||
		!strings.Contains(stdout.String(), "preset=taiko") ||
		!strings.Contains(stdout.String(), "throne=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDrumkitCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "drumkit"},
		{"gen", "mesh", "drumkit", "extra.glb", "-o", outPath},
		{"gen", "mesh", "drumkit", "-preset", "symphony", "-o", outPath},
		{"gen", "mesh", "drumkit", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "drumkit", "-scale", "-1", "-o", outPath},
		{"gen", "mesh", "drumkit", "-bass-radius", "-0.1", "-o", outPath},
		{"gen", "mesh", "drumkit", "-toms", "9", "-o", outPath},
		{"gen", "mesh", "drumkit", "-cymbals", "9", "-o", outPath},
		{"gen", "mesh", "drumkit", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "drumkit", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "drumkit", "-shell-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad shell-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
