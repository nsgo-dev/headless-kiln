package texl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexLeatherCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "saddle.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "leather",
		"-width", "96",
		"-height", "64",
		"-style", "stitched",
		"-preset", "oxblood-red",
		"-scale", "12",
		"-wear", "0.35",
		"-seed", "17",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex leather exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tltrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "stitched" || doc.Preset != "oxblood-red" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 12 || doc.HeightMap {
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

	// Text mode with -heightmap and crocodile hide.
	hmOut := filepath.Join(dir, "croc_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "leather",
		"-width", "64",
		"-height", "64",
		"-style", "crocodile",
		"-preset", "emerald-hide",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex leather heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "mode=crocodile") || !strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}
}

func TestTexLeatherCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "leather"},
		{"gen", "tex", "leather", "extra-arg", "-o", outPath},
		{"gen", "tex", "leather", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "leather", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "leather", "-width", "8", "-o", outPath},
		{"gen", "tex", "leather", "-height", "8192", "-o", outPath},
		{"gen", "tex", "leather", "-scale", "1", "-o", outPath},
		{"gen", "tex", "leather", "-scale", "128", "-o", outPath},
		{"gen", "tex", "leather", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "leather", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
