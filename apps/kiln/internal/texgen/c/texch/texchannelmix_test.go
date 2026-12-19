package texch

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

func TestTexChannelMixCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 200, G: 100, B: 40, A: 210}))

	// Preset swap-rb with -json swaps R and B and preserves alpha.
	swapOut := filepath.Join(dir, "swap.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texchannelmix", "-in", inPath, "-out", swapOut, "-preset", "swap-rb", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texchannelmix swap-rb exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tcmxResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texchannelmix" || doc.Width != 8 || doc.Height != 8 || doc.Preset != "swap-rb" || doc.Output != swapOut || doc.Mix != 1.0 || doc.Linear {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	swapImg := clikittest.ReadNRGBA(t, swapOut)
	p := swapImg.NRGBAAt(0, 0)
	if p.R != 40 || p.G != 100 || p.B != 200 || p.A != 210 {
		t.Fatalf("swap-rb pixel = %+v, want {R:40 G:100 B:200 A:210}", p)
	}

	// Preset override: swap-rb with explicit -red "1,0,0" keeps red unchanged while blue becomes original red.
	overrideOut := filepath.Join(dir, "override.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texchannelmix", "-in", inPath, "-out", overrideOut, "-preset", "swap-rb", "-red", "1,0,0", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texchannelmix override exit %d, stderr=%s", code, stderr.String())
	}
	overImg := clikittest.ReadNRGBA(t, overrideOut)
	op := overImg.NRGBAAt(0, 0)
	if op.R != 200 || op.G != 100 || op.B != 200 || op.A != 210 {
		t.Fatalf("override pixel = %+v, want {R:200 G:100 B:200 A:210}", op)
	}

	// Plain text output with custom matrix, offset, mix, linear, and normalize-rows.
	customOut := filepath.Join(dir, "custom.png")
	stdout.Reset()
	stderr.Reset()
	args := []string{
		"texchannelmix",
		"-in", inPath,
		"-out", customOut,
		"-red", "2,2,0",
		"-green", "0,1,0",
		"-blue", "0,0,1",
		"-offset", "0.05,0,-0.05",
		"-mix", "0.5",
		"-linear",
		"-normalize-rows",
	}
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texchannelmix plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), customOut) || !strings.Contains(stdout.String(), "preset=custom") || !strings.Contains(stdout.String(), "linear=true") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestTexChannelMixCLIUsageAndFailureErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	usageCases := [][]string{
		{"texchannelmix"},
		{"texchannelmix", "-in", inPath},
		{"texchannelmix", "-out", outPath},
		{"texchannelmix", "-in", inPath, "-out", outPath, "extra"},
		{"texchannelmix", "-in", inPath, "-out", outPath, "-preset", "bogus"},
		{"texchannelmix", "-in", inPath, "-out", outPath, "-red", "1,0"},
		{"texchannelmix", "-in", inPath, "-out", outPath, "-green", "a,b,c"},
		{"texchannelmix", "-in", inPath, "-out", outPath, "-blue", "1,2,3,4"},
		{"texchannelmix", "-in", inPath, "-out", outPath, "-offset", "2,0,0"},
		{"texchannelmix", "-in", inPath, "-out", outPath, "-offset", "0,-1.5,0"},
		{"texchannelmix", "-in", inPath, "-out", outPath, "-mix", "-0.1"},
		{"texchannelmix", "-in", inPath, "-out", outPath, "-mix", "1.5"},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed with valid -json error envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texchannelmix", "-in", filepath.Join(dir, "missing.png"), "-out", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var doc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("missing input json unmarshal: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Command != "texchannelmix" || doc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", doc)
	}
}
