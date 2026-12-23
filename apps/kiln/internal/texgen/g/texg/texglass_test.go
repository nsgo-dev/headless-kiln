package texg

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexGlassCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "raindrops.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "glass",
		"-width", "128",
		"-height", "96",
		"-mode", "raindrops",
		"-scale", "8",
		"-density", "0.75",
		"-phase", "0.25",
		"-tint", "#BAE6FD",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex glass exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tglsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "raindrops" ||
		doc.Width != 128 || doc.Height != 96 || doc.Scale != 8 || doc.NormalMap || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.Phase != 0.25 {
		t.Fatalf("unexpected phase: %+v", doc)
	}
	if doc.MeanLuminance <= 0.08 || doc.MeanLuminance >= 0.98 {
		t.Fatalf("expected valid meanLuminance, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.14 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Direct tangent-space normal map output in JSON mode.
	nmOut := filepath.Join(dir, "fluted_normal.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "glass",
		"-width", "64",
		"-height", "64",
		"-mode", "fluted",
		"-scale", "6",
		"-normal-map",
		"-o", nmOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex glass normal-map exit %d, stderr=%s", code, stderr.String())
	}
	var nmDoc tglsResult
	if err := json.Unmarshal(stdout.Bytes(), &nmDoc); err != nil {
		t.Fatalf("unmarshal normal-map json: %v\n%s", err, stdout.String())
	}
	if !nmDoc.OK || !nmDoc.NormalMap || nmDoc.HeightMap || nmDoc.Mode != "fluted" {
		t.Fatalf("unexpected normal-map doc: %+v", nmDoc)
	}
	gotNM := clikittest.ReadNRGBA(t, nmOut)
	for i := 0; i < len(gotNM.Pix); i += 4 {
		if gotNM.Pix[i+2] <= 128 {
			t.Fatalf("expected normal-map B > 128, got (%d,%d,%d)", gotNM.Pix[i], gotNM.Pix[i+1], gotNM.Pix[i+2])
		}
	}

	// Text mode with grayscale heightmap output.
	hmOut := filepath.Join(dir, "shattered_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "glass",
		"-width", "64",
		"-height", "64",
		"-mode", "shattered",
		"-scale", "6",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex glass text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "mode=shattered") || !strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	if gotHM.Bounds().Dx() != 64 || gotHM.Bounds().Dy() != 64 {
		t.Fatalf("unexpected heightmap size: %v", gotHM.Bounds())
	}
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}
}

func TestTexGlassCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "glass"},
		{"gen", "tex", "glass", "extra-arg", "-o", outPath},
		{"gen", "tex", "glass", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "glass", "-width", "16", "-o", outPath},
		{"gen", "tex", "glass", "-width", "5000", "-o", outPath},
		{"gen", "tex", "glass", "-height", "16", "-o", outPath},
		{"gen", "tex", "glass", "-scale", "1", "-o", outPath},
		{"gen", "tex", "glass", "-scale", "128", "-o", outPath},
		{"gen", "tex", "glass", "-density", "0.05", "-o", outPath},
		{"gen", "tex", "glass", "-density", "1.5", "-o", outPath},
		{"gen", "tex", "glass", "-normal-map", "-heightmap", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex tint fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "glass", "-tint", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid tint exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
