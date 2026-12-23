package meshch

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

func TestMeshChessboardCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStaunton := filepath.Join(dir, "staunton.glb")

	// JSON run for Staunton tournament chessboard with clock and all 32 pieces.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "chessboard",
		"-preset", "staunton",
		"-board-size", "0.52",
		"-height", "0.05",
		"-piece-scale", "1.1",
		"-pieces=true",
		"-clock=true",
		"-segments", "16",
		"-light-square-color", "#e8d2ac",
		"-dark-square-color", "#5a361e",
		"-frame-color", "#382012",
		"-light-piece-color", "#f0dbb8",
		"-dark-piece-color", "#201814",
		"-seed", "7",
		"-json",
		"-o", outStaunton,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chessboard staunton exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mchbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStaunton ||
		doc.Preset != "staunton" || doc.Segments != 16 || !doc.Pieces || !doc.Clock ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] <= 0.05 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outStaunton)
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

	// Plain text run for holo preset without clock.
	outHolo := filepath.Join(dir, "holo.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "chessboard",
		"-preset", "holo",
		"-clock=false",
		"-o", outHolo,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chessboard holo exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHolo) || !strings.Contains(stdout.String(), "preset=holo") || !strings.Contains(stdout.String(), "clock=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshChessboardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "chessboard"},
		{"gen", "mesh", "chessboard", "extra.glb", "-o", outPath},
		{"gen", "mesh", "chessboard", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "chessboard", "-board-size", "0", "-o", outPath},
		{"gen", "mesh", "chessboard", "-board-size", "-0.5", "-o", outPath},
		{"gen", "mesh", "chessboard", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "chessboard", "-piece-scale", "0", "-o", outPath},
		{"gen", "mesh", "chessboard", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "chessboard", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "chessboard", "-frame-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad frame-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
