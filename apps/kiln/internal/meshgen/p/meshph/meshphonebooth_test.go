package meshph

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

func TestMeshPhoneboothCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBritish := filepath.Join(dir, "british.glb")

	// JSON run with custom height, door angle, colors, lit=false, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "phonebooth",
		"-style", "british",
		"-height", "2.5",
		"-door-angle", "45",
		"-lit=false",
		"-body-color", "#c02018",
		"-glass-color", "#aaddff",
		"-glow-color", "#ffeeaa",
		"-seed", "7",
		"-json",
		"-o", outBritish,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh phonebooth exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mphbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBritish ||
		doc.Style != "british" || doc.DoorAngle != 45 || doc.Lit || doc.Submeshes != 4 ||
		doc.BodyColor != "#c02018" || doc.GlassColor != "#aaddff" || doc.GlowColor != "#ffeeaa" ||
		doc.Seed != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 ||
		doc.BoundsMin[1] != 0 || math.Abs(doc.BoundsMax[1]-2.5) > 1e-3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	raw, err := os.ReadFile(outBritish)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 glTF materials, got %d", len(g.Materials))
	}

	// Plain text cyberpunk run with defaults.
	outCyber := filepath.Join(dir, "cyberpunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "phonebooth",
		"-style", "cyberpunk",
		"-o", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh phonebooth cyberpunk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCyber) || !strings.Contains(stdout.String(), "style=cyberpunk") || !strings.Contains(stdout.String(), "submeshes=4") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPhoneboothCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "phonebooth"},
		{"gen", "mesh", "phonebooth", "extra.glb", "-o", outPath},
		{"gen", "mesh", "phonebooth", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "phonebooth", "-height", "0", "-o", outPath},
		{"gen", "mesh", "phonebooth", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "phonebooth", "-door-angle", "-1", "-o", outPath},
		{"gen", "mesh", "phonebooth", "-door-angle", "120", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, flagName := range []string{"-body-color", "-glass-color", "-glow-color"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "phonebooth", flagName, "badhex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("bad %s: got exit %d, want ExitFailed (%d); stderr=%s", flagName, code, ExitFailed, stderr.String())
		}
	}
}
