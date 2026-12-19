package texl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexLensFlareCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sun.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texlensflare",
		"-out", outPath,
		"-size", "96",
		"-preset", "sun",
		"-color", "#FFC466",
		"-rays", "10",
		"-blades", "6",
		"-intensity", "1.2",
		"-chromatic", "0.45",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlensflare exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tlflResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texlensflare" || doc.Preset != "sun" || doc.Size != 96 || doc.Rays != 10 || doc.Blades != 6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.PeakLuma <= 0.5 {
		t.Fatalf("unexpectedly low PeakLuma: %.4f", doc.PeakLuma)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected image size: %v", got.Bounds())
	}
	corner := got.NRGBAAt(0, 0)
	if corner.R != 0 || corner.G != 0 || corner.B != 0 || corner.A != 255 {
		t.Fatalf("unexpected corner pixel: %+v", corner)
	}

	// Text mode with transparent background and bokeh preset.
	bokehOut := filepath.Join(dir, "bokeh.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texlensflare",
		"-out", bokehOut,
		"-size", "64",
		"-preset", "bokeh",
		"-blades", "8",
		"-transparent",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlensflare text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), bokehOut) || !strings.Contains(stdout.String(), "preset=bokeh") || !strings.Contains(stdout.String(), "transparent=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	bokehImg := clikittest.ReadNRGBA(t, bokehOut)
	if bokehImg.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("expected transparent corner alpha=0, got %d", bokehImg.NRGBAAt(0, 0).A)
	}
}

func TestTexLensFlareCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"texlensflare"},
		{"texlensflare", "extra-arg", "-out", outPath},
		{"texlensflare", "-size", "16", "-out", outPath},
		{"texlensflare", "-size", "4096", "-out", outPath},
		{"texlensflare", "-preset", "unknown", "-out", outPath},
		{"texlensflare", "-rays", "1", "-out", outPath},
		{"texlensflare", "-rays", "64", "-out", outPath},
		{"texlensflare", "-blades", "2", "-out", outPath},
		{"texlensflare", "-blades", "16", "-out", outPath},
		{"texlensflare", "-intensity", "0", "-out", outPath},
		{"texlensflare", "-intensity", "-1", "-out", outPath},
		{"texlensflare", "-chromatic", "-0.1", "-out", outPath},
		{"texlensflare", "-chromatic", "1.5", "-out", outPath},
		{"texlensflare", "-color", "badhex", "-out", outPath},
		{"texlensflare", "-color", "#12345", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
