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

func TestMeshPolicestationCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPrecinct := filepath.Join(dir, "precinct.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "policestation",
		"-preset", "precinct",
		"-width", "18.0",
		"-depth", "12.0",
		"-height", "12.5",
		"-stories", "3",
		"-antenna-height", "7.0",
		"-bollards", "8",
		"-segments", "20",
		"-wall-color", "#8e4334",
		"-trim-color", "#cbc2b1",
		"-glass-color", "#223445",
		"-blue-color", "#1d74ff",
		"-light-color", "#ffd07b",
		"-seed", "7",
		"-json",
		"-o", outPrecinct,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh policestation precinct exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpolResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPrecinct ||
		doc.Preset != "precinct" || doc.Stories != 3 || doc.Bollards != 8 || doc.Segments != 20 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outPrecinct)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for Japanese koban preset.
	outKoban := filepath.Join(dir, "koban.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "policestation",
		"-preset", "koban",
		"-bollards", "2",
		"-o", outKoban,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh policestation koban exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outKoban) || !strings.Contains(stdout.String(), "preset=koban") || !strings.Contains(stdout.String(), "bollards=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPolicestationCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "policestation"},
		{"gen", "mesh", "policestation", "extra.glb", "-o", outPath},
		{"gen", "mesh", "policestation", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "policestation", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "policestation", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "policestation", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "policestation", "-stories", "-1", "-o", outPath},
		{"gen", "mesh", "policestation", "-stories", "13", "-o", outPath},
		{"gen", "mesh", "policestation", "-antenna-height", "-1", "-o", outPath},
		{"gen", "mesh", "policestation", "-bollards", "-1", "-o", outPath},
		{"gen", "mesh", "policestation", "-bollards", "25", "-o", outPath},
		{"gen", "mesh", "policestation", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "policestation", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "policestation", "-blue-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad blue-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
