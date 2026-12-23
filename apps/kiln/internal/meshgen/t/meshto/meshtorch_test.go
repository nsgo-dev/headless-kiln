package meshto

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

func TestMeshTorchCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sconce.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "torch",
		"-style", "sconce",
		"-length", "0.75",
		"-lit=true",
		"-bracket=true",
		"-wood-color", "#6b4423",
		"-metal-color", "#2e3238",
		"-flame-color", "#ff6a14",
		"-seed", "7",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh torch exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.Style != "sconce" || !doc.Lit || !doc.Bracket || !doc.HasEmissive || doc.Seed != 7 {
		t.Fatalf("unexpected sconce report: %+v", doc)
	}
	if math.Abs(doc.Length-0.75) > 1e-6 || doc.Triangles < 100 || doc.Submeshes != 4 {
		t.Fatalf("unexpected sconce geometry: %+v", doc)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gdoc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s) failed: %v", outPath, err)
	}
	if len(gdoc.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(gdoc.Materials))
	}

	// Default bracket resolution per style: handheld defaults bracket=false, cage defaults bracket=true.
	handheldOut := filepath.Join(dir, "handheld.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "torch",
		"-style", "handheld",
		"-lit=false",
		"-json",
		"-o", handheldOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh torch handheld exit %d, stderr=%s", code, stderr.String())
	}
	var hdoc mtrcResult
	if err := json.Unmarshal(stdout.Bytes(), &hdoc); err != nil {
		t.Fatalf("unmarshal handheld json: %v", err)
	}
	if hdoc.Bracket || hdoc.Lit || hdoc.HasEmissive {
		t.Fatalf("handheld unlit defaults mismatch: %+v", hdoc)
	}

	// Plain text output for tiki style (verifies 1.5m default length).
	tikiOut := filepath.Join(dir, "tiki.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "torch",
		"-style", "tiki",
		"-o", tikiOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh torch tiki exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=tiki") || !strings.Contains(stdout.String(), "length=1.5m") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}

	// Arcane style with explicit -bracket=true.
	arcaneOut := filepath.Join(dir, "arcane.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "torch",
		"-style", "arcane",
		"-bracket=true",
		"-flame-color", "#44ccff",
		"-json",
		"-o", arcaneOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh torch arcane exit %d, stderr=%s", code, stderr.String())
	}
	var adoc mtrcResult
	if err := json.Unmarshal(stdout.Bytes(), &adoc); err != nil {
		t.Fatalf("unmarshal arcane json: %v", err)
	}
	if !adoc.Bracket || !adoc.Lit || !adoc.HasEmissive {
		t.Fatalf("unexpected arcane report: %+v", adoc)
	}
}

func TestMeshTorchCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "torch", "-style", "sconce"}},
		{"extra positional arg", []string{"gen", "mesh", "torch", "extra.glb", "-o", outPath}},
		{"unknown style", []string{"gen", "mesh", "torch", "-style", "laser", "-o", outPath}},
		{"negative length", []string{"gen", "mesh", "torch", "-length", "-1", "-o", outPath}},
		{"bad wood color", []string{"gen", "mesh", "torch", "-wood-color", "oak", "-o", outPath}},
		{"bad metal color", []string{"gen", "mesh", "torch", "-metal-color", "#xyz", "-o", outPath}},
		{"bad flame color", []string{"gen", "mesh", "torch", "-flame-color", "orange", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
