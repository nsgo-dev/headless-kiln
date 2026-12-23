package texd

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexDirtCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "dirt_albedo.png")
	outHeight := filepath.Join(dir, "dirt_height.png")
	outRough := filepath.Join(dir, "dirt_rough.png")
	outMask := filepath.Join(dir, "dirt_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "dirt",
		"-width", "96",
		"-height", "64",
		"-style", "loam",
		"-mode", "albedo",
		"-scale", "6",
		"-pebbles", "0.4",
		"-wet", "0.35",
		"-color1", "#785438",
		"-color2", "#3a2518",
		"-seed", "29",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex dirt exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tdrtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "loam" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 6 || doc.Pebbles != 0.4 || doc.Wet != 0.35 || doc.Seed != 29 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.MeanRoughness <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	gotAlbedo := clikittest.ReadNRGBA(t, outAlbedo)
	if gotAlbedo.Bounds().Dx() != 96 || gotAlbedo.Bounds().Dy() != 64 {
		t.Fatalf("unexpected albedo size: %v", gotAlbedo.Bounds())
	}
	for _, auxPath := range []string{outHeight, outRough, outMask} {
		img := clikittest.ReadNRGBA(t, auxPath)
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 64 {
			t.Fatalf("unexpected aux map size for %s: %v", auxPath, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", auxPath, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Plain text output across another style & mode.
	outCracked := filepath.Join(dir, "cracked_rough.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "dirt",
		"-width", "64",
		"-height", "64",
		"-style", "cracked",
		"-mode", "roughness",
		"-wet", "0.5",
		"-o", outCracked,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex dirt cracked exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCracked) || !strings.Contains(stdout.String(), "style=cracked") || !strings.Contains(stdout.String(), "mode=roughness") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexDirtCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "dirt"},
		{"gen", "tex", "dirt", "extra-arg", "-o", outPath},
		{"gen", "tex", "dirt", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "dirt", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "dirt", "-width", "0", "-o", outPath},
		{"gen", "tex", "dirt", "-width", "8192", "-o", outPath},
		{"gen", "tex", "dirt", "-height", "0", "-o", outPath},
		{"gen", "tex", "dirt", "-height", "8192", "-o", outPath},
		{"gen", "tex", "dirt", "-scale", "0.5", "-o", outPath},
		{"gen", "tex", "dirt", "-scale", "100", "-o", outPath},
		{"gen", "tex", "dirt", "-pebbles", "-0.1", "-o", outPath},
		{"gen", "tex", "dirt", "-pebbles", "1.5", "-o", outPath},
		{"gen", "tex", "dirt", "-wet", "-0.1", "-o", outPath},
		{"gen", "tex", "dirt", "-wet", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "dirt", "-color1", "zzzzzz", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid color: expected ExitFailed, got %d", code)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("expected valid JSON error envelope: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected fail envelope: %+v", failDoc)
	}
}
