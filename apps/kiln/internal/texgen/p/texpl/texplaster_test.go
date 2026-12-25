package texpl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexPlasterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "peeling_teal.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "plaster",
		"-width", "128",
		"-height", "96",
		"-mode", "peeling",
		"-finish", "haunted-teal",
		"-scale", "4",
		"-roughness", "0.5",
		"-damage", "0.65",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex plaster exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tplsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "peeling" ||
		doc.Preset != "haunted-teal" || doc.Width != 128 || doc.Height != 96 ||
		doc.Scale != 4 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0.1 || doc.MeanLuminance >= 0.95 {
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
	heightOut := filepath.Join(dir, "adobe_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "plaster",
		"-width", "64",
		"-height", "64",
		"-mode", "adobe",
		"-finish", "terracotta-adobe",
		"-scale", "4",
		"-heightmap",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex plaster text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) ||
		!strings.Contains(stdout.String(), "mode=adobe") ||
		!strings.Contains(stdout.String(), "preset=terracotta-adobe") ||
		!strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHeight := clikittest.ReadNRGBA(t, heightOut)
	if gotHeight.Bounds().Dx() != 64 || gotHeight.Bounds().Dy() != 64 {
		t.Fatalf("unexpected heightmap size: %v", gotHeight.Bounds())
	}
	for i := 0; i < len(gotHeight.Pix); i += 4 {
		if gotHeight.Pix[i] != gotHeight.Pix[i+1] || gotHeight.Pix[i+1] != gotHeight.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHeight.Pix[i], gotHeight.Pix[i+1], gotHeight.Pix[i+2])
		}
	}
}

func TestTexPlasterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "plaster"},
		{"gen", "tex", "plaster", "extra-arg", "-o", outPath},
		{"gen", "tex", "plaster", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "plaster", "-finish", "unknown", "-o", outPath},
		{"gen", "tex", "plaster", "-width", "8", "-o", outPath},
		{"gen", "tex", "plaster", "-width", "5000", "-o", outPath},
		{"gen", "tex", "plaster", "-height", "4", "-o", outPath},
		{"gen", "tex", "plaster", "-scale", "0", "-o", outPath},
		{"gen", "tex", "plaster", "-scale", "64", "-o", outPath},
		{"gen", "tex", "plaster", "-roughness", "-0.1", "-o", outPath},
		{"gen", "tex", "plaster", "-roughness", "1.5", "-o", outPath},
		{"gen", "tex", "plaster", "-damage", "-0.1", "-o", outPath},
		{"gen", "tex", "plaster", "-damage", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Usage error with -json still emits a valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "plaster", "-mode", "invalid", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("invalid mode exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
