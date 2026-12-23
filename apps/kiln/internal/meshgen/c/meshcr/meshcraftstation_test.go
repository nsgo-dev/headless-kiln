package meshcr

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshForgeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlchemy := filepath.Join(dir, "alchemy.glb")

	// JSON alchemy run with custom colors, scale, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "craftstation",
		"-style", "alchemy",
		"-scale", "1.25",
		"-wood-color", "#5a3b26",
		"-metal-color", "#45494f",
		"-accent-color", "#2ee8a0",
		"-seed", "11",
		"-json",
		"-o", outAlchemy,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh craftstation alchemy exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfrgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outAlchemy ||
		doc.Style != "alchemy" || !doc.Stocked || !doc.HasEmissive ||
		doc.Seed != 11 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outAlchemy)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material alchemy GLB, got %d materials", len(g.Materials))
	}

	// Plain text weaponrack run with -stocked=false.
	outRack := filepath.Join(dir, "weaponrack.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "craftstation",
		"-style", "weaponrack",
		"-stocked=false",
		"-o", outRack,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh craftstation weaponrack exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRack) ||
		!strings.Contains(stdout.String(), "style=weaponrack") ||
		!strings.Contains(stdout.String(), "stocked=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Verify remaining styles (grindstone, quench, tanning) via CLI.
	for _, st := range []string{"grindstone", "quench", "tanning"} {
		outSt := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "craftstation",
			"-style", st,
			"-json",
			"-o", outSt,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh craftstation %s exit %d, stderr=%s", st, code, stderr.String())
		}
		var stDoc mfrgResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", st, err)
		}
		if !stDoc.OK || stDoc.Style != st || stDoc.Triangles <= 0 {
			t.Fatalf("unexpected %s doc: %+v", st, stDoc)
		}
	}
}

func TestMeshForgeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "craftstation"}},
		{"extra positional arg", []string{"gen", "mesh", "craftstation", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "craftstation", "-style", "furnace", "-o", out}},
		{"scale too small", []string{"gen", "mesh", "craftstation", "-scale", "0.2", "-o", out}},
		{"scale too large", []string{"gen", "mesh", "craftstation", "-scale", "3.5", "-o", out}},
		{"bad wood color", []string{"gen", "mesh", "craftstation", "-wood-color", "nothex", "-o", out}},
		{"bad accent color", []string{"gen", "mesh", "craftstation", "-accent-color", "#1234", "-o", out}},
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

func TestMeshCraftstationDefaultsToQuench(t *testing.T) {
	out := filepath.Join(t.TempDir(), "station.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "craftstation", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh craftstation exit %d, stderr=%s", code, stderr.String())
	}
	var doc mfrgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Style != "quench" {
		t.Fatalf("default style = %q, want quench", doc.Style)
	}
}
