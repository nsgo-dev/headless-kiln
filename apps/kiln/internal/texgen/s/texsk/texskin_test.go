package texsk

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSkinCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "reptile.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "skin",
		"-width", "96",
		"-height", "64",
		"-mode", "reptile",
		"-finish", "orc-green",
		"-scale", "16",
		"-blemishes", "0.35",
		"-depth", "0.65",
		"-seed", "17",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex skin exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsknResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "reptile" || doc.Preset != "orc-green" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 16 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.SeamlessEdgeDiff > 0.12 {
		t.Fatalf("unexpected metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with -heightmap and undead decay.
	hmOut := filepath.Join(dir, "undead_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "skin",
		"-width", "64",
		"-height", "64",
		"-mode", "undead",
		"-finish", "undead-ash",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex skin heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "mode=undead") || !strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}
}

func TestTexSkinCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "skin"},
		{"gen", "tex", "skin", "extra-arg", "-o", outPath},
		{"gen", "tex", "skin", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "skin", "-finish", "unknown", "-o", outPath},
		{"gen", "tex", "skin", "-width", "16", "-o", outPath},
		{"gen", "tex", "skin", "-height", "8192", "-o", outPath},
		{"gen", "tex", "skin", "-scale", "2", "-o", outPath},
		{"gen", "tex", "skin", "-scale", "128", "-o", outPath},
		{"gen", "tex", "skin", "-blemishes", "-0.1", "-o", outPath},
		{"gen", "tex", "skin", "-blemishes", "1.5", "-o", outPath},
		{"gen", "tex", "skin", "-depth", "0.01", "-o", outPath},
		{"gen", "tex", "skin", "-depth", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
