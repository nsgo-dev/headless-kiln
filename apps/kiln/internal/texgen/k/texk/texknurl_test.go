package texk

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexKnurlCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "knurl_carbon.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texknurl",
		"-width", "96",
		"-height", "64",
		"-pattern", "carbon",
		"-preset", "carbon-black",
		"-scale", "8",
		"-depth", "0.8",
		"-seed", "19",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texknurl exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tknrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texknurl" || doc.Pattern != "carbon" || doc.Preset != "carbon-black" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 8 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.SeamlessEdgeDiff > 0.15 {
		t.Fatalf("unexpected metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with grille heightmap.
	heightOut := filepath.Join(dir, "knurl_grille_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texknurl",
		"-width", "64",
		"-height", "64",
		"-pattern", "grille",
		"-preset", "anodized-red",
		"-scale", "8",
		"-heightmap",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texknurl heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) || !strings.Contains(stdout.String(), "pattern=grille") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	gotH := clikittest.ReadNRGBA(t, heightOut)
	if gotH.Bounds().Dx() != 64 || gotH.Bounds().Dy() != 64 {
		t.Fatalf("unexpected heightmap size: %v", gotH.Bounds())
	}
	for i := 0; i < len(gotH.Pix); i += 4 {
		if gotH.Pix[i] != gotH.Pix[i+1] || gotH.Pix[i+1] != gotH.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotH.Pix[i], gotH.Pix[i+1], gotH.Pix[i+2])
		}
	}
}

func TestTexKnurlCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"texknurl"},
		{"texknurl", "extra-arg", "-o", outPath},
		{"texknurl", "-pattern", "unknown", "-o", outPath},
		{"texknurl", "-preset", "unknown", "-o", outPath},
		{"texknurl", "-width", "8", "-o", outPath},
		{"texknurl", "-width", "8192", "-o", outPath},
		{"texknurl", "-height", "8", "-o", outPath},
		{"texknurl", "-height", "8192", "-o", outPath},
		{"texknurl", "-scale", "1", "-o", outPath},
		{"texknurl", "-scale", "256", "-o", outPath},
		{"texknurl", "-depth", "0.01", "-o", outPath},
		{"texknurl", "-depth", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
