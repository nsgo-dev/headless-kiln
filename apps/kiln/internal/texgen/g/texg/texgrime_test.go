package texg

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexGrimeCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()

	// Standalone grayscale mask with -json.
	maskOut := filepath.Join(dir, "streaks.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "grime",
		"-width", "64",
		"-height", "64",
		"-style", "streaks",
		"-amount", "0.6",
		"-scale", "5",
		"-streak-length", "0.8",
		"-seed", "12",
		"-out", maskOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgrime standalone exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tgrmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != maskOut ||
		doc.Width != 64 || doc.Height != 64 || doc.Style != "streaks" ||
		doc.Seed != 12 || doc.Composited || doc.MeanMask <= 0 || doc.GrimeFraction <= 0 {
		t.Fatalf("unexpected standalone doc: %+v", doc)
	}

	maskImg := clikittest.ReadNRGBA(t, maskOut)
	if maskImg.Bounds().Dx() != 64 || maskImg.Bounds().Dy() != 64 {
		t.Fatalf("unexpected mask bounds: %v", maskImg.Bounds())
	}
	c := maskImg.NRGBAAt(32, 32)
	if c.R != c.G || c.G != c.B || c.A != 255 {
		t.Fatalf("expected grayscale opaque mask pixel, got %+v", c)
	}

	// Composited mode onto a white base image (plain text output).
	inPath := filepath.Join(dir, "base.png")
	base := image.NewNRGBA(image.Rect(0, 0, 48, 48))
	for y := range 48 {
		for x := range 48 {
			base.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, base)

	compOut := filepath.Join(dir, "composited.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "grime",
		"-in", inPath,
		"-style", "ground",
		"-amount", "0.65",
		"-color", "#2b3a22",
		"-seed", "7",
		"-out", compOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgrime composited exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), compOut) ||
		!strings.Contains(stdout.String(), "style=ground") ||
		!strings.Contains(stdout.String(), "composited=true") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	compImg := clikittest.ReadNRGBA(t, compOut)
	if compImg.Bounds().Dx() != 48 || compImg.Bounds().Dy() != 48 {
		t.Fatalf("unexpected composited bounds: %v", compImg.Bounds())
	}

	// Composited with -mask-only outputs grayscale mask.
	maskOnlyOut := filepath.Join(dir, "maskonly.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "grime",
		"-in", inPath,
		"-style", "soot",
		"-mask-only",
		"-out", maskOnlyOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgrime mask-only exit %d, stderr=%s", code, stderr.String())
	}
	var maskDoc tgrmResult
	if err := json.Unmarshal(stdout.Bytes(), &maskDoc); err != nil {
		t.Fatalf("unmarshal mask-only json: %v\n%s", err, stdout.String())
	}
	if !maskDoc.OK || maskDoc.Composited || maskDoc.Width != 48 || maskDoc.Height != 48 || maskDoc.Style != "soot" {
		t.Fatalf("unexpected mask-only doc: %+v", maskDoc)
	}
}

func TestTexGrimeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "grime"},
		{"gen", "tex", "grime", "extra-arg", "-out", outPath},
		{"gen", "tex", "grime", "-style", "bogus", "-out", outPath},
		{"gen", "tex", "grime", "-width", "0", "-out", outPath},
		{"gen", "tex", "grime", "-height", "-5", "-out", outPath},
		{"gen", "tex", "grime", "-amount", "-0.1", "-out", outPath},
		{"gen", "tex", "grime", "-amount", "1.5", "-out", outPath},
		{"gen", "tex", "grime", "-scale", "0", "-out", outPath},
		{"gen", "tex", "grime", "-streak-length", "2.0", "-out", outPath},
		{"gen", "tex", "grime", "-color", "red", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
