package meshbas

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

func TestMeshBasketballCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outArena := filepath.Join(dir, "arena.glb")

	// JSON run for NBA arena hydraulic hoop stanchion.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "basketball",
		"-preset", "arena",
		"-height", "3.05",
		"-backboard-width", "1.83",
		"-backboard-height", "1.07",
		"-rim-radius", "0.229",
		"-shot-clock=true",
		"-ball=true",
		"-segments", "20",
		"-post-color", "#252a32",
		"-pad-color", "#183a70",
		"-glass-color", "#cce4f2",
		"-rim-color", "#ec4c12",
		"-net-color", "#f5f7fa",
		"-ball-color", "#d8621c",
		"-seed", "11",
		"-json",
		"-o", outArena,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh basketball arena exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbskResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outArena ||
		doc.Preset != "arena" || !doc.ShotClock || !doc.Ball || !doc.HasEmissive ||
		doc.Submeshes < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outArena)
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

	// Plain text run for streetball without shot clock.
	outStreet := filepath.Join(dir, "streetball.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "basketball",
		"-preset", "streetball",
		"-shot-clock=false",
		"-ball=false",
		"-o", outStreet,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh basketball streetball exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outStreet) ||
		!strings.Contains(stdout.String(), "preset=streetball") ||
		!strings.Contains(stdout.String(), "shotClock=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBasketballCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "basketball"},
		{"gen", "mesh", "basketball", "extra.glb", "-o", outPath},
		{"gen", "mesh", "basketball", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "basketball", "-height", "0", "-o", outPath},
		{"gen", "mesh", "basketball", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "basketball", "-backboard-width", "0", "-o", outPath},
		{"gen", "mesh", "basketball", "-backboard-height", "-1", "-o", outPath},
		{"gen", "mesh", "basketball", "-rim-radius", "0", "-o", outPath},
		{"gen", "mesh", "basketball", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "basketball", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "basketball", "-rim-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad rim-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
