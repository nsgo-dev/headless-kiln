package texr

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

func TestTexRoughnessCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			v := uint8((x * 255) / 31)
			if y >= 16 && (x+y)%2 == 0 {
				v = 255 - v
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. JSON mode with preset "metal".
	outPath := filepath.Join(dir, "metal_rough.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texroughness",
		"-in", inPath,
		"-out", outPath,
		"-preset", "metal",
		"-radius", "3",
		"-contrast", "1.1",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texroughness exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc trghRoughnessResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texroughness" || doc.Width != 32 || doc.Height != 32 {
		t.Fatalf("unexpected doc header: %+v", doc)
	}
	if doc.Preset != "metal" || doc.Min != 0.12 || doc.Max != 0.45 || doc.VarianceWeight != 0.45 || doc.Smoothness {
		t.Fatalf("unexpected metal preset report: %+v", doc)
	}
	if doc.Output != outPath || doc.Input != inPath {
		t.Fatalf("unexpected paths: %+v", doc)
	}
	const tol = 1.0/255.0 + 1e-6
	if doc.ActualMin < 0.12-tol || doc.ActualMax > 0.45+tol {
		t.Fatalf("actual range [%.4f, %.4f] out of metal bounds [0.12, 0.45]", doc.ActualMin, doc.ActualMax)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	for y := range 32 {
		for x := range 32 {
			c := got.NRGBAAt(x, y)
			if c.R != c.G || c.G != c.B || c.A != 255 {
				t.Fatalf("pixel (%d,%d) not grayscale opaque RGBA: %+v", x, y, c)
			}
		}
	}

	// 2. Plain text mode with smoothness=true and explicit min/max override on stone preset.
	smoothPath := filepath.Join(dir, "stone_smooth.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texroughness",
		"-in", inPath,
		"-out", smoothPath,
		"-preset", "stone",
		"-min", "0.50",
		"-max", "0.90",
		"-smoothness",
		"-invert-luma=false",
		"-wrap=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texroughness smoothness exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), smoothPath) || !strings.Contains(stdout.String(), "smoothness=true") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	smoothImg := clikittest.ReadNRGBA(t, smoothPath)
	for y := range 32 {
		for x := range 32 {
			v := float64(smoothImg.NRGBAAt(x, y).R) / 255.0
			if v < 0.10-tol || v > 0.50+tol {
				t.Fatalf("smoothness pixel (%d,%d) %.4f out of [0.10, 0.50]", x, y, v)
			}
		}
	}

	// 3. Verify -min override alone keeps preset -max.
	overridePath := filepath.Join(dir, "override.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texroughness",
		"-in", inPath,
		"-out", overridePath,
		"-preset", "wet",
		"-min", "0.02",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texroughness override exit %d, stderr=%s", code, stderr.String())
	}
	var ovDoc trghRoughnessResult
	if err := json.Unmarshal(stdout.Bytes(), &ovDoc); err != nil {
		t.Fatalf("unmarshal override json: %v", err)
	}
	if math.Abs(ovDoc.Min-0.02) > 1e-6 || math.Abs(ovDoc.Max-0.30) > 1e-6 {
		t.Fatalf("expected wet override [0.02, 0.30], got [%.4f, %.4f]", ovDoc.Min, ovDoc.Max)
	}
}

func TestTexRoughnessCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texroughness"},
		{"texroughness", "-in", inPath},
		{"texroughness", "-out", outPath},
		{"texroughness", "-in", inPath, "-out", outPath, "extra"},
		{"texroughness", "-in", inPath, "-out", outPath, "-preset", "invalid"},
		{"texroughness", "-in", inPath, "-out", outPath, "-min", "0.8", "-max", "0.2"},
		{"texroughness", "-in", inPath, "-out", outPath, "-min", "-0.1"},
		{"texroughness", "-in", inPath, "-out", outPath, "-max", "1.2"},
		{"texroughness", "-in", inPath, "-out", outPath, "-variance", "-0.1"},
		{"texroughness", "-in", inPath, "-out", outPath, "-variance", "1.5"},
		{"texroughness", "-in", inPath, "-out", outPath, "-radius", "0"},
		{"texroughness", "-in", inPath, "-out", outPath, "-radius", "17"},
		{"texroughness", "-in", inPath, "-out", outPath, "-contrast", "0"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file with -json returns ExitFailed and valid JSON error envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texroughness",
		"-in", filepath.Join(dir, "missing.png"),
		"-out", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("expected valid json error envelope: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Error == "" {
		t.Fatalf("expected OK=false with error message, got %+v", errDoc)
	}
}
