package texg

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexGradientCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "particle_glow.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "gradient",
		"-type", "quadratic-sphere",
		"-stops", "0:#112233,0.5:#ff6600,1:#ffffff",
		"-dither",
		"-angle", "30",
		"-center-x", "0.5",
		"-center-y", "0.5",
		"-scale", "1.2",
		"-repeat", "clamp",
		"-alpha-from-fac",
		"-width", "96",
		"-height", "64",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex gradient exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tgradResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Type != "quadratic-sphere" || doc.Repeat != "clamp" ||
		doc.Width != 96 || doc.Height != 64 || doc.StopCount != 3 || !doc.Dither || !doc.AlphaFromFac {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode using -size shorthand and pingpong repeat.
	diamondOut := filepath.Join(dir, "diamond.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "gradient",
		"-type", "diamond",
		"-repeat", "pingpong",
		"-invert",
		"-size", "64",
		"-o", diamondOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex gradient text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), diamondOut) || !strings.Contains(stdout.String(), "type=diamond") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotDiamond := clikittest.ReadNRGBA(t, diamondOut)
	if gotDiamond.Bounds().Dx() != 64 || gotDiamond.Bounds().Dy() != 64 {
		t.Fatalf("unexpected diamond size: %v", gotDiamond.Bounds())
	}
}

func TestTexGradientCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "gradient"},
		{"gen", "tex", "gradient", "extra-arg", "-o", outPath},
		{"gen", "tex", "gradient", "-type", "unknown", "-o", outPath},
		{"gen", "tex", "gradient", "-repeat", "mirror", "-o", outPath},
		{"gen", "tex", "gradient", "-size", "0", "-o", outPath},
		{"gen", "tex", "gradient", "-width", "0", "-o", outPath},
		{"gen", "tex", "gradient", "-height", "8192", "-o", outPath},
		{"gen", "tex", "gradient", "-center-x", "-0.1", "-o", outPath},
		{"gen", "tex", "gradient", "-center-y", "1.5", "-o", outPath},
		{"gen", "tex", "gradient", "-scale", "0", "-o", outPath},
		{"gen", "tex", "gradient", "-scale", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
