package texsc

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexScifiPanelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "hull.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "scifi", "-preset", "armor-plates",
		"-width", "128",
		"-height", "96",
		"-preset", "ribbed-bulkhead",
		"-tint", "orbital-white",
		"-panels", "4",
		"-bevel", "0.05",
		"-wear", "0.25",
		"-emissive",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex panel exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tpnlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "bulkhead" || doc.Preset != "orbital-white" ||
		doc.Width != 128 || doc.Height != 96 || doc.HeightMap || doc.EmissiveOnly {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.PanelsGenerated < 1 || doc.VentsGenerated < 1 {
		t.Fatalf("expected positive panel/vent counts, got %+v", doc)
	}
	if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.98 {
		t.Fatalf("expected valid meanLuminance, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.14 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with grayscale heightmap output.
	heightOut := filepath.Join(dir, "greeble_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "scifi", "-preset", "armor-plates",
		"-width", "64",
		"-height", "64",
		"-preset", "greeble",
		"-tint", "cyber-dark",
		"-mode", "height",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex panel heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) ||
		!strings.Contains(stdout.String(), "mode=greeble") ||
		!strings.Contains(stdout.String(), "preset=cyber-dark") ||
		!strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHeight := clikittest.ReadNRGBA(t, heightOut)
	for i := 0; i < len(gotHeight.Pix); i += 4 {
		if gotHeight.Pix[i] != gotHeight.Pix[i+1] || gotHeight.Pix[i+1] != gotHeight.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHeight.Pix[i], gotHeight.Pix[i+1], gotHeight.Pix[i+2])
		}
	}

	// Emissive-only mask output in trim mode.
	emissiveOut := filepath.Join(dir, "trim_emissive.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "scifi", "-preset", "armor-plates",
		"-width", "96",
		"-height", "96",
		"-preset", "trim",
		"-tint", "cyber-dark",
		"-mode", "emissive",
		"-o", emissiveOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex panel emissive exit %d, stderr=%s", code, stderr.String())
	}
	var emDoc tpnlResult
	if err := json.Unmarshal(stdout.Bytes(), &emDoc); err != nil {
		t.Fatalf("unmarshal emissive json: %v\n%s", err, stdout.String())
	}
	if !emDoc.OK || !emDoc.EmissiveOnly || emDoc.HeightMap || emDoc.Mode != "trim" {
		t.Fatalf("unexpected emissive doc: %+v", emDoc)
	}
}

func TestTexScifiPanelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "scifi", "-preset", "armor-plates"},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "extra-arg", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-mode", "normal", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-tint", "unknown", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-width", "32", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-width", "5000", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-height", "16", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-panels", "1", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-panels", "32", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-bevel", "0.005", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-bevel", "0.5", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "scifi", "-preset", "armor-plates", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Usage error with -json still emits one valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "scifi", "-preset", "armor-plates", "-mode", "normal", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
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

func TestTexScifiPanelFlagsOnOwnPresets(t *testing.T) {
	outDir := t.TempDir()
	for _, args := range [][]string{
		{"gen", "tex", "scifi", "-o", outDir, "-tint", "titanium"},
		{"gen", "tex", "scifi", "-o", outDir, "-preset", "deck", "-mode", "height"},
		{"gen", "tex", "scifi", "-o", outDir, "-preset", "cyber", "-width", "128"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
