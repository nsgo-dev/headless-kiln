package texsr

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

func TestTexSRGBCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "midgray.png")
	const w, h = 16, 16
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(w, h, color.NRGBA{R: 188, G: 188, B: 188, A: 200}))

	// 1. Default to-linear mode with -json.
	linOut := filepath.Join(dir, "linear.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texsrgb",
		"-in", inPath,
		"-out", linOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsrgb to-linear exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsrgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texsrgb" || doc.Mode != "to-linear" ||
		doc.Width != w || doc.Height != h || doc.Input != inPath || doc.Output != linOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MeanLumaAfter >= doc.MeanLumaBefore {
		t.Fatalf("expected luma drop in to-linear: before=%v after=%v", doc.MeanLumaBefore, doc.MeanLumaAfter)
	}
	gotLin := clikittest.ReadNRGBA(t, linOut).NRGBAAt(8, 8)
	if gotLin.R < 127 || gotLin.R > 129 || gotLin.A != 200 {
		t.Fatalf("expected linear mid-gray ~(128,128,128,200), got %+v", gotLin)
	}

	// 2. ACES tone mapping with exposure and plain text output.
	acesOut := filepath.Join(dir, "aces.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texsrgb",
		"-in", linOut,
		"-out", acesOut,
		"-mode", "aces",
		"-exposure", "1.0",
		"-affect-alpha",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsrgb aces exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), acesOut) || !strings.Contains(stdout.String(), "mode=aces") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
	gotACES := clikittest.ReadNRGBA(t, acesOut).NRGBAAt(8, 8)
	if gotACES.R <= gotLin.R || gotACES.A == 200 {
		t.Fatalf("expected aces +1 stop to brighten RGB and transform alpha, got %+v", gotACES)
	}
}

func TestTexSRGBCLIUsageAndRuntimeErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texsrgb"},
		{"texsrgb", "-in", inPath},
		{"texsrgb", "-out", outPath},
		{"texsrgb", "extra.png", "-in", inPath, "-out", outPath},
		{"texsrgb", "-in", inPath, "-out", outPath, "-mode", "invalid"},
		{"texsrgb", "-in", inPath, "-out", outPath, "-gamma", "0"},
		{"texsrgb", "-in", inPath, "-out", outPath, "-gamma", "-2.2"},
		{"texsrgb", "-in", inPath, "-out", outPath, "-exposure", "-7"},
		{"texsrgb", "-in", inPath, "-out", outPath, "-exposure", "7"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Non-PNG output extension returns ExitFailed with JSON error envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texsrgb", "-in", inPath, "-out", filepath.Join(dir, "out.jpg"), "-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad extension: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Error == "" {
		t.Fatalf("expected failed json envelope, got %+v", errDoc)
	}
}
