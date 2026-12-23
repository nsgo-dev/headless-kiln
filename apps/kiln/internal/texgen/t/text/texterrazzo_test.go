package text

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexTerrazzoCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "lobby_albedo.png")
	outHeight := filepath.Join(dir, "lobby_height.png")
	outRough := filepath.Join(dir, "lobby_rough.png")
	outMask := filepath.Join(dir, "lobby_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "terrazzo",
		"-width", "64",
		"-height", "64",
		"-style", "brass",
		"-mode", "albedo",
		"-density", "1.2",
		"-chip-scale", "1.1",
		"-grid", "2",
		"-base-color", "#eae3d4",
		"-seed", "29",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex terrazzo exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc ttrzResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "brass" || doc.Mode != "albedo" ||
		doc.Width != 64 || doc.Height != 64 || doc.Grid != 2 || doc.Density != 1.2 || doc.ChipScale != 1.1 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.ChipCount < 20 || doc.ChipFraction <= 0.1 || doc.SeamMAE > 0.12 {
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

	// Text mode with dark style and roughness primary mode.
	darkRough := filepath.Join(dir, "dark_rough.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "terrazzo",
		"-width", "48",
		"-height", "48",
		"-style", "dark",
		"-mode", "roughness",
		"-o", darkRough,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex terrazzo dark roughness exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), darkRough) || !strings.Contains(stdout.String(), "style=dark") || !strings.Contains(stdout.String(), "mode=roughness") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexTerrazzoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "terrazzo"},
		{"gen", "tex", "terrazzo", "extra-arg", "-o", outPath},
		{"gen", "tex", "terrazzo", "-style", "invalid", "-o", outPath},
		{"gen", "tex", "terrazzo", "-mode", "invalid", "-o", outPath},
		{"gen", "tex", "terrazzo", "-width", "0", "-o", outPath},
		{"gen", "tex", "terrazzo", "-height", "-8", "-o", outPath},
		{"gen", "tex", "terrazzo", "-width", "8192", "-o", outPath},
		{"gen", "tex", "terrazzo", "-density", "0.1", "-o", outPath},
		{"gen", "tex", "terrazzo", "-density", "2.5", "-o", outPath},
		{"gen", "tex", "terrazzo", "-chip-scale", "0.2", "-o", outPath},
		{"gen", "tex", "terrazzo", "-chip-scale", "3.0", "-o", outPath},
		{"gen", "tex", "terrazzo", "-grid", "0", "-o", outPath},
		{"gen", "tex", "terrazzo", "-grid", "20", "-o", outPath},
		{"gen", "tex", "terrazzo", "-base-color", "not-hex", "-o", outPath},
		{"gen", "tex", "terrazzo", "-base-color", "#12345", "-o", outPath},
		{"gen", "tex", "terrazzo", "-base-color", "#gggggg", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
