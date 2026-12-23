package texce

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCeramicCLIJSONAndMultiMaps(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "tile.png")
	outHeight := filepath.Join(dir, "tile_h.png")
	outRough := filepath.Join(dir, "tile_r.png")
	outMask := filepath.Join(dir, "tile_m.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "ceramic",
		"-width", "64",
		"-height", "64",
		"-style", "azulejo",
		"-mode", "albedo",
		"-rows", "8",
		"-cols", "4",
		"-grout", "0.035",
		"-wear", "0.2",
		"-color1", "#f4f6f7",
		"-color2", "#1e4b8f",
		"-grout-color", "#ccc8c0",
		"-seed", "9",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("gen tex ceramic failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if doc.Command != "gen" || doc.Style != "azulejo" || doc.Mode != "albedo" {
		t.Fatalf("unexpected json report: %+v", doc)
	}
	if doc.Width != 64 || doc.Height != 64 || doc.Seed != 9 {
		t.Fatalf("unexpected dimensions/seed: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		if info, err := os.Stat(p); err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty output file %s (err=%v)", p, err)
		}
	}
}

func TestTexCeramicCLIModesAndValidation(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "roughness.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "ceramic",
		"-width", "32",
		"-height", "32",
		"-style", "scallop",
		"-mode", "roughness",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("gen tex ceramic text output failed (code=%d): stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=scallop") || !strings.Contains(stdout.String(), "mode=roughness") {
		t.Fatalf("unexpected stdout summary: %q", stdout.String())
	}

	// Missing -o
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "ceramic"}, nil, &stdout, &stderr); code == 0 {
		t.Fatalf("expected failure when -o is missing")
	}

	// Invalid -width
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "ceramic", "-width", "0", "-o", outPath}, nil, &stdout, &stderr); code == 0 {
		t.Fatalf("expected failure when -width is 0")
	}

	// Invalid -style
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "ceramic", "-style", "unknown", "-o", outPath}, nil, &stdout, &stderr); code == 0 {
		t.Fatalf("expected failure for unknown -style")
	}

	// Invalid -grout
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "ceramic", "-grout", "0.5", "-o", outPath}, nil, &stdout, &stderr); code == 0 {
		t.Fatalf("expected failure for out-of-range -grout")
	}

	// Unexpected positional argument
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "ceramic", "-o", outPath, "extra"}, nil, &stdout, &stderr); code == 0 {
		t.Fatalf("expected failure for positional args")
	}
}
