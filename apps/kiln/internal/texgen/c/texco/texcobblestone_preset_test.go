package texco

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCobblestonePresetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "cobble.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "cobblestone",
		"-width", "96",
		"-height", "64",
		"-pattern", "flagstone",
		"-preset", "mossy-ruin",
		"-scale", "5",
		"-gap", "0.14",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex cobblestone -preset exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcblsPresetResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "flagstone" || doc.Preset != "mossy-ruin" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 5 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.MortarFraction <= 0 {
		t.Fatalf("expected positive luminance and mortar fraction, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with heightmap and ashlar pattern.
	hmOut := filepath.Join(dir, "ashlar_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "cobblestone",
		"-width", "64",
		"-height", "64",
		"-pattern", "ashlar",
		"-preset", "dungeon-slate",
		"-moss", "0.25",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex cobblestone -preset heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "pattern=ashlar") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}
}

func TestTexCobblestonePresetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "cobblestone", "-preset", "granite"},
		{"gen", "tex", "cobblestone", "-preset", "granite", "extra-arg", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-width", "8", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-width", "5000", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-height", "4", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-scale", "1", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-scale", "64", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-gap", "0.01", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-gap", "0.6", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-moss", "-0.1", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-moss", "1.5", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-pattern", "fan", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-jitter", "0.5", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-mode", "height", "-o", outPath},
		{"gen", "tex", "cobblestone", "-preset", "granite", "-out-mask", filepath.Join(dir, "mask.png"), "-o", outPath},
		{"gen", "tex", "cobblestone", "-heightmap", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing -o with -json still returns ExitUsage and writes a JSON failure document.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "cobblestone", "-preset", "granite", "-json"}, nil, &stdout, &stderr); code != ExitUsage {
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
