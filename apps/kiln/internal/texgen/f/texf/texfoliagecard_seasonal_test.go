package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexFoliageCardSeasonal(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "branch.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "foliagecard",
		"-width", "128",
		"-height", "128",
		"-kind", "branch",
		"-season", "autumn",
		"-density", "20",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex foliagecard -season exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res tfgcResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Command != "gen" || res.TexFoliageCardReport != nil || res.Seasonal == nil {
		t.Fatalf("unexpected envelope: %s", stdout.String())
	}
	doc := res.Seasonal
	if doc.Type != "branch" || doc.Season != "autumn" || doc.Width != 128 || doc.Height != 128 || doc.AlphaMask {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.LeavesDrawn <= 0 || doc.OpaqueFraction <= 0.05 || doc.OpaqueFraction >= 0.95 {
		t.Fatalf("unexpected foliage metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 128 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with -alpha-mask.
	maskOut := filepath.Join(dir, "fern-mask.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "foliagecard",
		"-width", "96",
		"-height", "96",
		"-kind", "fern",
		"-season", "summer",
		"-density", "14",
		"-mode", "mask",
		"-o", maskOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex foliagecard -season text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), maskOut) || !strings.Contains(stdout.String(), "kind=fern") || !strings.Contains(stdout.String(), "alphaMask=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotMask := clikittest.ReadNRGBA(t, maskOut)
	if gotMask.Bounds().Dx() != 96 || gotMask.Bounds().Dy() != 96 {
		t.Fatalf("unexpected mask size: %v", gotMask.Bounds())
	}
	corner := gotMask.NRGBAAt(0, 0)
	if corner.A != 255 || corner.R != corner.G || corner.G != corner.B {
		t.Fatalf("expected opaque grayscale mask pixel, got %+v", corner)
	}
}

func TestTexFoliageCardSeasonalUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "foliagecard", "-season", "summer"},
		{"gen", "tex", "foliagecard", "-season", "summer", "extra-arg", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-kind", "pine", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "unknown", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-width", "32", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-width", "5000", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-height", "16", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-height", "8192", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-density", "0", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-density", "3", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-density", "200", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-density", "12.5", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-mode", "normal", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-dilate", "4", "-o", outPath},
		{"gen", "tex", "foliagecard", "-season", "summer", "-out-mask", filepath.Join(dir, "m.png"), "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json produces a valid JSON failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "foliagecard", "-season", "summer", "-kind", "invalid", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("invalid kind json exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
