package texch

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCheckerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "checker_color.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "checker",
		"-style", "octagonal",
		"-mode", "color",
		"-width", "96",
		"-height", "64",
		"-cols", "6",
		"-rows", "4",
		"-color1", "#e8e4dc",
		"-color2", "#2b2e33",
		"-grout-color", "#555555",
		"-grout", "0.06",
		"-softness", "0.02",
		"-wear", "0.2",
		"-seed", "13",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex checker exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tchkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "octagonal" || doc.Mode != "color" ||
		doc.Width != 96 || doc.Height != 64 || doc.Cols != 6 || doc.Rows != 4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.GroutFraction <= 0 {
		t.Fatalf("expected positive groutFraction, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode using -size and -scale shorthands with diamond + height mode.
	heightOut := filepath.Join(dir, "checker_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "checker", "-style", "diamond", "-mode", "height", "-size", "64", "-scale", "10", "-o", heightOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex checker text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) || !strings.Contains(stdout.String(), "style=diamond") ||
		!strings.Contains(stdout.String(), "mode=height") || !strings.Contains(stdout.String(), "grid=10x10") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHeight := clikittest.ReadNRGBA(t, heightOut)
	if gotHeight.Bounds().Dx() != 64 || gotHeight.Bounds().Dy() != 64 {
		t.Fatalf("unexpected height size: %v", gotHeight.Bounds())
	}
}

func TestTexCheckerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "checker"},
		{"gen", "tex", "checker", "extra-arg", "-o", outPath},
		{"gen", "tex", "checker", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "checker", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "checker", "-size", "8", "-o", outPath},
		{"gen", "tex", "checker", "-size", "64", "-width", "32", "-o", outPath},
		{"gen", "tex", "checker", "-width", "0", "-o", outPath},
		{"gen", "tex", "checker", "-height", "4096", "-o", outPath},
		{"gen", "tex", "checker", "-scale", "3", "-o", outPath},
		{"gen", "tex", "checker", "-scale", "0", "-o", outPath},
		{"gen", "tex", "checker", "-cols", "7", "-o", outPath},
		{"gen", "tex", "checker", "-cols", "0", "-o", outPath},
		{"gen", "tex", "checker", "-rows", "5", "-o", outPath},
		{"gen", "tex", "checker", "-rows", "258", "-o", outPath},
		{"gen", "tex", "checker", "-grout", "-0.1", "-o", outPath},
		{"gen", "tex", "checker", "-grout", "0.3", "-o", outPath},
		{"gen", "tex", "checker", "-softness", "-0.1", "-o", outPath},
		{"gen", "tex", "checker", "-softness", "0.3", "-o", outPath},
		{"gen", "tex", "checker", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "checker", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
