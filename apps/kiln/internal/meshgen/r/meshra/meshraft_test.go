package meshra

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

func TestMeshRaftCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCastaway := filepath.Join(dir, "castaway.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "raft",
		"-preset", "castaway",
		"-length", "3.8",
		"-width", "2.4",
		"-log-count", "8",
		"-tube-radius", "0.20",
		"-sail=true",
		"-cargo=true",
		"-segments", "16",
		"-hull-color", "#7c6349",
		"-rope-color", "#b59a6e",
		"-sail-color", "#e2d5bc",
		"-accent-color", "#5d432c",
		"-light-color", "#ffaa44",
		"-seed", "7",
		"-json",
		"-o", outCastaway,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh raft castaway exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrftResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCastaway ||
		doc.Preset != "castaway" || doc.LogCount != 8 || !doc.Sail || !doc.Cargo ||
		doc.Submeshes < 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCastaway)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 4 {
		t.Fatalf("expected >=4 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for zodiac without sail.
	outZodiac := filepath.Join(dir, "zodiac.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "raft",
		"-preset", "zodiac",
		"-sail=false",
		"-o", outZodiac,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh raft zodiac exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outZodiac) || !strings.Contains(stdout.String(), "preset=zodiac") || !strings.Contains(stdout.String(), "sail=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRaftCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "raft"},
		{"gen", "mesh", "raft", "extra.glb", "-o", outPath},
		{"gen", "mesh", "raft", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "raft", "-length", "0", "-o", outPath},
		{"gen", "mesh", "raft", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "raft", "-log-count", "2", "-o", outPath},
		{"gen", "mesh", "raft", "-log-count", "17", "-o", outPath},
		{"gen", "mesh", "raft", "-tube-radius", "0", "-o", outPath},
		{"gen", "mesh", "raft", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "raft", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "raft", "-hull-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad hull-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
