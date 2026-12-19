package texbl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexBlur2DCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")

	src := image.NewNRGBA(image.Rect(0, 0, 21, 21))
	for y := range 21 {
		for x := range 21 {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	src.SetNRGBA(10, 10, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	clikittest.WriteNRGBA(t, inPath, src)

	// Gaussian + -wrap + -json.
	gaussOut := filepath.Join(dir, "gauss.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texblur2d", "-in", inPath, "-out", gaussOut, "-mode", "gaussian", "-radius", "2.5", "-wrap", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texblur2d gaussian exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tb2dResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texblur2d" || doc.Mode != "gaussian" || doc.Width != 21 || doc.Height != 21 || !doc.Wrap || doc.Output != gaussOut || doc.MeanDelta <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	gotGauss := clikittest.ReadNRGBA(t, gaussOut)
	if gotGauss.NRGBAAt(10, 10).R >= 255 || gotGauss.NRGBAAt(11, 10).R == 0 {
		t.Fatalf("expected blurred center dot in %s", gaussOut)
	}

	// Box mode (plain text output).
	boxOut := filepath.Join(dir, "box.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texblur2d", "-in", inPath, "-out", boxOut, "-mode", "box", "-radius", "2", "-iterations", "2"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texblur2d box exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), boxOut) || !strings.Contains(stdout.String(), "mode=box") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Motion mode.
	motionOut := filepath.Join(dir, "motion.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texblur2d", "-in", inPath, "-out", motionOut, "-mode", "motion", "-radius", "8", "-angle", "0", "-samples", "16", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texblur2d motion exit %d, stderr=%s", code, stderr.String())
	}
	gotMotion := clikittest.ReadNRGBA(t, motionOut)
	if gotMotion.NRGBAAt(12, 10).R == 0 || gotMotion.NRGBAAt(10, 12).R != 0 {
		t.Fatalf("expected horizontal motion smear only")
	}

	// Zoom mode.
	zoomOut := filepath.Join(dir, "zoom.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texblur2d", "-in", inPath, "-out", zoomOut, "-mode", "zoom", "-strength", "0.3", "-center-x", "0.25", "-center-y", "0.5", "-samples", "12"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texblur2d zoom exit %d, stderr=%s", code, stderr.String())
	}

	// Spin mode with default angle (0 -> 15).
	spinOut := filepath.Join(dir, "spin.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texblur2d", "-in", inPath, "-out", spinOut, "-mode", "spin", "-samples", "12", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texblur2d spin exit %d, stderr=%s", code, stderr.String())
	}
	var spinDoc tb2dResult
	if err := json.Unmarshal(stdout.Bytes(), &spinDoc); err != nil {
		t.Fatalf("unmarshal spin json: %v\n%s", err, stdout.String())
	}
	if spinDoc.Angle != 15.0 {
		t.Fatalf("expected default spin angle 15, got %v", spinDoc.Angle)
	}
}

func TestTexBlur2DCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texblur2d"},
		{"texblur2d", "-in", inPath},
		{"texblur2d", "-out", outPath},
		{"texblur2d", "extra-pos", "-in", inPath, "-out", outPath},
		{"texblur2d", "-in", inPath, "-out", outPath, "-mode", "bogus"},
		{"texblur2d", "-in", inPath, "-out", outPath, "-radius", "0"},
		{"texblur2d", "-in", inPath, "-out", outPath, "-radius", "-1"},
		{"texblur2d", "-in", inPath, "-out", outPath, "-iterations", "0"},
		{"texblur2d", "-in", inPath, "-out", outPath, "-iterations", "9"},
		{"texblur2d", "-in", inPath, "-out", outPath, "-strength", "-0.1"},
		{"texblur2d", "-in", inPath, "-out", outPath, "-strength", "1.5"},
		{"texblur2d", "-in", inPath, "-out", outPath, "-mode", "zoom", "-strength", "0"},
		{"texblur2d", "-in", inPath, "-out", outPath, "-samples", "1"},
		{"texblur2d", "-in", inPath, "-out", outPath, "-samples", "200"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
