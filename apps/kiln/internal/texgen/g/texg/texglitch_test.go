package texg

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

func TestTexGlitchCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.png")
	src := image.NewNRGBA(image.Rect(0, 0, 48, 32))
	for y := range 32 {
		for x := range 48 {
			r := uint8((x * 255) / 47)
			g := uint8((y * 255) / 31)
			b := uint8(((x ^ y) * 7) % 256)
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 90
			}
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON output in cyber mode.
	cyberOut := filepath.Join(dir, "cyber.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texglitch", inPath,
		"-mode", "cyber",
		"-intensity", "0.75",
		"-slices", "10",
		"-shift", "14",
		"-rgb-split", "5",
		"-scanlines", "0.3",
		"-noise", "0.15",
		"-seed", "42",
		"-mix", "0.9",
		"-o", cyberOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texglitch cyber exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tgltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texglitch" || doc.Width != 48 || doc.Height != 32 ||
		doc.Mode != "cyber" || doc.Intensity != 0.75 || doc.SlicesApplied != 10 ||
		doc.MeanDelta <= 0 || doc.MaxDelta <= 0 || doc.Output != cyberOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	gotCyber := clikittest.ReadNRGBA(t, cyberOut)
	if gotCyber.NRGBAAt(0, 0).A != 90 || gotCyber.NRGBAAt(20, 16).A != 255 {
		t.Fatalf("expected alpha preserved (0,0)=%d (20,16)=%d",
			gotCyber.NRGBAAt(0, 0).A, gotCyber.NRGBAAt(20, 16).A)
	}

	// Text output in vhs mode.
	vhsOut := filepath.Join(dir, "vhs.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texglitch", inPath,
		"-mode", "vhs",
		"-seed", "9",
		"-o", vhsOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texglitch vhs exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), vhsOut) ||
		!strings.Contains(stdout.String(), "mode=vhs") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// Identity check with -intensity 0.
	idOut := filepath.Join(dir, "identity.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texglitch", inPath,
		"-mode", "datamosh",
		"-intensity", "0",
		"-o", idOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texglitch identity exit %d, stderr=%s", code, stderr.String())
	}
	gotID := clikittest.ReadNRGBA(t, idOut)
	if !bytes.Equal(gotID.Pix, src.Pix) {
		t.Fatal("expected -intensity 0 CLI output to match input pixels")
	}
}

func TestTexGlitchCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texglitch"},
		{"texglitch", inPath},
		{"texglitch", inPath, "-mode", "vaporwave", "-o", outPath},
		{"texglitch", inPath, "-intensity", "-0.1", "-o", outPath},
		{"texglitch", inPath, "-intensity", "1.1", "-o", outPath},
		{"texglitch", inPath, "-slices", "-1", "-o", outPath},
		{"texglitch", inPath, "-slices", "200", "-o", outPath},
		{"texglitch", inPath, "-shift", "-1", "-o", outPath},
		{"texglitch", inPath, "-shift", "300", "-o", outPath},
		{"texglitch", inPath, "-rgb-split", "-1", "-o", outPath},
		{"texglitch", inPath, "-rgb-split", "100", "-o", outPath},
		{"texglitch", inPath, "-scanlines", "-0.1", "-o", outPath},
		{"texglitch", inPath, "-scanlines", "1.5", "-o", outPath},
		{"texglitch", inPath, "-noise", "-0.1", "-o", outPath},
		{"texglitch", inPath, "-noise", "1.5", "-o", outPath},
		{"texglitch", inPath, "-mix", "-0.1", "-o", outPath},
		{"texglitch", inPath, "-mix", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed with JSON envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texglitch", filepath.Join(dir, "missing.png"),
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("missing input json envelope: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texglitch" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}
}
