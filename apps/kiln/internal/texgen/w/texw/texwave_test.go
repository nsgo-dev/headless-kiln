package texw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWaveCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "wood.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texwave",
		"-type", "bands",
		"-direction", "diagonal",
		"-profile", "saw",
		"-size", "96x64",
		"-scale", "5",
		"-distortion", "3.5",
		"-detail", "4",
		"-detail-scale", "2",
		"-detail-roughness", "0.6",
		"-phase", "0.5",
		"-seed", "7",
		"-color-a", "#2b1d12",
		"-color-b", "#c89b6e",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texwave exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twavResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texwave" || doc.Type != "bands" || doc.Direction != "diagonal" || doc.Profile != "saw" || doc.Width != 96 || doc.Height != 64 || doc.Scale != 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.SeamMAE > 0.2 {
		t.Fatalf("unexpectedly high SeamMAE: %.4f", doc.SeamMAE)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected image size: %v", got.Bounds())
	}

	// Text mode with square -size shorthand and rings.
	ringsOut := filepath.Join(dir, "rings.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texwave",
		"-type", "rings",
		"-profile", "triangle",
		"-size", "64",
		"-invert",
		"-o", ringsOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texwave text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), ringsOut) || !strings.Contains(stdout.String(), "rings/x/triangle 64x64") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexWaveCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"texwave"},
		{"texwave", "extra-arg", "-o", outPath},
		{"texwave", "-type", "unknown", "-o", outPath},
		{"texwave", "-direction", "z", "-o", outPath},
		{"texwave", "-profile", "square", "-o", outPath},
		{"texwave", "-width", "8", "-o", outPath},
		{"texwave", "-height", "4096", "-o", outPath},
		{"texwave", "-size", "not-a-size", "-o", outPath},
		{"texwave", "-size", "8x8", "-o", outPath},
		{"texwave", "-scale", "0", "-o", outPath},
		{"texwave", "-scale", "100", "-o", outPath},
		{"texwave", "-distortion", "-1", "-o", outPath},
		{"texwave", "-distortion", "64", "-o", outPath},
		{"texwave", "-detail", "0", "-o", outPath},
		{"texwave", "-detail", "12", "-o", outPath},
		{"texwave", "-detail-scale", "0", "-o", outPath},
		{"texwave", "-detail-scale", "32", "-o", outPath},
		{"texwave", "-detail-roughness", "-0.1", "-o", outPath},
		{"texwave", "-detail-roughness", "1.5", "-o", outPath},
		{"texwave", "-color-a", "badhex", "-o", outPath},
		{"texwave", "-color-b", "#12345", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
