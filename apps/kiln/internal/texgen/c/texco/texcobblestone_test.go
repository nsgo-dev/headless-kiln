package texco

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCobblestoneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "plaza_albedo.png")
	outHeight := filepath.Join(dir, "plaza_height.png")
	outRough := filepath.Join(dir, "plaza_rough.png")
	outMask := filepath.Join(dir, "plaza_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "cobblestone",
		"-width", "64",
		"-height", "64",
		"-pattern", "cobble",
		"-mode", "albedo",
		"-scale", "6",
		"-jitter", "0.8",
		"-gap", "0.09",
		"-roundness", "0.6",
		"-moss", "0.5",
		"-color1", "#9a948a",
		"-color2", "#59554e",
		"-mortar-color", "#2f2c27",
		"-seed", "29",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex cobblestone exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcblsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "cobble" || doc.Mode != "albedo" ||
		doc.Width != 64 || doc.Height != 64 || doc.Scale != 6 || doc.Moss != 0.5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.StoneFraction <= 0.2 || doc.MossFraction <= 0.0 || doc.SeamMAE > 0.10 {
		t.Fatalf("unexpected metrics: %+v", doc)
	}

	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 64 || got.Bounds().Dy() != 64 {
			t.Fatalf("unexpected output size for %s: %v", p, got.Bounds())
		}
	}

	// Verify grayscale companion maps are strictly grayscale.
	for _, p := range []string{outHeight, outRough, outMask} {
		got := clikittest.ReadNRGBA(t, p)
		for i := 0; i < len(got.Pix); i += 4 {
			if got.Pix[i] != got.Pix[i+1] || got.Pix[i+1] != got.Pix[i+2] {
				t.Fatalf("expected grayscale pixel in %s, got (%d,%d,%d)", p, got.Pix[i], got.Pix[i+1], got.Pix[i+2])
			}
		}
	}

	// Text mode with fan pattern and height primary mode.
	fanHeight := filepath.Join(dir, "fan_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "cobblestone",
		"-width", "48",
		"-height", "48",
		"-pattern", "fan",
		"-mode", "height",
		"-scale", "6",
		"-o", fanHeight,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex cobblestone fan height exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), fanHeight) || !strings.Contains(stdout.String(), "pattern=fan") || !strings.Contains(stdout.String(), "mode=height") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexCobblestoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "cobblestone"},
		{"gen", "tex", "cobblestone", "extra-arg", "-o", outPath},
		{"gen", "tex", "cobblestone", "-pattern", "invalid", "-o", outPath},
		{"gen", "tex", "cobblestone", "-mode", "invalid", "-o", outPath},
		{"gen", "tex", "cobblestone", "-width", "0", "-o", outPath},
		{"gen", "tex", "cobblestone", "-height", "-8", "-o", outPath},
		{"gen", "tex", "cobblestone", "-width", "8192", "-o", outPath},
		{"gen", "tex", "cobblestone", "-scale", "0", "-o", outPath},
		{"gen", "tex", "cobblestone", "-scale", "100", "-o", outPath},
		{"gen", "tex", "cobblestone", "-jitter", "-0.1", "-o", outPath},
		{"gen", "tex", "cobblestone", "-jitter", "1.5", "-o", outPath},
		{"gen", "tex", "cobblestone", "-gap", "-0.01", "-o", outPath},
		{"gen", "tex", "cobblestone", "-gap", "0.5", "-o", outPath},
		{"gen", "tex", "cobblestone", "-roundness", "1.2", "-o", outPath},
		{"gen", "tex", "cobblestone", "-moss", "-0.2", "-o", outPath},
		{"gen", "tex", "cobblestone", "-moss", "1.2", "-o", outPath},
		{"gen", "tex", "cobblestone", "-color1", "not-hex", "-o", outPath},
		{"gen", "tex", "cobblestone", "-color2", "#12345", "-o", outPath},
		{"gen", "tex", "cobblestone", "-mortar-color", "#gggggg", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
