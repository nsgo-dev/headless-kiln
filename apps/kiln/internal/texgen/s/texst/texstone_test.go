package texst

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexStoneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "canyon.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "stone",
		"-width", "96",
		"-height", "64",
		"-mode", "canyon",
		"-finish", "red-canyon",
		"-scale", "8",
		"-sharpness", "0.75",
		"-moss", "0.2",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex stone exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tstnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "canyon" || doc.Preset != "red-canyon" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 8 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.MeanLuminance >= 1 {
		t.Fatalf("expected mean luminance in (0,1), got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.15 {
		t.Fatalf("expected low seamless edge diff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with heightmap and basalt mode.
	hmOut := filepath.Join(dir, "basalt_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "stone",
		"-width", "64",
		"-height", "64",
		"-mode", "basalt",
		"-finish", "obsidian-basalt",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex stone heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "mode=basalt") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}

	// Preset mossy-cliff applies default moss when -moss is omitted, and respects explicit -moss 0.
	mossDefaultOut := filepath.Join(dir, "moss_default.png")
	mossZeroOut := filepath.Join(dir, "moss_zero.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "stone", "-width", "64", "-height", "64", "-finish", "mossy-cliff", "-o", mossDefaultOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mossy-cliff default exit %d, stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "stone", "-width", "64", "-height", "64", "-finish", "mossy-cliff", "-moss", "0", "-o", mossZeroOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mossy-cliff zero exit %d, stderr=%s", code, stderr.String())
	}
	imgDef := clikittest.ReadNRGBA(t, mossDefaultOut)
	imgZero := clikittest.ReadNRGBA(t, mossZeroOut)
	if bytes.Equal(imgDef.Pix, imgZero.Pix) {
		t.Fatalf("expected mossy-cliff default moss to differ from explicit -moss 0")
	}
}

func TestTexStoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "stone"},
		{"gen", "tex", "stone", "extra-arg", "-o", outPath},
		{"gen", "tex", "stone", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "stone", "-finish", "unknown", "-o", outPath},
		{"gen", "tex", "stone", "-width", "8", "-o", outPath},
		{"gen", "tex", "stone", "-width", "5000", "-o", outPath},
		{"gen", "tex", "stone", "-height", "4", "-o", outPath},
		{"gen", "tex", "stone", "-scale", "1", "-o", outPath},
		{"gen", "tex", "stone", "-scale", "64", "-o", outPath},
		{"gen", "tex", "stone", "-sharpness", "-0.1", "-o", outPath},
		{"gen", "tex", "stone", "-sharpness", "1.5", "-o", outPath},
		{"gen", "tex", "stone", "-moss", "-0.1", "-o", outPath},
		{"gen", "tex", "stone", "-moss", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing -o with -json returns ExitUsage and writes valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "stone", "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("missing -o exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
