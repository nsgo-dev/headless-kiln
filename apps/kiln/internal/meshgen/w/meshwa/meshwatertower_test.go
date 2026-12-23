package meshwa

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

func TestMeshWatertowerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRooftop := filepath.Join(dir, "rooftop.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "watertower",
		"-preset", "rooftop",
		"-tank-radius", "2.0",
		"-tank-height", "4.0",
		"-tower-height", "3.5",
		"-legs", "4",
		"-bands", "10",
		"-ladder=true",
		"-segments", "24",
		"-tank-color", "#8b6543",
		"-steel-color", "#484e54",
		"-roof-color", "#3a3d40",
		"-pipe-color", "#5a5652",
		"-beacon-color", "#ff2a1f",
		"-seed", "7",
		"-json",
		"-o", outRooftop,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh watertower rooftop exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwtrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRooftop ||
		doc.Preset != "rooftop" || doc.Legs != 4 || doc.Bands != 10 || !doc.Ladder ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outRooftop)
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

	// Plain text run for spheroid without ladder.
	outSpheroid := filepath.Join(dir, "spheroid.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "watertower",
		"-preset", "spheroid",
		"-ladder=false",
		"-o", outSpheroid,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh watertower spheroid exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSpheroid) ||
		!strings.Contains(stdout.String(), "preset=spheroid") ||
		!strings.Contains(stdout.String(), "ladder=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWatertowerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "watertower"},
		{"gen", "mesh", "watertower", "extra.glb", "-o", outPath},
		{"gen", "mesh", "watertower", "-preset", "silo", "-o", outPath},
		{"gen", "mesh", "watertower", "-tank-radius", "-1", "-o", outPath},
		{"gen", "mesh", "watertower", "-tank-height", "-2", "-o", outPath},
		{"gen", "mesh", "watertower", "-tower-height", "-3", "-o", outPath},
		{"gen", "mesh", "watertower", "-legs", "2", "-o", outPath},
		{"gen", "mesh", "watertower", "-legs", "17", "-o", outPath},
		{"gen", "mesh", "watertower", "-bands", "-1", "-o", outPath},
		{"gen", "mesh", "watertower", "-bands", "25", "-o", outPath},
		{"gen", "mesh", "watertower", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "watertower", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "watertower", "-tank-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad tank-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
