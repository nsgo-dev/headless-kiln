package texn

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func tn2aoTestPitImage(w, h int, cx, cy, pitR, depth float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dx := float64(x) - cx
			dy := float64(y) - cy
			r := math.Hypot(dx, dy)
			nx, ny, nz := 0.0, 0.0, 1.0
			if r > 0 && r < pitR {
				scale := 2.0 * depth / (pitR * pitR)
				nx = -scale * dx
				ny = scale * dy
				nz = 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen
				ny *= invLen
				nz *= invLen
			}
			enc := func(v float64) uint8 {
				return uint8(math.Round(v*127.0 + 128.0))
			}
			img.SetNRGBA(x, y, color.NRGBA{R: enc(nx), G: enc(ny), B: enc(nz), A: 255})
		}
	}
	return img
}

func TestTexNormal2AOCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "normal.png")
	clikittest.WriteNRGBA(t, inPath, tn2aoTestPitImage(48, 48, 24, 24, 9, 9))

	outPath := filepath.Join(dir, "ao.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texnormal2ao",
		"-in", inPath,
		"-out", outPath,
		"-radius", "12",
		"-directions", "16",
		"-strength", "1.4",
		"-power", "1.1",
		"-bias", "0.05",
		"-flip-y=false",
		"-wrap=true",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texnormal2ao exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tn2aoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texnormal2ao" || doc.Width != 48 || doc.Height != 48 || doc.Radius != 12 || doc.Directions != 16 || doc.FlipY || !doc.Wrap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Input != inPath || doc.Output != outPath {
		t.Fatalf("unexpected paths: in=%q out=%q", doc.Input, doc.Output)
	}
	if !(doc.MinAO < doc.MeanAO && doc.MeanAO < doc.MaxAO) {
		t.Fatalf("expected MinAO < MeanAO < MaxAO, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	center := got.NRGBAAt(24, 24)
	rim := got.NRGBAAt(2, 2)
	if center.A != 255 || center.R != center.G || center.G != center.B {
		t.Fatalf("expected opaque grayscale center pixel, got %+v", center)
	}
	if center.R >= rim.R {
		t.Fatalf("expected pit center darker than flat rim: center=%d rim=%d", center.R, rim.R)
	}

	// Plain text mode.
	plainOut := filepath.Join(dir, "ao_plain.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texnormal2ao",
		"-in", inPath,
		"-out", plainOut,
		"-wrap=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texnormal2ao plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plainOut) || !strings.Contains(stdout.String(), "wrap=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestTexNormal2AOCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))

	cases := [][]string{
		{"texnormal2ao"},
		{"texnormal2ao", "-in", inPath},
		{"texnormal2ao", "-out", outPath},
		{"texnormal2ao", "extra", "-in", inPath, "-out", outPath},
		{"texnormal2ao", "-in", inPath, "-out", outPath, "-radius", "0"},
		{"texnormal2ao", "-in", inPath, "-out", outPath, "-radius", "65"},
		{"texnormal2ao", "-in", inPath, "-out", outPath, "-directions", "3"},
		{"texnormal2ao", "-in", inPath, "-out", outPath, "-directions", "65"},
		{"texnormal2ao", "-in", inPath, "-out", outPath, "-strength", "0"},
		{"texnormal2ao", "-in", inPath, "-out", outPath, "-power", "0"},
		{"texnormal2ao", "-in", inPath, "-out", outPath, "-bias", "-0.1"},
		{"texnormal2ao", "-in", inPath, "-out", outPath, "-bias", "0.6"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file should exit ExitFailed and still emit valid JSON with -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texnormal2ao",
		"-in", filepath.Join(dir, "missing.png"),
		"-out", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed; stderr=%s", code, stderr.String())
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("missing input json unmarshal: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "texnormal2ao" || errDoc.Error == "" {
		t.Fatalf("unexpected error json doc: %+v", errDoc)
	}
}
