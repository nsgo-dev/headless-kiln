package meshan

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshAntennaCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCell := filepath.Join(dir, "cell_tower.glb")

	// JSON cell monopole run with custom height, elements, lit, and hex colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "antenna",
		"-style", "cell",
		"-height", "12.5",
		"-elements", "6",
		"-lit=true",
		"-mast-color", "#778088",
		"-panel-color", "#eef2f5",
		"-glow-color", "#ff2211",
		"-json",
		"-o", outCell,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh antenna cell exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mantResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCell ||
		doc.Style != "cell" || doc.Height != 12.5 || doc.Elements != 6 || !doc.Lit ||
		doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) != 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outCell)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// Plain text Yagi run with default height (3.5m) and unlit beacon.
	outYagi := filepath.Join(dir, "yagi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "antenna",
		"-style", "yagi",
		"-elements", "8",
		"-lit=false",
		"-o", outYagi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh antenna yagi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outYagi) ||
		!strings.Contains(stdout.String(), "style=yagi") ||
		!strings.Contains(stdout.String(), "height=3.50m") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Broadcast and sci-fi runs.
	for _, st := range []string{"military", "broadcast", "scifi"} {
		outP := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{"gen", "mesh", "antenna", "-style", st, "-o", outP}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh antenna %s exit %d, stderr=%s", st, code, stderr.String())
		}
		if _, err := os.Stat(outP); err != nil {
			t.Fatalf("expected %s glb: %v", st, err)
		}
	}
}

func TestMeshAntennaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "antenna"},
		{"gen", "mesh", "antenna", "extra.glb", "-o", outPath},
		{"gen", "mesh", "antenna", "-style", "radar", "-o", outPath},
		{"gen", "mesh", "antenna", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "antenna", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "antenna", "-height", "99", "-o", outPath},
		{"gen", "mesh", "antenna", "-elements", "2", "-o", outPath},
		{"gen", "mesh", "antenna", "-elements", "13", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
