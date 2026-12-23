package texca

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCarbonCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "carbon_albedo.png")
	outHeight := filepath.Join(dir, "carbon_height.png")
	outRoughness := filepath.Join(dir, "carbon_roughness.png")
	outAnisotropy := filepath.Join(dir, "carbon_anisotropy.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "carbon",
		"-width", "96",
		"-height", "64",
		"-style", "twill",
		"-mode", "albedo",
		"-scale", "8",
		"-clearcoat", "0.85",
		"-color1", "#1B1E24",
		"-color2", "#4C5562",
		"-seed", "23",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRoughness,
		"-out-anisotropy", outAnisotropy,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex carbon exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "twill" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 8 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight ||
		doc.OutRoughness != outRoughness || doc.OutAnisotropy != outAnisotropy {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.MeanRoughness <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	gotAlbedo := clikittest.ReadNRGBA(t, outAlbedo)
	if gotAlbedo.Bounds().Dx() != 96 || gotAlbedo.Bounds().Dy() != 64 {
		t.Fatalf("unexpected albedo size: %v", gotAlbedo.Bounds())
	}

	for _, p := range []string{outHeight, outRoughness, outAnisotropy} {
		img := clikittest.ReadNRGBA(t, p)
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s: unexpected size %v", p, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Text mode with forged style and anisotropy mode.
	forgedOut := filepath.Join(dir, "forged_aniso.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "carbon",
		"-width", "64",
		"-height", "64",
		"-style", "forged",
		"-mode", "anisotropy",
		"-clearcoat", "0.9",
		"-o", forgedOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex carbon forged anisotropy exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), forgedOut) || !strings.Contains(stdout.String(), "style=forged") || !strings.Contains(stdout.String(), "mode=anisotropy") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexCarbonCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-o", []string{"gen", "tex", "carbon"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "carbon", "-o", outPath, "extra"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "carbon", "-style", "fiberglass", "-o", outPath}, ExitUsage},
		{"bad-mode", []string{"gen", "tex", "carbon", "-mode", "normal", "-o", outPath}, ExitUsage},
		{"bad-width", []string{"gen", "tex", "carbon", "-width", "4", "-o", outPath}, ExitUsage},
		{"bad-scale", []string{"gen", "tex", "carbon", "-scale", "0", "-o", outPath}, ExitUsage},
		{"bad-clearcoat", []string{"gen", "tex", "carbon", "-clearcoat", "1.5", "-o", outPath}, ExitUsage},
		{"bad-color1", []string{"gen", "tex", "carbon", "-color1", "nope", "-o", outPath}, ExitFailed},
		{"bad-color2", []string{"gen", "tex", "carbon", "-color2", "#12345", "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.wantCode {
				t.Fatalf("%s: got exit %d, want %d (stderr=%s)", tc.name, code, tc.wantCode, stderr.String())
			}
		})
	}
}
