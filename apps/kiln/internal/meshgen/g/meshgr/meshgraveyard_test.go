package meshgr

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshGraveyardCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGothic := filepath.Join(dir, "gothic.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "graveyard",
		"-preset", "gothic",
		"-width", "14",
		"-depth", "12",
		"-graves", "10",
		"-fence=true",
		"-gate=true",
		"-leaning", "0.4",
		"-segments", "12",
		"-stone-color", "#777a7d",
		"-iron-color", "#24272c",
		"-ground-color", "#3e3a34",
		"-moss-color", "#3b5634",
		"-glow-color", "#ffaa44",
		"-seed", "7",
		"-json",
		"-o", outGothic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh graveyard gothic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgrvyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGothic ||
		doc.Preset != "gothic" || doc.Graves != 10 || !doc.Fence || !doc.Gate ||
		doc.Submeshes < 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outGothic)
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

	// Plain text run for japanese preset.
	outJP := filepath.Join(dir, "japanese.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "graveyard",
		"-preset", "japanese",
		"-graves", "8",
		"-fence=false",
		"-o", outJP,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh graveyard japanese exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outJP) || !strings.Contains(stdout.String(), "preset=japanese") || !strings.Contains(stdout.String(), "fence=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGraveyardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "graveyard"},
		{"gen", "mesh", "graveyard", "extra.glb", "-o", outPath},
		{"gen", "mesh", "graveyard", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "graveyard", "-width", "2", "-o", outPath},
		{"gen", "mesh", "graveyard", "-depth", "100", "-o", outPath},
		{"gen", "mesh", "graveyard", "-graves", "1", "-o", outPath},
		{"gen", "mesh", "graveyard", "-graves", "100", "-o", outPath},
		{"gen", "mesh", "graveyard", "-leaning", "-0.1", "-o", outPath},
		{"gen", "mesh", "graveyard", "-leaning", "1.5", "-o", outPath},
		{"gen", "mesh", "graveyard", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "graveyard", "-segments", "33", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "graveyard", "-glow-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad glow-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
