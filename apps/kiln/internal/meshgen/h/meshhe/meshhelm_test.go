package meshhe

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

func TestMeshHelmCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "spartan.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "helm",
		"-style", "spartan",
		"-radius", "0.14",
		"-crest",
		"-shell-color", "#b88a44",
		"-trim-color", "#e0b85c",
		"-accent-color", "#a81f24",
		"-seed", "7",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh helm exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhlmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "spartan" || math.Abs(doc.Radius-0.14) > 1e-6 || !doc.Crest ||
		doc.Seed != 7 || doc.Materials != 3 || doc.Vertices == 0 || doc.Triangles == 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(gdoc.Materials) != 3 {
		t.Fatalf("expected 3 materials (shell + trim + accent), got %d", len(gdoc.Materials))
	}

	// Plain text run with -crest=false on scifi style.
	outPlain := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "helm",
		"-style", "scifi",
		"-crest=false",
		"-accent-color", "#22d4ff",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh helm plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "scifi") ||
		!strings.Contains(stdout.String(), "crest=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHelmCLIAllStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"greathelm", "viking", "spartan", "kabuto", "scifi"} {
		outPath := filepath.Join(dir, style+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "helm",
			"-style", style,
			"-json",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("style %s exit %d, stderr=%s", style, code, stderr.String())
		}
		var doc mhlmResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("style %s json: %v", style, err)
		}
		if !doc.OK || doc.Style != style || doc.Triangles == 0 {
			t.Fatalf("style %s unexpected doc: %+v", style, doc)
		}
	}
}

func TestMeshHelmCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "helm"},
		{"gen", "mesh", "helm", "extra.glb", "-o", outPath},
		{"gen", "mesh", "helm", "-style", "bogus", "-o", outPath},
		{"gen", "mesh", "helm", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "helm", "-radius", "-0.2", "-o", outPath},
		{"gen", "mesh", "helm", "-shell-color", "bad", "-o", outPath},
		{"gen", "mesh", "helm", "-trim-color", "#12345", "-o", outPath},
		{"gen", "mesh", "helm", "-accent-color", "#xyz123", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
