package meshcoi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCoinCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCred := filepath.Join(dir, "credchip.glb")

	// JSON credchip run with glow and custom colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "coin",
		"-style", "credchip",
		"-radius", "0.10",
		"-glow",
		"-metal-color", "#556677",
		"-accent-color", "#00ffcc",
		"-seed", "7",
		"-json",
		"-o", outCred,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh coin exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcinResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCred ||
		doc.Style != "credchip" || !doc.Glow || doc.Seed != 7 ||
		doc.Submeshes != 3 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outCred)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials for credchip, got %d", len(g.Materials))
	}

	// Plain text treasure pile run with custom count and seed.
	outPile := filepath.Join(dir, "pile.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "coin",
		"-style", "pile",
		"-count", "16",
		"-seed", "99",
		"-o", outPile,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh coin pile exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPile) ||
		!strings.Contains(stdout.String(), "style=pile") ||
		!strings.Contains(stdout.String(), "count=16") ||
		!strings.Contains(stdout.String(), "submeshes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	dataPile, err := os.ReadFile(outPile)
	if err != nil {
		t.Fatalf("read pile glb: %v", err)
	}
	gPile, err := gltf.Load(dataPile, nil)
	if err != nil {
		t.Fatalf("gltf.Load pile failed: %v", err)
	}
	if len(gPile.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials for pile, got %d", len(gPile.Materials))
	}
}

func TestMeshCoinCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "coin"},
		{"gen", "mesh", "coin", "extra.glb", "-o", outPath},
		{"gen", "mesh", "coin", "-style", "ingot", "-o", outPath},
		{"gen", "mesh", "coin", "-radius", "-0.05", "-o", outPath},
		{"gen", "mesh", "coin", "-count", "0", "-o", outPath},
		{"gen", "mesh", "coin", "-count", "41", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "coin", "-metal-color", "gold", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad metal-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "coin", "-accent-color", "#1234", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad accent-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
