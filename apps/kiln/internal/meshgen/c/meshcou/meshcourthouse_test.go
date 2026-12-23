package meshcou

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

func TestMeshCourthouseCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outClassical := filepath.Join(dir, "classical.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "courthouse",
		"-preset", "classical",
		"-length", "26",
		"-width", "18",
		"-height", "11",
		"-tower-height", "12",
		"-columns", "6",
		"-steps", "8",
		"-segments", "18",
		"-stone-color", "#d8d1c4",
		"-roof-color", "#4b8675",
		"-trim-color", "#eae4d7",
		"-clock-color", "#cca44b",
		"-glass-color", "#2d455b",
		"-seed", "7",
		"-json",
		"-o", outClassical,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh courthouse classical exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mchseResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outClassical ||
		doc.Preset != "classical" || doc.Columns != 6 || doc.Steps != 8 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outClassical)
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

	// Plain text run for interior courtroom diorama.
	outCourtroom := filepath.Join(dir, "courtroom.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "courthouse",
		"-preset", "courtroom",
		"-length", "18",
		"-width", "14",
		"-height", "7.5",
		"-o", outCourtroom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh courthouse courtroom exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCourtroom) || !strings.Contains(stdout.String(), "preset=courtroom") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCourthouseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "courthouse"},
		{"gen", "mesh", "courthouse", "extra.glb", "-o", outPath},
		{"gen", "mesh", "courthouse", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "courthouse", "-length", "0", "-o", outPath},
		{"gen", "mesh", "courthouse", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "courthouse", "-height", "0", "-o", outPath},
		{"gen", "mesh", "courthouse", "-tower-height", "-1", "-o", outPath},
		{"gen", "mesh", "courthouse", "-columns", "1", "-o", outPath},
		{"gen", "mesh", "courthouse", "-columns", "13", "-o", outPath},
		{"gen", "mesh", "courthouse", "-steps", "0", "-o", outPath},
		{"gen", "mesh", "courthouse", "-steps", "17", "-o", outPath},
		{"gen", "mesh", "courthouse", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "courthouse", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "courthouse", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
