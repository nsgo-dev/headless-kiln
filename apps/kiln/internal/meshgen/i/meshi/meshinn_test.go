package meshi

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

func TestMeshInnCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCoaching := filepath.Join(dir, "coaching.glb")

	// JSON run for medieval coaching inn.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "inn",
		"-preset", "coaching",
		"-length", "15.0",
		"-width", "11.0",
		"-height", "9.2",
		"-stories", "2",
		"-rooms", "5",
		"-chimney=true",
		"-sign=true",
		"-segments", "16",
		"-wall-color", "#d0c4ad",
		"-wood-color", "#4a3020",
		"-roof-color", "#464d56",
		"-glass-color", "#5c7584",
		"-glow-color", "#ffb64c",
		"-seed", "7",
		"-json",
		"-o", outCoaching,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh inn coaching exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc minnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCoaching ||
		doc.Preset != "coaching" || doc.Stories != 2 || doc.Rooms != 5 ||
		!doc.Chimney || !doc.Sign || doc.Submeshes != 5 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-9.2) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCoaching)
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

	// Plain text run for retro motel with default preset colors.
	outMotel := filepath.Join(dir, "motel.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "inn",
		"-preset", "motel",
		"-stories", "2",
		"-rooms", "4",
		"-chimney=false",
		"-o", outMotel,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh inn motel exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMotel) ||
		!strings.Contains(stdout.String(), "preset=motel") ||
		!strings.Contains(stdout.String(), "chimney=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshInnCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "inn"},
		{"gen", "mesh", "inn", "extra.glb", "-o", outPath},
		{"gen", "mesh", "inn", "-preset", "tavern", "-o", outPath},
		{"gen", "mesh", "inn", "-length", "0", "-o", outPath},
		{"gen", "mesh", "inn", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "inn", "-height", "0", "-o", outPath},
		{"gen", "mesh", "inn", "-stories", "0", "-o", outPath},
		{"gen", "mesh", "inn", "-stories", "5", "-o", outPath},
		{"gen", "mesh", "inn", "-rooms", "1", "-o", outPath},
		{"gen", "mesh", "inn", "-rooms", "9", "-o", outPath},
		{"gen", "mesh", "inn", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "inn", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "inn", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
