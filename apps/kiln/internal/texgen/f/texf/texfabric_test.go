package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexFabricCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "tartan.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "fabric",
		"-width", "96",
		"-height", "64",
		"-weave", "tartan",
		"-finish", "crimson-tartan",
		"-threads", "32",
		"-roughness", "0.2",
		"-warp", "#a02020",
		"-weft", "#204030",
		"-seed", "17",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex fabric exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tfbrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Weave != "tartan" || doc.Preset != "crimson-tartan" ||
		doc.Width != 96 || doc.Height != 64 || doc.Threads != 32 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive luminance and contrast, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with -heightmap and chainmail weave.
	hmOut := filepath.Join(dir, "mail_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "fabric",
		"-width", "64",
		"-height", "64",
		"-weave", "chainmail",
		"-finish", "steel-mail",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex fabric heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "weave=chainmail") || !strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}
}

func TestTexFabricCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "fabric"},
		{"gen", "tex", "fabric", "extra-arg", "-o", outPath},
		{"gen", "tex", "fabric", "-weave", "unknown", "-o", outPath},
		{"gen", "tex", "fabric", "-finish", "unknown", "-o", outPath},
		{"gen", "tex", "fabric", "-width", "8", "-o", outPath},
		{"gen", "tex", "fabric", "-height", "8192", "-o", outPath},
		{"gen", "tex", "fabric", "-threads", "2", "-o", outPath},
		{"gen", "tex", "fabric", "-threads", "512", "-o", outPath},
		{"gen", "tex", "fabric", "-roughness", "-0.1", "-o", outPath},
		{"gen", "tex", "fabric", "-roughness", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
