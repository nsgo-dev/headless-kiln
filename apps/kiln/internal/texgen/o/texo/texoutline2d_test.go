package texo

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

func TestTexOutline2DCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")

	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	for y := 8; y < 16; y++ {
		for x := 8; x < 16; x++ {
			src.SetNRGBA(x, y, red)
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Round mode with -expand and -json output.
	roundOut := filepath.Join(dir, "round.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texoutline2d",
		"-in", inPath,
		"-out", roundOut,
		"-mode", "round",
		"-thickness", "2",
		"-feather", "0.5",
		"-color", "#FFFFFF",
		"-expand",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texoutline2d round exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc to2dResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texoutline2d" || doc.Mode != "round" ||
		doc.SrcWidth != 24 || doc.SrcHeight != 24 || doc.OutWidth != 30 || doc.OutHeight != 30 ||
		doc.Color != "#ffffff" || !doc.Expand || doc.OutlineOnly || doc.OutlinePixels == 0 ||
		doc.Output != roundOut {
		t.Fatalf("unexpected round doc: %+v", doc)
	}
	gotRound := clikittest.ReadNRGBA(t, roundOut)
	if gotRound.Bounds().Dx() != 30 || gotRound.Bounds().Dy() != 30 {
		t.Fatalf("expected 30x30 expanded png, got %v", gotRound.Bounds())
	}

	// 2. Pixel4 mode with -outline-only and plain text output.
	px4Out := filepath.Join(dir, "pixel4.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texoutline2d",
		"-in", inPath,
		"-out", px4Out,
		"-mode", "pixel4",
		"-thickness", "1",
		"-color", "#00ff00",
		"-outline-only",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texoutline2d pixel4 exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), px4Out) ||
		!strings.Contains(stdout.String(), "mode=pixel4") ||
		!strings.Contains(stdout.String(), "outlinePixels=32") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotPx4 := clikittest.ReadNRGBA(t, px4Out)
	if gotPx4.NRGBAAt(11, 11).A != 0 {
		t.Fatalf("expected transparent center with -outline-only, got %+v", gotPx4.NRGBAAt(11, 11))
	}
	if gotPx4.NRGBAAt(7, 7).A != 0 {
		t.Fatalf("expected transparent corner in pixel4, got %+v", gotPx4.NRGBAAt(7, 7))
	}
	if got, want := gotPx4.NRGBAAt(11, 7), (color.NRGBA{R: 0, G: 255, B: 0, A: 255}); got != want {
		t.Fatalf("edge pixel mismatch: got %+v, want %+v", got, want)
	}

	// 3. Inner mode with -json.
	innerOut := filepath.Join(dir, "inner.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texoutline2d",
		"-in", inPath,
		"-out", innerOut,
		"-mode", "inner",
		"-thickness", "1",
		"-feather", "0",
		"-color", "#ffff00",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texoutline2d inner exit %d, stderr=%s", code, stderr.String())
	}
	var innerDoc to2dResult
	if err := json.Unmarshal(stdout.Bytes(), &innerDoc); err != nil {
		t.Fatalf("unmarshal inner json: %v\n%s", err, stdout.String())
	}
	if !innerDoc.OK || innerDoc.Mode != "inner" || innerDoc.OutlinePixels != 28 {
		t.Fatalf("unexpected inner doc: %+v", innerDoc)
	}
}

func TestTexOutline2DCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 255, G: 255, B: 255, A: 255}))

	cases := [][]string{
		{"texoutline2d"},
		{"texoutline2d", "-in", inPath},
		{"texoutline2d", "-out", outPath},
		{"texoutline2d", "-in", inPath, "-out", outPath, "extra"},
		{"texoutline2d", "-in", inPath, "-out", outPath, "-mode", "invalid"},
		{"texoutline2d", "-in", inPath, "-out", outPath, "-thickness", "0"},
		{"texoutline2d", "-in", inPath, "-out", outPath, "-thickness", "-2"},
		{"texoutline2d", "-in", inPath, "-out", outPath, "-color", "red"},
		{"texoutline2d", "-in", inPath, "-out", outPath, "-alpha-threshold", "0"},
		{"texoutline2d", "-in", inPath, "-out", outPath, "-alpha-threshold", "256"},
		{"texoutline2d", "-in", inPath, "-out", outPath, "-feather", "-0.5"},
		{"texoutline2d", "-in", inPath, "-out", outPath, "-feather", "9"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file should fail with ExitFailed and valid JSON when -json is set.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texoutline2d",
		"-in", filepath.Join(dir, "missing.png"),
		"-out", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texoutline2d" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}
}
