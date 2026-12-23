package meshfo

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

func TestMeshFortressCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStar := filepath.Join(dir, "starfort.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "fortress",
		"-preset", "starfort",
		"-radius", "20",
		"-wall-height", "6.5",
		"-bastions", "5",
		"-bastion-depth", "5.0",
		"-towers=true",
		"-segments", "16",
		"-wall-color", "#c0b299",
		"-accent-color", "#cc2222",
		"-seed", "7",
		"-json",
		"-o", outStar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fortress starfort exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfrtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStar ||
		doc.Preset != "starfort" || doc.BastionCount != 5 || !doc.Towers ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outStar)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for sci-fi citadel without perimeter towers.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "fortress",
		"-preset", "scifi",
		"-bastions", "6",
		"-towers=false",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fortress scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) ||
		!strings.Contains(stdout.String(), "preset=scifi") ||
		!strings.Contains(stdout.String(), "towers=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFortressCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "fortress"},
		{"gen", "mesh", "fortress", "extra.glb", "-o", outPath},
		{"gen", "mesh", "fortress", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "fortress", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "fortress", "-radius", "-5", "-o", outPath},
		{"gen", "mesh", "fortress", "-wall-height", "0", "-o", outPath},
		{"gen", "mesh", "fortress", "-bastions", "2", "-o", outPath},
		{"gen", "mesh", "fortress", "-bastions", "13", "-o", outPath},
		{"gen", "mesh", "fortress", "-bastion-depth", "-1", "-o", outPath},
		{"gen", "mesh", "fortress", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "fortress", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "fortress", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
