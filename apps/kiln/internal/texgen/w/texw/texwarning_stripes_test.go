package texw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWarningStripeStylesCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "chevron.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "warning",
		"-width", "128",
		"-height", "96",
		"-style", "chevron-stripes",
		"-tint", "cyber",
		"-stripes", "4",
		"-duty", "0.55",
		"-wear", "0.35",
		"-transparent",
		"-seed", "99",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex warning stripe style exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tstrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "chevron" || doc.Preset != "cyber" ||
		doc.Width != 128 || doc.Height != 96 || doc.Repeat != 4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.PrimaryCoverage <= 0 || doc.PrimaryCoverage >= 1 {
		t.Fatalf("unexpected primaryCoverage: %+v", doc)
	}
	if doc.Wear != 0.35 {
		t.Fatalf("unexpected wear: %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.1 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with racing-red preset and custom hex override.
	raceOut := filepath.Join(dir, "racing.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "warning",
		"-width", "96",
		"-height", "96",
		"-style", "racing",
		"-tint", "racing-red",
		"-stripes", "2",
		"-color1", "#EF4444",
		"-color2", "#F8FAFC",
		"-o", raceOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex warning stripe style text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), raceOut) || !strings.Contains(stdout.String(), "pattern=racing") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotRace := clikittest.ReadNRGBA(t, raceOut)
	if gotRace.Bounds().Dx() != 96 || gotRace.Bounds().Dy() != 96 {
		t.Fatalf("unexpected racing size: %v", gotRace.Bounds())
	}
}

func TestTexWarningStripeStylesCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "warning", "-style", "hazard"},
		{"gen", "tex", "warning", "-style", "hazard", "extra-arg", "-o", outPath},
		{"gen", "tex", "warning", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-tint", "unknown", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-mode", "mask", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-out-mask", outPath, "-o", outPath},
		{"gen", "tex", "warning", "-duty", "0.5", "-o", outPath},
		{"gen", "tex", "warning", "-transparent", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-width", "8", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-width", "5000", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-height", "4", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-stripes", "0", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-stripes", "100", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-duty", "0.01", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-duty", "0.99", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "warning", "-style", "hazard", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "warning", "-style", "hazard", "-color1", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
