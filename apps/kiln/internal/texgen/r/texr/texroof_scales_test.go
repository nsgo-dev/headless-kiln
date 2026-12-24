package texr

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
)

func TestTexRoofScaleShinglesCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "shingles.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "roof",
		"-mode", "shingles",
		"-width", "96",
		"-height", "64",
		"-preset", "cedar-shingle",
		"-cols", "6",
		"-rows", "12",
		"-variation", "0.3",
		"-seed", "5",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex roof -mode shingles exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tsclResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Pattern != "shingles" || doc.Preset != "cedar-shingle" ||
		doc.Width != 96 || doc.Height != 64 || doc.Cols != 6 || doc.Rows != 12 || doc.HeightMap || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	heightOut := filepath.Join(dir, "shingles_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "roof", "-mode", "shingles", "-size", "32", "-heightmap", "-o", heightOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex roof -mode shingles -heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "pattern=shingles") || !strings.Contains(stdout.String(), "preset=emerald-dragon") || !strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexRoofScaleShinglesCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "roof", "-mode", "shingles"},
		{"gen", "tex", "roof", "-mode", "shingles", "-preset", "tuscan-clay", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "shingles", "-width", "8", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "shingles", "-cols", "1", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "shingles", "-rows", "128", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "shingles", "-variation", "1.5", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "shingles", "-moss", "0.5", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "shingles", "-channel", "height", "-o", outPath},
		{"gen", "tex", "roof", "-variation", "0.5", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
