package texca

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCamoCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "hex_cyber.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "camo",
		"-width", "128",
		"-height", "96",
		"-pattern", "hex",
		"-palette", "cyber",
		"-scale", "4",
		"-sharpness", "1.0",
		"-grain", "0.0",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex camo exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcamResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "hex" || doc.Palette != "cyber" ||
		doc.Width != 128 || doc.Height != 96 || doc.Scale != 4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.UniqueColors < 2 || doc.UniqueColors > 4 {
		t.Fatalf("expected compact 2..4 palette colors for hard hex camo, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.15 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with default woodland preset.
	woodlandOut := filepath.Join(dir, "woodland.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "camo",
		"-width", "64",
		"-height", "64",
		"-pattern", "woodland",
		"-palette", "woodland",
		"-scale", "3",
		"-o", woodlandOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex camo text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), woodlandOut) ||
		!strings.Contains(stdout.String(), "pattern=woodland") ||
		!strings.Contains(stdout.String(), "palette=woodland") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotWoodland := clikittest.ReadNRGBA(t, woodlandOut)
	if gotWoodland.Bounds().Dx() != 64 || gotWoodland.Bounds().Dy() != 64 {
		t.Fatalf("unexpected woodland size: %v", gotWoodland.Bounds())
	}
}

func TestTexCamoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "camo"},
		{"gen", "tex", "camo", "extra-arg", "-o", outPath},
		{"gen", "tex", "camo", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "camo", "-palette", "unknown", "-o", outPath},
		{"gen", "tex", "camo", "-width", "8", "-o", outPath},
		{"gen", "tex", "camo", "-width", "5000", "-o", outPath},
		{"gen", "tex", "camo", "-height", "4", "-o", outPath},
		{"gen", "tex", "camo", "-scale", "0", "-o", outPath},
		{"gen", "tex", "camo", "-scale", "64", "-o", outPath},
		{"gen", "tex", "camo", "-sharpness", "-0.1", "-o", outPath},
		{"gen", "tex", "camo", "-sharpness", "1.5", "-o", outPath},
		{"gen", "tex", "camo", "-grain", "-0.1", "-o", outPath},
		{"gen", "tex", "camo", "-grain", "0.8", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Usage error with -json produces one valid JSON failure envelope on stdout.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "camo", "-pattern", "bad", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("invalid pattern exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
