package meshbat

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBathtubCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outClawfoot := filepath.Join(dir, "clawfoot.glb")

	// JSON clawfoot run with water, faucet, custom dimensions, and custom colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bathtub",
		"-style", "clawfoot",
		"-length", "1.72",
		"-width", "0.82",
		"-height", "0.65",
		"-water",
		"-faucet",
		"-tub-color", "#f5f1e8",
		"-metal-color", "#c9a24b",
		"-water-color", "#62c0d4",
		"-json",
		"-o", outClawfoot,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bathtub clawfoot exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbtbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outClawfoot ||
		doc.Style != "clawfoot" || !doc.Water || !doc.Faucet || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outClawfoot)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 3 {
		t.Fatalf("expected multi-material clawfoot GLB, got %d materials", len(g.Materials))
	}

	// Plain text hinoki run with faucet disabled.
	outHinoki := filepath.Join(dir, "hinoki.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bathtub",
		"-style", "hinoki",
		"-faucet=false",
		"-o", outHinoki,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bathtub hinoki exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHinoki) ||
		!strings.Contains(stdout.String(), "style=hinoki") ||
		!strings.Contains(stdout.String(), "water=false") ||
		!strings.Contains(stdout.String(), "faucet=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Smoke-test remaining styles via CLI JSON mode.
	for _, st := range []string{"modern", "wooden", "roman"} {
		out := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "bathtub",
			"-style", st,
			"-water=true",
			"-json",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh bathtub %s exit %d, stderr=%s", st, code, stderr.String())
		}
		var stDoc mbtbResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", st, err)
		}
		if !stDoc.OK || stDoc.Style != st || !stDoc.Water || !stDoc.Faucet || stDoc.Triangles <= 0 {
			t.Fatalf("unexpected %s doc: %+v", st, stDoc)
		}
	}
}

func TestMeshBathtubCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "bathtub"}},
		{"extra positional arg", []string{"gen", "mesh", "bathtub", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "bathtub", "-style", "hottub", "-o", out}},
		{"length too small", []string{"gen", "mesh", "bathtub", "-length", "0.2", "-o", out}},
		{"width too large", []string{"gen", "mesh", "bathtub", "-width", "8", "-o", out}},
		{"height too small", []string{"gen", "mesh", "bathtub", "-height", "0.1", "-o", out}},
		{"bad tub color", []string{"gen", "mesh", "bathtub", "-tub-color", "nothex", "-o", out}},
		{"bad metal color", []string{"gen", "mesh", "bathtub", "-metal-color", "#1234", "-o", out}},
		{"bad water color", []string{"gen", "mesh", "bathtub", "-water-color", "xyz", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("expected non-zero exit for %s, got ExitOK (stdout=%s)", tc.name, stdout.String())
			}
		})
	}
}
