package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexFlowCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "curl.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texflow",
		"-mode", "curl",
		"-size", "96x64",
		"-scale", "4",
		"-octaves", "3",
		"-strength", "0.9",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texflow exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tflwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texflow" || doc.Mode != "curl" || doc.Width != 96 || doc.Height != 64 || doc.Scale != 4 || doc.Octaves != 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.SeamMAE > 0.1 || doc.MeanDivergence > 0.5 {
		t.Fatalf("unexpectedly high curl seam/divergence: seam=%.4f div=%.4f", doc.SeamMAE, doc.MeanDivergence)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected image size: %v", got.Bounds())
	}

	// Text mode with vortex, flip-y, blue-speed=false, and square -size.
	vortexOut := filepath.Join(dir, "vortex.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texflow",
		"-mode", "vortex",
		"-size", "64",
		"-spiral", "0.3",
		"-center-x", "0.4",
		"-center-y", "0.6",
		"-flip-y",
		"-blue-speed=false",
		"-o", vortexOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texflow text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), vortexOut) || !strings.Contains(stdout.String(), "vortex 64x64") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	vortexImg := clikittest.ReadNRGBA(t, vortexOut)
	if vortexImg.Pix[2] != 128 {
		t.Fatalf("expected blue channel 128 with -blue-speed=false, got %d", vortexImg.Pix[2])
	}
}

func TestTexFlowCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"texflow"},
		{"texflow", "extra-arg", "-o", outPath},
		{"texflow", "-mode", "unknown", "-o", outPath},
		{"texflow", "-width", "8", "-o", outPath},
		{"texflow", "-height", "4096", "-o", outPath},
		{"texflow", "-size", "not-a-size", "-o", outPath},
		{"texflow", "-size", "8x8", "-o", outPath},
		{"texflow", "-scale", "0", "-o", outPath},
		{"texflow", "-scale", "100", "-o", outPath},
		{"texflow", "-octaves", "0", "-o", outPath},
		{"texflow", "-octaves", "7", "-o", outPath},
		{"texflow", "-strength", "0", "-o", outPath},
		{"texflow", "-strength", "-1", "-o", outPath},
		{"texflow", "-turbulence", "-0.1", "-o", outPath},
		{"texflow", "-spiral", "-1.5", "-o", outPath},
		{"texflow", "-spiral", "1.5", "-o", outPath},
		{"texflow", "-center-x", "-0.1", "-o", outPath},
		{"texflow", "-center-y", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
