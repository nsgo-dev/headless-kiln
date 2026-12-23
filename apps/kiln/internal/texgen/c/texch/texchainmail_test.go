package texch

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexChainmailCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "chain_albedo.png")
	outHeight := filepath.Join(dir, "chain_height.png")
	outMetallic := filepath.Join(dir, "chain_metallic.png")
	outRoughness := filepath.Join(dir, "chain_roughness.png")
	outMask := filepath.Join(dir, "chain_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "chainmail",
		"-width", "96",
		"-height", "64",
		"-pattern", "european",
		"-mode", "albedo",
		"-rows", "6",
		"-cols", "8",
		"-wire", "0.26",
		"-rust", "0.2",
		"-transparent",
		"-metal-color", "#C4CCD4",
		"-bg-color", "#1E1A18",
		"-rust-color", "#8E431F",
		"-seed", "23",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-metallic", outMetallic,
		"-out-roughness", outRoughness,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex chainmail exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tchmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "european" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 64 || !doc.Transparent {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutMetallic != outMetallic ||
		doc.OutRoughness != outRoughness || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.Coverage <= 0.1 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	gotAlbedo := clikittest.ReadNRGBA(t, outAlbedo)
	if gotAlbedo.Bounds().Dx() != 96 || gotAlbedo.Bounds().Dy() != 64 {
		t.Fatalf("unexpected albedo size: %v", gotAlbedo.Bounds())
	}
	var hasZeroAlpha, hasFullAlpha bool
	for i := 3; i < len(gotAlbedo.Pix); i += 4 {
		if gotAlbedo.Pix[i] == 0 {
			hasZeroAlpha = true
		}
		if gotAlbedo.Pix[i] == 255 {
			hasFullAlpha = true
		}
	}
	if !hasZeroAlpha || !hasFullAlpha {
		t.Fatalf("expected transparent cutout pixels (A=0) and solid links (A=255)")
	}

	for _, p := range []string{outHeight, outMetallic, outRoughness, outMask} {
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

	// Text mode with scale pattern and height mode.
	scaleOut := filepath.Join(dir, "scale_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "chainmail",
		"-width", "64",
		"-height", "64",
		"-pattern", "scale",
		"-mode", "height",
		"-o", scaleOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex chainmail scale height exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), scaleOut) || !strings.Contains(stdout.String(), "pattern=scale") || !strings.Contains(stdout.String(), "mode=height") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexChainmailCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-o", []string{"gen", "tex", "chainmail"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "chainmail", "-o", outPath, "extra"}, ExitUsage},
		{"bad-pattern", []string{"gen", "tex", "chainmail", "-pattern", "platemail", "-o", outPath}, ExitUsage},
		{"bad-mode", []string{"gen", "tex", "chainmail", "-mode", "normal", "-o", outPath}, ExitUsage},
		{"bad-width", []string{"gen", "tex", "chainmail", "-width", "4", "-o", outPath}, ExitUsage},
		{"bad-rows", []string{"gen", "tex", "chainmail", "-rows", "0", "-o", outPath}, ExitUsage},
		{"bad-wire", []string{"gen", "tex", "chainmail", "-wire", "0.9", "-o", outPath}, ExitUsage},
		{"bad-rust", []string{"gen", "tex", "chainmail", "-rust", "2.0", "-o", outPath}, ExitUsage},
		{"bad-hex-color", []string{"gen", "tex", "chainmail", "-metal-color", "nope", "-o", outPath}, ExitFailed},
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
