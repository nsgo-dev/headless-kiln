package meshpo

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

func TestMeshPooltableCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outClassic := filepath.Join(dir, "classic.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pooltable",
		"-preset", "classic",
		"-length", "2.60",
		"-width", "1.45",
		"-height", "0.82",
		"-balls=true",
		"-cues=true",
		"-rack=true",
		"-segments", "20",
		"-wood-color", "#5a2416",
		"-felt-color", "#186b3a",
		"-brass-color", "#d2a648",
		"-cue-color", "#d8b589",
		"-pocket-color", "#2b1810",
		"-seed", "7",
		"-json",
		"-o", outClassic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pooltable classic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outClassic ||
		doc.Preset != "classic" || doc.Segments != 20 || !doc.Balls || !doc.Cues || !doc.Rack ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] < 0.819 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outClassic)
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

	// Plain text run for pocketless carom table without cues.
	outCarom := filepath.Join(dir, "carom.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pooltable",
		"-preset", "carom",
		"-cues=false",
		"-o", outCarom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pooltable carom exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCarom) || !strings.Contains(stdout.String(), "preset=carom") || !strings.Contains(stdout.String(), "cues=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPooltableCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pooltable"},
		{"gen", "mesh", "pooltable", "extra.glb", "-o", outPath},
		{"gen", "mesh", "pooltable", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "pooltable", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "pooltable", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "pooltable", "-height", "-0.2", "-o", outPath},
		{"gen", "mesh", "pooltable", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "pooltable", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "pooltable", "-felt-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad felt-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
