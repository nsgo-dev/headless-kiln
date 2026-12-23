package meshge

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

func TestMeshGemCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRuby := filepath.Join(dir, "cabochon_ruby.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gem",
		"-cut", "cabochon",
		"-radius", "0.25",
		"-facets", "16",
		"-glow=false",
		"-setting",
		"-gem-color", "#d81b4c",
		"-metal-color", "#e8c050",
		"-json",
		"-o", outRuby,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gem cabochon exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgemResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRuby ||
		doc.Cut != "cabochon" || doc.Radius != 0.25 || doc.Facets != 16 ||
		doc.Glow || !doc.Setting || doc.Submeshes != 2 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outRuby)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials with -setting, got %d", len(g.Materials))
	}

	// Plain text default brilliant run.
	outBrilliant := filepath.Join(dir, "diamond.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gem",
		"-cut", "rupee",
		"-o", outBrilliant,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gem rupee exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBrilliant) ||
		!strings.Contains(stdout.String(), "cut=rupee") ||
		!strings.Contains(stdout.String(), "submeshes=1") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Centered origin check via JSON for brilliant cut.
	outCentered := filepath.Join(dir, "centered.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gem",
		"-cut", "brilliant",
		"-json",
		"-o", outCentered,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gem brilliant exit %d, stderr=%s", code, stderr.String())
	}
	var cdoc mgemResult
	if err := json.Unmarshal(stdout.Bytes(), &cdoc); err != nil {
		t.Fatalf("unmarshal centered json: %v", err)
	}
	for axis := 0; axis < 3; axis++ {
		mid := (cdoc.BoundsMin[axis] + cdoc.BoundsMax[axis]) * 0.5
		if math.Abs(mid) > 1e-5 {
			t.Fatalf("axis %d not centered: [%g, %g]", axis, cdoc.BoundsMin[axis], cdoc.BoundsMax[axis])
		}
	}
}

func TestMeshGemCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gem"},
		{"gen", "mesh", "gem", "extra.glb", "-o", outPath},
		{"gen", "mesh", "gem", "-cut", "pear", "-o", outPath},
		{"gen", "mesh", "gem", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "gem", "-radius", "-0.2", "-o", outPath},
		{"gen", "mesh", "gem", "-facets", "4", "-o", outPath},
		{"gen", "mesh", "gem", "-facets", "40", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "gem", "-gem-color", "not-hex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad gem-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "gem", "-metal-color", "#12345", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad metal-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
