package meshla

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshLampCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSciFi := filepath.Join(dir, "scifi_lamp.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{LampCommand}, []string{
		"gen", "mesh", "lantern",
		"-style", "scifi",
		"-height", "2.5",
		"-body-color", "#1f242b",
		"-glow-color", "#33ddff",
		"-glow-strength", "3.0",
		"-json",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh lantern exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mlampResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Style != "scifi" || doc.Submeshes != 2 ||
		doc.GlowColor != "#33ddff" || doc.GlowStrength != 3.0 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 || math.Abs(doc.BoundsMax[1]-2.5) > 1e-3 {
		t.Fatalf("unexpected vertical bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	raw, err := os.ReadFile(outSciFi)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials, got %d", len(g.Materials))
	}

	// Plain text run with default streetlamp style.
	outStreet := filepath.Join(dir, "streetlamp.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{LampCommand}, []string{
		"gen", "mesh", "lantern",
		"-o", outStreet,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh lantern plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outStreet) ||
		!strings.Contains(stdout.String(), "style=streetlamp") ||
		!strings.Contains(stdout.String(), "submeshes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLampCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "lantern"},
		{"gen", "mesh", "lantern", "extra.glb", "-o", outPath},
		{"gen", "mesh", "lantern", "-style", "chandelier", "-o", outPath},
		{"gen", "mesh", "lantern", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "lantern", "-glow-strength", "-0.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{LampCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	for _, badFlag := range [][]string{
		{"gen", "mesh", "lantern", "-body-color", "invalid", "-o", outPath},
		{"gen", "mesh", "lantern", "-glow-color", "#12345", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{LampCommand}, badFlag, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", badFlag, code, ExitFailed, stderr.String())
		}
	}
}
