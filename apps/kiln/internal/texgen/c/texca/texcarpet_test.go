package texca

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCarpetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "persian.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "carpet",
		"-width", "96",
		"-height", "64",
		"-pattern", "persian",
		"-preset", "crimson-gold",
		"-scale", "2",
		"-pile", "0.4",
		"-wear", "0.15",
		"-seed", "19",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex carpet exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrpCarpetResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "persian" || doc.Preset != "crimson-gold" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 2 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.SeamlessEdgeDiff > 0.08 {
		t.Fatalf("unexpected metrics in doc: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with -heightmap and tatami pattern.
	hmOut := filepath.Join(dir, "tatami_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "carpet",
		"-width", "64",
		"-height", "64",
		"-pattern", "tatami",
		"-preset", "tatami-straw",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex carpet heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "pattern=tatami") || !strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}
}

func TestTexCarpetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "carpet"},
		{"gen", "tex", "carpet", "extra-arg", "-o", outPath},
		{"gen", "tex", "carpet", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "carpet", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "carpet", "-width", "8", "-o", outPath},
		{"gen", "tex", "carpet", "-height", "8192", "-o", outPath},
		{"gen", "tex", "carpet", "-scale", "0", "-o", outPath},
		{"gen", "tex", "carpet", "-scale", "64", "-o", outPath},
		{"gen", "tex", "carpet", "-pile", "-0.1", "-o", outPath},
		{"gen", "tex", "carpet", "-pile", "1.5", "-o", outPath},
		{"gen", "tex", "carpet", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "carpet", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
