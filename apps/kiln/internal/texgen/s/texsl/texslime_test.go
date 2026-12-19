package texsl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSlimeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "slime.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texslime",
		"-width", "128",
		"-height", "96",
		"-mode", "veins",
		"-preset", "alien-purple",
		"-scale", "6",
		"-bubbles", "0.75",
		"-phase", "0.25",
		"-emissive",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texslime exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tslmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texslime" || doc.Mode != "veins" || doc.Preset != "alien-purple" ||
		doc.Width != 128 || doc.Height != 96 || doc.Scale != 6 || doc.Phase != 0.25 || !doc.EmissiveOnly || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.MeanLuminance >= 1 {
		t.Fatalf("expected valid meanLuminance, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff < 0 || doc.SeamlessEdgeDiff > 0.30 {
		t.Fatalf("expected bounded seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with heightmap output.
	hmOut := filepath.Join(dir, "slime_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texslime",
		"-width", "64",
		"-height", "64",
		"-mode", "ectoplasm",
		"-preset", "ecto-cyan",
		"-scale", "4",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texslime heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "mode=ectoplasm") || !strings.Contains(stdout.String(), "preset=ecto-cyan") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	if gotHM.Bounds().Dx() != 64 || gotHM.Bounds().Dy() != 64 {
		t.Fatalf("unexpected heightmap size: %v", gotHM.Bounds())
	}
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i+0] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i+0], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}
}

func TestTexSlimeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"texslime"},
		{"texslime", "extra-arg", "-o", outPath},
		{"texslime", "-mode", "unknown", "-o", outPath},
		{"texslime", "-preset", "unknown", "-o", outPath},
		{"texslime", "-width", "8", "-o", outPath},
		{"texslime", "-width", "5000", "-o", outPath},
		{"texslime", "-height", "4", "-o", outPath},
		{"texslime", "-scale", "1", "-o", outPath},
		{"texslime", "-scale", "64", "-o", outPath},
		{"texslime", "-bubbles", "-0.1", "-o", outPath},
		{"texslime", "-bubbles", "1.5", "-o", outPath},
		{"texslime", "-emissive", "-heightmap", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Mutually exclusive flags with -json still write a valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texslime", "-emissive", "-heightmap", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("mutually exclusive json exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texslime" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
