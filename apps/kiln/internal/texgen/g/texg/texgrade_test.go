package texg

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexGradeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	redPath := filepath.Join(dir, "red.png")
	clikittest.WriteNRGBA(t, redPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 255, G: 0, B: 0, A: 200}))

	grayPath := filepath.Join(dir, "gray.png")
	clikittest.WriteNRGBA(t, grayPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	// Hue shift +120 with -json turns red into green and preserves alpha.
	greenOut := filepath.Join(dir, "green.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texgrade", redPath, "-hue", "120", "-json", "-o", greenOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgrade hue exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tgrdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texgrade" || doc.Width != 8 || doc.Height != 8 || doc.Output != greenOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, greenOut)
	if p := got.NRGBAAt(0, 0); p != (color.NRGBA{R: 0, G: 255, B: 0, A: 200}) {
		t.Fatalf("hue +120 pixel = %+v, want {0 255 0 200}", p)
	}

	// Plain text output with combined grading flags and JPEG output.
	warmOut := filepath.Join(dir, "warm.jpg")
	stdout.Reset()
	stderr.Reset()
	args := []string{
		"texgrade", grayPath,
		"-brightness", "0.05",
		"-contrast", "1.2",
		"-gamma", "0.9",
		"-temp", "0.5",
		"-tint", "#ffd0a0",
		"-tint-strength", "0.4",
		"-levels-in", "0.1,0.9",
		"-o", warmOut,
	}
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgrade combined exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), warmOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}

	// Invert + saturation 0 via CLI.
	invOut := filepath.Join(dir, "inv.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texgrade", redPath, "-saturation", "0", "-invert", "-o", invOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgrade invert exit %d, stderr=%s", code, stderr.String())
	}
	invImg := clikittest.ReadNRGBA(t, invOut)
	if p := invImg.NRGBAAt(0, 0); p != (color.NRGBA{R: 0, G: 0, B: 0, A: 200}) {
		t.Fatalf("sat=0 + invert on red = %+v, want {0 0 0 200}", p)
	}
}

func TestTexGradeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texgrade"},
		{"texgrade", inPath},
		{"texgrade", inPath, "-hue", "250", "-o", outPath},
		{"texgrade", inPath, "-saturation", "-0.1", "-o", outPath},
		{"texgrade", inPath, "-value", "5", "-o", outPath},
		{"texgrade", inPath, "-brightness", "2", "-o", outPath},
		{"texgrade", inPath, "-contrast", "4", "-o", outPath},
		{"texgrade", inPath, "-gamma", "0.01", "-o", outPath},
		{"texgrade", inPath, "-temp", "-2", "-o", outPath},
		{"texgrade", inPath, "-tint", "not-hex", "-o", outPath},
		{"texgrade", inPath, "-tint-strength", "1.5", "-o", outPath},
		{"texgrade", inPath, "-levels-in", "0.5", "-o", outPath},
		{"texgrade", inPath, "-levels-in", "0.8,0.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed and emits a valid -json failure document.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texgrade", filepath.Join(dir, "missing.png"), "-json", "-o", outPath}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var doc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("missing input json unmarshal: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Command != "texgrade" || doc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", doc)
	}
}
