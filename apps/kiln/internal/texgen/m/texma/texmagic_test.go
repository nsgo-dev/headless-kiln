package texma

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexMagicCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "magic_duotone.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "magic",
		"-mode", "duotone",
		"-width", "96",
		"-height", "64",
		"-scale", "5",
		"-depth", "4",
		"-distortion", "1.6",
		"-z-slice", "0.75",
		"-invert",
		"-color-a", "#140828",
		"-color-b", "#40f0ff",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex magic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmagResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "duotone" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 5 || doc.Depth != 4 || !doc.Invert {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode using -size shorthand and iridescent mode.
	iriOut := filepath.Join(dir, "magic_iridescent.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "magic", "-mode", "iridescent", "-size", "64", "-o", iriOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex magic text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), iriOut) || !strings.Contains(stdout.String(), "mode=iridescent") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotIri := clikittest.ReadNRGBA(t, iriOut)
	if gotIri.Bounds().Dx() != 64 || gotIri.Bounds().Dy() != 64 {
		t.Fatalf("unexpected iridescent size: %v", gotIri.Bounds())
	}
}

func TestTexMagicCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "magic"},
		{"gen", "tex", "magic", "extra-arg", "-o", outPath},
		{"gen", "tex", "magic", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "magic", "-size", "8", "-o", outPath},
		{"gen", "tex", "magic", "-width", "0", "-o", outPath},
		{"gen", "tex", "magic", "-height", "4096", "-o", outPath},
		{"gen", "tex", "magic", "-scale", "0", "-o", outPath},
		{"gen", "tex", "magic", "-scale", "256", "-o", outPath},
		{"gen", "tex", "magic", "-depth", "-1", "-o", outPath},
		{"gen", "tex", "magic", "-depth", "11", "-o", outPath},
		{"gen", "tex", "magic", "-distortion", "-0.1", "-o", outPath},
		{"gen", "tex", "magic", "-distortion", "200", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
