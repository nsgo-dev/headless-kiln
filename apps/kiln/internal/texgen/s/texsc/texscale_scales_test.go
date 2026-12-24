package texsc

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexScaleSingleMapStylesCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "dragon_scales.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "scale",
		"-width", "128",
		"-height", "96",
		"-style", "teardrop",
		"-tint", "crimson-wyrm",
		"-cols", "6",
		"-rows", "8",
		"-variation", "0.25",
		"-seed", "19",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex scale -style teardrop exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsclResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "dragon" || doc.Preset != "crimson-wyrm" ||
		doc.Width != 128 || doc.Height != 96 || doc.Cols != 6 || doc.Rows != 8 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.SeamlessEdgeDiff > 0.15 {
		t.Fatalf("unexpected metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with armor heightmap and hex color overrides.
	heightOut := filepath.Join(dir, "armor_scales_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "scale",
		"-width", "64",
		"-height", "64",
		"-style", "lamellar",
		"-tint", "steel-lamellar",
		"-color1", "#c0ccd8",
		"-color2", "#202830",
		"-mode", "height",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex scale -style lamellar heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) || !strings.Contains(stdout.String(), "pattern=armor") {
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

func TestTexScaleSingleMapStylesCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "scale", "-style", "teardrop"},
		{"gen", "tex", "scale", "-style", "teardrop", "extra-arg", "-o", outPath},
		{"gen", "tex", "scale", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-tint", "unknown", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-mode", "normal", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-overlap", "0.5", "-o", outPath},
		{"gen", "tex", "scale", "-tint", "koi-gold", "-o", outPath},
		{"gen", "tex", "scale", "-variation", "0.5", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-width", "8", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-width", "8192", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-height", "8", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-height", "8192", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-cols", "1", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-cols", "128", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-rows", "1", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-rows", "128", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-variation", "-0.1", "-o", outPath},
		{"gen", "tex", "scale", "-style", "teardrop", "-variation", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails cleanly (runtime error).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "scale", "-style", "teardrop", "-color1", "badhex", "-o", outPath}, nil, &stdout, &stderr); code == ExitOK {
		t.Fatalf("expected non-zero exit for invalid -color1")
	}
}
