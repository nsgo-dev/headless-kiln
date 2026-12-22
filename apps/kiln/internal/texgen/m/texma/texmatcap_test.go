package texma

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexMatcapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "chrome.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "matcap",
		"-out", outPath,
		"-size", "128",
		"-preset", "chrome",
		"-roughness", "0.12",
		"-rim-strength", "0.8",
		"-key-azimuth", "-40",
		"-key-elevation", "50",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmatcap exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmcpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Size != 128 || doc.Preset != "chrome" {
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
	if code := Run([]string{
		"gen", "tex", "matcap",
		"-out", toonOut,
		"-size", "64",
		"-preset", "toon",
		"-base-color", "#E06040",
		"-rim-color", "#FFF0C0",
		"-toon-steps", "4",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmatcap plain mode exit %d, stderr=%s", code, stderr.String())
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
			args:     []string{"gen", "tex", "matcap", "-preset", "clay"},
			wantCode: ExitUsage,
		},
		{
			name:     "extra-positional",
			args:     []string{"gen", "tex", "matcap", "-out", outPath, "extra.png"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-preset",
			args:     []string{"gen", "tex", "matcap", "-out", outPath, "-preset", "marble", "-json"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-size",
			args:     []string{"gen", "tex", "matcap", "-out", outPath, "-size", "16"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-roughness",
			args:     []string{"gen", "tex", "matcap", "-out", outPath, "-roughness", "0.001"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-toon-steps",
			args:     []string{"gen", "tex", "matcap", "-out", outPath, "-toon-steps", "1"},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid-base-color",
			args:     []string{"gen", "tex", "matcap", "-out", outPath, "-base-color", "not-a-color", "-json"},
			wantCode: ExitFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("exit %d, want %d (stdout=%q stderr=%q)", code, tc.wantCode, stdout.String(), stderr.String())
			}
		})
	}
}
