package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexFoliageCardCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "branch_albedo.png")
	outMask := filepath.Join(dir, "branch_mask.png")
	outNormal := filepath.Join(dir, "branch_normal.png")
	outTrans := filepath.Join(dir, "branch_trans.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "foliagecard",
		"-width", "96",
		"-height", "96",
		"-kind", "branch",
		"-mode", "albedo",
		"-density", "1.1",
		"-dilate", "4",
		"-color1", "#285522",
		"-color2", "#7eb63e",
		"-stem-color", "#583e26",
		"-seed", "17",
		"-o", outAlbedo,
		"-out-mask", outMask,
		"-out-normal", outNormal,
		"-out-translucency", outTrans,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex foliagecard exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tfgcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Kind != "branch" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Dilate != 4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutMask != outMask || doc.OutNormal != outNormal || doc.OutTranslucency != outTrans {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.ElementsDrawn <= 0 || doc.AlphaCoverage <= 0.05 || doc.AlphaCoverage >= 0.95 {
		t.Fatalf("unexpected coverage/elements: %+v", doc)
	}

	for _, p := range []string{outAlbedo, outMask, outNormal, outTrans} {
		img := clikittest.ReadNRGBA(t, p)
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("%s: unexpected bounds %v", p, img.Bounds())
		}
	}

	// Text mode with grass normal map.
	grassNorm := filepath.Join(dir, "grass_normal.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "foliagecard",
		"-width", "64",
		"-height", "64",
		"-kind", "grass",
		"-mode", "normal",
		"-o", grassNorm,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex foliagecard grass normal exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), grassNorm) || !strings.Contains(stdout.String(), "kind=grass") || !strings.Contains(stdout.String(), "mode=normal") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotN := clikittest.ReadNRGBA(t, grassNorm)
	if gotN.Bounds().Dx() != 64 || gotN.Bounds().Dy() != 64 {
		t.Fatalf("unexpected grass normal size: %v", gotN.Bounds())
	}
	for i := 0; i < len(gotN.Pix); i += 4 {
		if gotN.Pix[i+3] != 255 {
			t.Fatalf("expected opaque normal map, got alpha=%d", gotN.Pix[i+3])
		}
	}
}

func TestTexFoliageCardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "foliagecard"},
		{"gen", "tex", "foliagecard", "extra-arg", "-o", outPath},
		{"gen", "tex", "foliagecard", "-kind", "unknown", "-o", outPath},
		{"gen", "tex", "foliagecard", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "foliagecard", "-width", "0", "-o", outPath},
		{"gen", "tex", "foliagecard", "-width", "8", "-o", outPath},
		{"gen", "tex", "foliagecard", "-width", "8192", "-o", outPath},
		{"gen", "tex", "foliagecard", "-height", "0", "-o", outPath},
		{"gen", "tex", "foliagecard", "-height", "8192", "-o", outPath},
		{"gen", "tex", "foliagecard", "-density", "0.1", "-o", outPath},
		{"gen", "tex", "foliagecard", "-density", "3.0", "-o", outPath},
		{"gen", "tex", "foliagecard", "-dilate", "-1", "-o", outPath},
		{"gen", "tex", "foliagecard", "-dilate", "20", "-o", outPath},
		{"gen", "tex", "foliagecard", "-color1", "invalid", "-o", outPath},
		{"gen", "tex", "foliagecard", "-color2", "#1234", "-o", outPath},
		{"gen", "tex", "foliagecard", "-stem-color", "#gggggg", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
