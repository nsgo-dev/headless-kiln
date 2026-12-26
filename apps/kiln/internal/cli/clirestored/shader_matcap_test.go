package clirestored

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
)

// runMatcap runs the MatCap generator alone, as gen tex shader runs it for its -finish values.
func runMatcap(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return clikit.Run([]*clikit.Command{{Name: "texshader", Define: tmcpDefine}}, args, stdin, stdout, stderr)
}

func TestTexMatcapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "chrome.png")

	var stdout, stderr bytes.Buffer
	if code := runMatcap([]string{
		"gen", "tex", "shader",
		"-o", outPath,
		"-size", "128",
		"-type", "matcap", "-finish", "studio-chrome",
		"-roughness", "0.12",
		"-rim-strength", "0.8",
		"-key-azimuth", "-40",
		"-key-elevation", "50",
		"-json",
	}, nil, &stdout, &stderr); code != clikit.ExitOK {
		t.Fatalf("gen tex shader exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmcpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Size != 128 || doc.Preset != "studio-chrome" {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.Roughness != 0.12 || doc.RimStrength != 0.8 || doc.Metallic != 1.0 {
		t.Fatalf("unexpected material metrics: %+v", doc)
	}
	if doc.MeanLuma <= 0 || doc.PeakLuma <= doc.MeanLuma {
		t.Fatalf("expected non-zero contrast, got meanLuma=%.4f peakLuma=%.4f", doc.MeanLuma, doc.PeakLuma)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 128 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Plain text mode with toon preset and explicit color overrides.
	toonOut := filepath.Join(dir, "toon.png")
	stdout.Reset()
	stderr.Reset()
	if code := runMatcap([]string{
		"gen", "tex", "shader",
		"-o", toonOut,
		"-size", "64",
		"-finish", "toon",
		"-base-color", "#E06040",
		"-rim-color", "#FFF0C0",
		"-toon-steps", "4",
	}, nil, &stdout, &stderr); code != clikit.ExitOK {
		t.Fatalf("gen tex shader plain mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), toonOut) || !strings.Contains(stdout.String(), "preset=toon") || !strings.Contains(stdout.String(), "toon=4") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestTexMatcapCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{
			name:     "missing-out",
			args:     []string{"gen", "tex", "shader", "-finish", "studio-clay"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "extra-positional",
			args:     []string{"gen", "tex", "shader", "-o", outPath, "extra.png"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-finish",
			args:     []string{"gen", "tex", "shader", "-o", outPath, "-finish", "marble", "-json"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "other-type",
			args:     []string{"gen", "tex", "shader", "-o", outPath, "-type", "rim-lut"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-size",
			args:     []string{"gen", "tex", "shader", "-o", outPath, "-size", "16"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-roughness",
			args:     []string{"gen", "tex", "shader", "-o", outPath, "-roughness", "0.001"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-toon-steps",
			args:     []string{"gen", "tex", "shader", "-o", outPath, "-toon-steps", "1"},
			wantCode: clikit.ExitUsage,
		},
		{
			name:     "invalid-base-color",
			args:     []string{"gen", "tex", "shader", "-o", outPath, "-base-color", "not-a-color", "-json"},
			wantCode: clikit.ExitFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runMatcap(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("exit %d, want %d (stdout=%q stderr=%q)", code, tc.wantCode, stdout.String(), stderr.String())
			}
		})
	}
}
