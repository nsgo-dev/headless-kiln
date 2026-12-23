package meshsu

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSubmarineCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outResearch := filepath.Join(dir, "research.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "submarine",
		"-style", "research",
		"-length", "6.2",
		"-lit",
		"-hull-color", "#f5be0b",
		"-trim-color", "#3e4650",
		"-glass-color", "#84dcff",
		"-json",
		"-o", outResearch,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh submarine exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msubResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outResearch ||
		doc.Style != "research" || doc.Length != 6.2 || !doc.Lit ||
		doc.Submeshes != 4 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outResearch)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}

	// Plain-text run for naval with default length (18) and -lit=false.
	outNaval := filepath.Join(dir, "naval.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "submarine",
		"-style", "naval",
		"-lit=false",
		"-o", outNaval,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh submarine naval exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outNaval) || !strings.Contains(outText, "style=naval") ||
		!strings.Contains(outText, "length=18") || !strings.Contains(outText, "lit=false") ||
		!strings.Contains(outText, "submeshes=4") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshSubmarineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub.glb")

	cases := [][]string{
		{"gen", "mesh", "submarine"},
		{"gen", "mesh", "submarine", "extra.glb", "-o", outPath},
		{"gen", "mesh", "submarine", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "submarine", "-length", "-5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "submarine", "-glass-color", "not-hex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
