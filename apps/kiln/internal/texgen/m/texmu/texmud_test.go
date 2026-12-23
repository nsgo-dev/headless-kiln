package texmu

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexMudCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "ruts.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "mud",
		"-width", "128",
		"-height", "96",
		"-mode", "tire-ruts",
		"-preset", "trench-dark",
		"-scale", "6",
		"-wetness", "0.55",
		"-pebbles", "0.30",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex mud exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmudResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "tire-ruts" || doc.Preset != "trench-dark" ||
		doc.Width != 128 || doc.Height != 96 || doc.Scale != 6 || doc.HeightMap || doc.RoughnessMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.PuddleFraction <= 0 || doc.PuddleFraction >= 1 {
		t.Fatalf("expected partial puddleFraction, got %+v", doc)
	}
	if doc.MeanLuminance <= 0.03 || doc.MeanLuminance >= 0.95 {
		t.Fatalf("expected valid meanLuminance, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.16 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with grayscale roughness-map output.
	roughOut := filepath.Join(dir, "clay_rough.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "mud",
		"-width", "64",
		"-height", "64",
		"-mode", "red-clay",
		"-preset", "red-laterite",
		"-scale", "6",
		"-roughness-map",
		"-o", roughOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex mud roughness mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), roughOut) ||
		!strings.Contains(stdout.String(), "mode=red-clay") ||
		!strings.Contains(stdout.String(), "preset=red-laterite") ||
		!strings.Contains(stdout.String(), "roughness=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotRough := clikittest.ReadNRGBA(t, roughOut)
	if gotRough.Bounds().Dx() != 64 || gotRough.Bounds().Dy() != 64 {
		t.Fatalf("unexpected roughness-map size: %v", gotRough.Bounds())
	}
	for i := 0; i < len(gotRough.Pix); i += 4 {
		if gotRough.Pix[i] != gotRough.Pix[i+1] || gotRough.Pix[i+1] != gotRough.Pix[i+2] {
			t.Fatalf("expected grayscale roughness-map pixel, got (%d,%d,%d)", gotRough.Pix[i], gotRough.Pix[i+1], gotRough.Pix[i+2])
		}
	}

	// Grayscale heightmap output.
	heightOut := filepath.Join(dir, "forest_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "mud",
		"-width", "64",
		"-height", "64",
		"-mode", "forest-soil",
		"-preset", "marsh-olive",
		"-heightmap",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex mud heightmap mode exit %d, stderr=%s", code, stderr.String())
	}
	gotHeight := clikittest.ReadNRGBA(t, heightOut)
	for i := 0; i < len(gotHeight.Pix); i += 4 {
		if gotHeight.Pix[i] != gotHeight.Pix[i+1] || gotHeight.Pix[i+1] != gotHeight.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHeight.Pix[i], gotHeight.Pix[i+1], gotHeight.Pix[i+2])
		}
	}
}

func TestTexMudCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "mud"},
		{"gen", "tex", "mud", "extra-arg", "-o", outPath},
		{"gen", "tex", "mud", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "mud", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "mud", "-width", "16", "-o", outPath},
		{"gen", "tex", "mud", "-width", "5000", "-o", outPath},
		{"gen", "tex", "mud", "-height", "16", "-o", outPath},
		{"gen", "tex", "mud", "-scale", "1", "-o", outPath},
		{"gen", "tex", "mud", "-scale", "64", "-o", outPath},
		{"gen", "tex", "mud", "-wetness", "-0.1", "-o", outPath},
		{"gen", "tex", "mud", "-wetness", "1.5", "-o", outPath},
		{"gen", "tex", "mud", "-pebbles", "-0.1", "-o", outPath},
		{"gen", "tex", "mud", "-pebbles", "1.5", "-o", outPath},
		{"gen", "tex", "mud", "-heightmap", "-roughness-map", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Usage error with -json still emits one valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "mud", "-heightmap", "-roughness-map", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("mutually exclusive flags with -json exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
