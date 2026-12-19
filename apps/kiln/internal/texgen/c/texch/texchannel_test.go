package texch

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexChannelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 100, G: 200, B: 50, A: 120})
	src.SetNRGBA(1, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	src.SetNRGBA(0, 1, color.NRGBA{R: 0, G: 255, B: 0, A: 64})
	src.SetNRGBA(1, 1, color.NRGBA{R: 0, G: 0, B: 255, A: 0})
	clikittest.WriteNRGBA(t, inPath, src)

	// Expressions + -json
	exprOut := filepath.Join(dir, "expr.png")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texchannel",
		"-in", inPath,
		"-out", exprOut,
		"-r", "1-g",
		"-g", "luma",
		"-b", "0.5",
		"-a", "1",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("texchannel expr exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tchxResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texchannel" || doc.Width != 2 || doc.Height != 2 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Input != inPath || doc.Output != exprOut {
		t.Fatalf("unexpected paths: %+v", doc)
	}
	if doc.R != "1-g" || doc.G != "luma" || doc.B != "0.5" || doc.A != "1" {
		t.Fatalf("unexpected channel exprs: %+v", doc)
	}

	gotExpr := clikittest.ReadNRGBA(t, exprOut)
	if px := gotExpr.NRGBAAt(0, 0); px.R != 55 || px.B != 128 || px.A != 255 {
		t.Fatalf("unexpected pixel (0,0): %+v", px)
	}

	// Swizzle + invert + plain text output
	swizOut := filepath.Join(dir, "swiz.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"texchannel",
		"-in", inPath,
		"-out", swizOut,
		"-swizzle", "bgra",
		"-invert", "r",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("texchannel swizzle exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), swizOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotSwiz := clikittest.ReadNRGBA(t, swizOut)
	// (0,0) src=(100,200,50,120) -> bgra=(50,200,100,120) -> invert r=(205,200,100,120)
	if px := gotSwiz.NRGBAAt(0, 0); px != (color.NRGBA{R: 205, G: 200, B: 100, A: 120}) {
		t.Fatalf("unexpected swizzle+invert pixel (0,0): %+v", px)
	}
}

func TestTexChannelCLIUsageAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(2, 2, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	usageCases := [][]string{
		{"texchannel"},
		{"texchannel", "-in", inPath},
		{"texchannel", "-out", outPath},
		{"texchannel", "-in", inPath, "-out", outPath, "extra"},
		{"texchannel", "-in", inPath, "-out", outPath, "-r", "bogus"},
		{"texchannel", "-in", inPath, "-out", outPath, "-swizzle", "rgb"},
		{"texchannel", "-in", inPath, "-out", outPath, "-invert", "z"},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed and valid JSON with -json
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texchannel", "-in", filepath.Join(dir, "missing.png"), "-out", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed", code)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "texchannel" || errDoc.Error == "" {
		t.Fatalf("unexpected error doc: %+v", errDoc)
	}
}
