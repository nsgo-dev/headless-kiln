package texd

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexDecalCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bullet-hole.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "decal",
		"-width", "128",
		"-height", "96",
		"-type", "bullet-hole",
		"-radius", "0.78",
		"-intensity", "0.95",
		"-detail", "16",
		"-color", "#52525B",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex decal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tdclResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Type != "bullet-hole" ||
		doc.Width != 128 || doc.Height != 96 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.BorderMaxAlpha != 0 {
		t.Fatalf("expected borderMaxAlpha == 0, got %+v", doc)
	}
	if doc.OpaqueFraction <= 0 || doc.MeanAlpha <= 0 {
		t.Fatalf("unexpected alpha metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}
	if corner := got.NRGBAAt(0, 0); corner.A != 0 {
		t.Fatalf("expected transparent corner, got %+v", corner)
	}

	// Text mode with glass-crack decal.
	glassOut := filepath.Join(dir, "glass-crack.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "decal",
		"-width", "96",
		"-height", "96",
		"-type", "glass-crack",
		"-o", glassOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex decal text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), glassOut) || !strings.Contains(stdout.String(), "type=glass-crack") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotGlass := clikittest.ReadNRGBA(t, glassOut)
	if gotGlass.Bounds().Dx() != 96 || gotGlass.Bounds().Dy() != 96 {
		t.Fatalf("unexpected glass output size: %v", gotGlass.Bounds())
	}
}

func TestTexDecalCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "decal"},
		{"gen", "tex", "decal", "extra-arg", "-o", outPath},
		{"gen", "tex", "decal", "-type", "unknown", "-o", outPath},
		{"gen", "tex", "decal", "-width", "16", "-o", outPath},
		{"gen", "tex", "decal", "-width", "5000", "-o", outPath},
		{"gen", "tex", "decal", "-height", "8", "-o", outPath},
		{"gen", "tex", "decal", "-radius", "0.05", "-o", outPath},
		{"gen", "tex", "decal", "-radius", "0.99", "-o", outPath},
		{"gen", "tex", "decal", "-intensity", "0.05", "-o", outPath},
		{"gen", "tex", "decal", "-intensity", "1.5", "-o", outPath},
		{"gen", "tex", "decal", "-detail", "1", "-o", outPath},
		{"gen", "tex", "decal", "-detail", "100", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "decal", "-color", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
