package texv

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexVignetteCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "decal.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(17, 17, color.NRGBA{R: 200, G: 120, B: 60, A: 255}))

	// Default alpha border fade with JSON output.
	outAlpha := filepath.Join(dir, "decal_alpha.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texvignette", inPath,
		"-o", outAlpha,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texvignette alpha exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tvigResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texvignette" || doc.Width != 17 || doc.Height != 17 ||
		doc.Shape != "circle" || doc.Mode != "alpha" || doc.MaxBorderAlpha != 0 ||
		doc.MeanFalloff <= 0 || doc.Output != outAlpha {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	gotAlpha := clikittest.ReadNRGBA(t, outAlpha)
	if got := gotAlpha.NRGBAAt(8, 8); got != (color.NRGBA{R: 200, G: 120, B: 60, A: 255}) {
		t.Fatalf("alpha center = %+v, want (200,120,60,255)", got)
	}
	if got := gotAlpha.NRGBAAt(0, 0).A; got != 0 {
		t.Fatalf("alpha corner A = %d, want 0", got)
	}

	// Superellipse + color blend + text output.
	outColor := filepath.Join(dir, "card_color.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texvignette", inPath,
		"-shape", "superellipse",
		"-roundness", "6",
		"-mode", "color",
		"-color", "#112233",
		"-o", outColor,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texvignette color exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outColor) ||
		!strings.Contains(stdout.String(), "shape=superellipse") ||
		!strings.Contains(stdout.String(), "mode=color") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotColor := clikittest.ReadNRGBA(t, outColor)
	if got := gotColor.NRGBAAt(0, 0); got != (color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}) {
		t.Fatalf("color corner = %+v, want (17,34,51,255)", got)
	}

	// Box shape with invert cutout in alpha mode.
	outInvert := filepath.Join(dir, "portal_cutout.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texvignette", inPath,
		"-shape", "box",
		"-mode", "alpha",
		"-invert",
		"-o", outInvert,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texvignette invert exit %d, stderr=%s", code, stderr.String())
	}
	var invDoc tvigResult
	if err := json.Unmarshal(stdout.Bytes(), &invDoc); err != nil {
		t.Fatalf("unmarshal invert json: %v", err)
	}
	if !invDoc.Invert || invDoc.Shape != "box" || invDoc.MaxBorderAlpha != 255 {
		t.Fatalf("unexpected invert doc: %+v", invDoc)
	}
	gotInv := clikittest.ReadNRGBA(t, outInvert)
	if got := gotInv.NRGBAAt(8, 8).A; got != 0 {
		t.Fatalf("invert center alpha = %d, want 0", got)
	}
	if got := gotInv.NRGBAAt(0, 8).A; got != 255 {
		t.Fatalf("invert border alpha = %d, want 255", got)
	}
}

func TestTexVignetteCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texvignette"},
		{"texvignette", inPath},
		{"texvignette", inPath, "-shape", "hex", "-o", outPath},
		{"texvignette", inPath, "-mode", "add", "-o", outPath},
		{"texvignette", inPath, "-radius", "-0.1", "-o", outPath},
		{"texvignette", inPath, "-radius", "1.5", "-o", outPath},
		{"texvignette", inPath, "-softness", "0", "-o", outPath},
		{"texvignette", inPath, "-softness", "1.5", "-o", outPath},
		{"texvignette", inPath, "-strength", "-0.2", "-o", outPath},
		{"texvignette", inPath, "-strength", "1.2", "-o", outPath},
		{"texvignette", inPath, "-power", "0", "-o", outPath},
		{"texvignette", inPath, "-roundness", "0.5", "-o", outPath},
		{"texvignette", inPath, "-center-x", "1.5", "-o", outPath},
		{"texvignette", inPath, "-center-y", "-0.5", "-o", outPath},
		{"texvignette", inPath, "-color", "nothex", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
