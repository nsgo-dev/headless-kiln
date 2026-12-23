package meshha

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

func TestMeshHammerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWarhammer := filepath.Join(dir, "warhammer.glb")

	// JSON run for warhammer.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hammer",
		"-style", "warhammer",
		"-length", "1.05",
		"-head-size", "1.2",
		"-head-color", "#9aa2ab",
		"-shaft-color", "#5e3a1e",
		"-grip-color", "#2d1d14",
		"-seed", "7",
		"-json",
		"-o", outWarhammer,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hammer warhammer exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhmrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWarhammer ||
		doc.Style != "warhammer" || math.Abs(doc.Length-1.05) > 1e-6 ||
		math.Abs(doc.HeadSize-1.2) > 1e-6 || doc.Seed != 7 ||
		doc.Submeshes != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] >= 0 || doc.BoundsMax[1] <= 0 {
		t.Fatalf("expected grip-centered bounds (minY<0, maxY>0), got min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outWarhammer)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials in warhammer GLB, got %d", len(g.Materials))
	}

	// Default length for maul/scifi when -length is unset should be 1.35m.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hammer",
		"-style", "scifi",
		"-json",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hammer scifi exit %d, stderr=%s", code, stderr.String())
	}
	var scifiDoc mhmrResult
	if err := json.Unmarshal(stdout.Bytes(), &scifiDoc); err != nil {
		t.Fatalf("unmarshal scifi json: %v", err)
	}
	if math.Abs(scifiDoc.Length-1.35) > 1e-6 || scifiDoc.Submeshes != 4 {
		t.Fatalf("unexpected scifi doc: %+v", scifiDoc)
	}

	// Plain text run for mace.
	outMace := filepath.Join(dir, "mace.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hammer",
		"-style", "mace",
		"-o", outMace,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hammer mace exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMace) || !strings.Contains(stdout.String(), "style=mace") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHammerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hammer"},
		{"gen", "mesh", "hammer", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hammer", "-style", "halberd", "-o", outPath},
		{"gen", "mesh", "hammer", "-length", "0", "-o", outPath},
		{"gen", "mesh", "hammer", "-length", "-1.2", "-o", outPath},
		{"gen", "mesh", "hammer", "-head-size", "0.4", "-o", outPath},
		{"gen", "mesh", "hammer", "-head-size", "2.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "hammer", "-head-color", "bad", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad head-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
