package texci

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCircuitryCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "cyber_albedo.png")
	outEmissive := filepath.Join(dir, "cyber_emissive.png")
	outHeight := filepath.Join(dir, "cyber_height.png")
	outMetallic := filepath.Join(dir, "cyber_metallic.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "circuitry",
		"-o", outAlbedo,
		"-width", "128",
		"-height", "96",
		"-style", "cyberpunk",
		"-mode", "albedo",
		"-grid", "16",
		"-density", "0.75",
		"-chips", "3",
		"-seed", "2026",
		"-out-emissive", outEmissive,
		"-out-height", outHeight,
		"-out-metallic", outMetallic,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex circuitry exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrcyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "cyberpunk" || doc.Mode != "albedo" {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Width != 128 || doc.Height != 96 || doc.Grid != 16 || doc.Chips != 3 || doc.Seed != 2026 {
		t.Fatalf("unexpected doc dimensions/params: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutEmissive != outEmissive || doc.OutHeight != outHeight || doc.OutMetallic != outMetallic {
		t.Fatalf("unexpected doc outputs: %+v", doc)
	}
	if doc.TraceSegments == 0 || doc.ViaCount == 0 {
		t.Fatalf("expected non-zero traceSegments and viaCount: %+v", doc)
	}

	for _, p := range []string{outAlbedo, outEmissive, outHeight, outMetallic} {
		img := clikittest.ReadNRGBA(t, p)
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 96 {
			t.Fatalf("unexpected bounds for %s: %v", p, img.Bounds())
		}
	}

	// Text mode with alien style and color overrides.
	outAlien := filepath.Join(dir, "alien.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "circuitry",
		"-o", outAlien,
		"-width", "64",
		"-height", "64",
		"-style", "alien",
		"-mode", "emissive",
		"-grid", "12",
		"-chips", "2",
		"-bg-color", "#081014",
		"-trace-color", "#33FF99",
		"-pad-color", "#AAFFDD",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex circuitry text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAlien) || !strings.Contains(stdout.String(), "style=alien") || !strings.Contains(stdout.String(), "mode=emissive") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexCircuitryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "circuitry"},
		{"gen", "tex", "circuitry", "extra-pos", "-o", outPath},
		{"gen", "tex", "circuitry", "-o", outPath, "-width", "0"},
		{"gen", "tex", "circuitry", "-o", outPath, "-height", "-5"},
		{"gen", "tex", "circuitry", "-o", outPath, "-style", "unknown"},
		{"gen", "tex", "circuitry", "-o", outPath, "-mode", "roughness"},
		{"gen", "tex", "circuitry", "-o", outPath, "-grid", "4"},
		{"gen", "tex", "circuitry", "-o", outPath, "-grid", "100"},
		{"gen", "tex", "circuitry", "-o", outPath, "-density", "0.1"},
		{"gen", "tex", "circuitry", "-o", outPath, "-density", "1.2"},
		{"gen", "tex", "circuitry", "-o", outPath, "-chips", "-1"},
		{"gen", "tex", "circuitry", "-o", outPath, "-chips", "20"},
		{"gen", "tex", "circuitry", "-o", outPath, "-bg-color", "bad"},
		{"gen", "tex", "circuitry", "-o", outPath, "-trace-color", "#12345"},
		{"gen", "tex", "circuitry", "-o", outPath, "-pad-color", "#GGGGGG"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("args=%v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
