package texpa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexPatternCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "hex.png")
	heightPath := filepath.Join(dir, "hex_height.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "pattern",
		"-type", "hex",
		"-width", "96",
		"-height", "96",
		"-scale", "3",
		"-grout", "0.08",
		"-color-a", "#e0e4ea",
		"-color-b", "#8a96a6",
		"-grout-color", "#20242c",
		"-variation", "0.12",
		"-seed", "7",
		"-o", outPath,
		"-height-out", heightPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex pattern exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tpatResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Type != "hex" || doc.Width != 96 || doc.Height != 96 || doc.Scale != 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.HeightOut != heightPath {
		t.Fatalf("unexpected output paths: %+v", doc)
	}

	gotAlbedo := clikittest.ReadNRGBA(t, outPath)
	if gotAlbedo.Bounds().Dx() != 96 || gotAlbedo.Bounds().Dy() != 96 {
		t.Fatalf("unexpected albedo size: %v", gotAlbedo.Bounds())
	}
	gotHeight := clikittest.ReadNRGBA(t, heightPath)
	if gotHeight.Bounds().Dx() != 96 || gotHeight.Bounds().Dy() != 96 {
		t.Fatalf("unexpected height size: %v", gotHeight.Bounds())
	}

	// Text mode without height-out.
	weaveOut := filepath.Join(dir, "weave.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "pattern", "-type", "weave", "-width", "64", "-height", "64", "-o", weaveOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex pattern text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), weaveOut) || !strings.Contains(stdout.String(), "type=weave") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexPatternCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "pattern"},
		{"gen", "tex", "pattern", "extra-arg", "-o", outPath},
		{"gen", "tex", "pattern", "-type", "unknown", "-o", outPath},
		{"gen", "tex", "pattern", "-width", "8", "-o", outPath},
		{"gen", "tex", "pattern", "-height", "4096", "-o", outPath},
		{"gen", "tex", "pattern", "-scale", "0", "-o", outPath},
		{"gen", "tex", "pattern", "-scale", "64", "-o", outPath},
		{"gen", "tex", "pattern", "-grout", "-0.1", "-o", outPath},
		{"gen", "tex", "pattern", "-grout", "0.5", "-o", outPath},
		{"gen", "tex", "pattern", "-variation", "-0.1", "-o", outPath},
		{"gen", "tex", "pattern", "-variation", "0.8", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
