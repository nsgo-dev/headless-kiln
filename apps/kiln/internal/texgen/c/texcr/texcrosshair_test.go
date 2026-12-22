package texcr

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCrosshairCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "crosshair.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "crosshair",
		"-out", outPath,
		"-size", "96",
		"-style", "circle",
		"-color", "#00ff88",
		"-outline-color", "#111111",
		"-thickness", "2.5",
		"-outline", "1.5",
		"-gap", "6",
		"-length", "20",
		"-center-dot=true",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcrosshair exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrhResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
		t.Fatalf("unexpected doc header: %+v", doc)
	}
	if doc.Size != 96 || doc.Style != "circle" || doc.Color != "#00ff88" || !doc.CenterDot || doc.OpaquePixels <= 0 {
		t.Fatalf("unexpected report fields: %+v", doc.TexCrosshairReport)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected image bounds: %v", got.Bounds())
	}
	if corner := got.NRGBAAt(0, 0); corner.A != 0 {
		t.Fatalf("expected transparent corner, got %+v", corner)
	}

	// Plain text mode with center-dot disabled on cross style.
	plainOut := filepath.Join(dir, "sniper.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "crosshair",
		"-out", plainOut,
		"-style", "cross",
		"-center-dot=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcrosshair text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plainOut) || !strings.Contains(stdout.String(), "cross 128x128") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	plainImg := clikittest.ReadNRGBA(t, plainOut)
	if center := plainImg.NRGBAAt(64, 64); center.A != 0 {
		t.Fatalf("expected transparent center pixel with -center-dot=false, got %+v", center)
	}
}

func TestTexCrosshairCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "crosshair"},
		{"gen", "tex", "crosshair", "extra-arg", "-out", outPath},
		{"gen", "tex", "crosshair", "-out", outPath, "-size", "8"},
		{"gen", "tex", "crosshair", "-out", outPath, "-size", "2048"},
		{"gen", "tex", "crosshair", "-out", outPath, "-style", "unknown"},
		{"gen", "tex", "crosshair", "-out", outPath, "-color", "badhex"},
		{"gen", "tex", "crosshair", "-out", outPath, "-outline-color", "#12345"},
		{"gen", "tex", "crosshair", "-out", outPath, "-thickness", "0"},
		{"gen", "tex", "crosshair", "-out", outPath, "-thickness", "-2"},
		{"gen", "tex", "crosshair", "-out", outPath, "-outline", "-1"},
		{"gen", "tex", "crosshair", "-out", outPath, "-gap", "-1"},
		{"gen", "tex", "crosshair", "-out", outPath, "-length", "0"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
