package meshbu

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

func TestMeshBunkerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSciFi := filepath.Join(dir, "scifi_bunker.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bunker",
		"-style", "scifi",
		"-width", "5.2",
		"-depth", "4.6",
		"-height", "3.0",
		"-slits", "5",
		"-wall-color", "#555a60",
		"-metal-color", "#222830",
		"-accent-color", "#22eecc",
		"-seed", "19",
		"-json",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bunker exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbnkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Style != "scifi" || doc.Slits != 5 || doc.Seed != 19 ||
		doc.Submeshes != 3 || doc.AccentColor != "#22eecc" ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 || math.Abs(doc.BoundsMax[1]-3.0) > 1e-3 {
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
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// Plain text run with default pillbox style.
	outPillbox := filepath.Join(dir, "pillbox.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bunker",
		"-o", outPillbox,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bunker plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPillbox) ||
		!strings.Contains(stdout.String(), "style=pillbox") ||
		!strings.Contains(stdout.String(), "submeshes=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBunkerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bunker"},
		{"gen", "mesh", "bunker", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bunker", "-style", "castle", "-o", outPath},
		{"gen", "mesh", "bunker", "-width", "0", "-o", outPath},
		{"gen", "mesh", "bunker", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "bunker", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "bunker", "-slits", "0", "-o", outPath},
		{"gen", "mesh", "bunker", "-slits", "6", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, badFlag := range [][]string{
		{"gen", "mesh", "bunker", "-wall-color", "invalid", "-o", outPath},
		{"gen", "mesh", "bunker", "-metal-color", "#12345", "-o", outPath},
		{"gen", "mesh", "bunker", "-accent-color", "blue", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(badFlag, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", badFlag, code, ExitFailed, stderr.String())
		}
	}
}
