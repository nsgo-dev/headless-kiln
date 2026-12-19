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

func TestTexFlowmapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "curl_flow.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texflowmap",
		"-out", outPath,
		"-width", "64",
		"-height", "48",
		"-mode", "curl",
		"-scale", "4",
		"-octaves", "3",
		"-strength", "1.1",
		"-seed", "9",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texflowmap exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tflwmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texflowmap" || doc.Mode != "curl" ||
		doc.Width != 64 || doc.Height != 48 || doc.Seed != 9 || doc.FlipY {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.AvgSpeed <= 0 || doc.MaxSpeed <= 0 {
		t.Fatalf("expected positive speeds, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 64 || got.Bounds().Dy() != 48 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Plain text mode with river, -flip-y, and -encode-speed=false.
	riverOut := filepath.Join(dir, "river_flow.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texflowmap",
		"-out", riverOut,
		"-width", "32",
		"-height", "32",
		"-mode", "river",
		"-angle", "90",
		"-turbulence", "0",
		"-flip-y",
		"-encode-speed=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texflowmap text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), riverOut) ||
		!strings.Contains(stdout.String(), "mode=river") ||
		!strings.Contains(stdout.String(), "flipY=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	gotRiver := clikittest.ReadNRGBA(t, riverOut)
	for i := 0; i < len(gotRiver.Pix); i += 4 {
		if gotRiver.Pix[i+2] != 128 {
			t.Fatalf("expected B==128 with -encode-speed=false, got %d", gotRiver.Pix[i+2])
		}
		if gotRiver.Pix[i+3] != 255 {
			t.Fatalf("expected A==255, got %d", gotRiver.Pix[i+3])
		}
	}
}

func TestTexFlowmapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"texflowmap"},
		{"texflowmap", "extra", "-out", outPath},
		{"texflowmap", "-out", outPath, "-mode", "invalid"},
		{"texflowmap", "-out", outPath, "-width", "8"},
		{"texflowmap", "-out", outPath, "-width", "5000"},
		{"texflowmap", "-out", outPath, "-height", "8"},
		{"texflowmap", "-out", outPath, "-scale", "0"},
		{"texflowmap", "-out", outPath, "-octaves", "0"},
		{"texflowmap", "-out", outPath, "-octaves", "9"},
		{"texflowmap", "-out", outPath, "-strength", "0"},
		{"texflowmap", "-out", outPath, "-strength", "5"},
		{"texflowmap", "-out", outPath, "-turbulence", "-0.1"},
		{"texflowmap", "-out", outPath, "-turbulence", "1.5"},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing -out with -json returns ExitUsage and valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texflowmap", "-mode", "swirl", "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("missing -out exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texflowmap" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
