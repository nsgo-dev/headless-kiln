package texbr

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexBrickWallCLIJSONAndMultiMaps(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "wall.png")
	outHeight := filepath.Join(dir, "wall_h.png")
	outRough := filepath.Join(dir, "wall_r.png")
	outMask := filepath.Join(dir, "wall_m.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "brickwall",
		"-width", "64",
		"-height", "64",
		"-bond", "basketweave",
		"-mode", "albedo",
		"-rows", "8",
		"-cols", "4",
		"-mortar", "0.05",
		"-bevel", "0.03",
		"-wear", "0.3",
		"-color1", "#b25035",
		"-color2", "#742f1e",
		"-mortar-color", "#c0bab0",
		"-seed", "9",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("gen tex brickwall failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tbkwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if doc.Command != "gen" || doc.Bond != "basketweave" || doc.Mode != "albedo" {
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

func TestTexBrickWallCLIModesAndValidation(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "height.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "brickwall",
		"-width", "32",
		"-height", "32",
		"-bond", "running",
		"-mode", "height",
		"-offset", "0.5",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("gen tex brickwall text output failed (code=%d): stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "bond=running") || !strings.Contains(stdout.String(), "mode=height") {
		t.Fatalf("unexpected stdout summary: %q", stdout.String())
	}

	// Missing -o
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "brickwall"}, nil, &stdout, &stderr); code == 0 {
		t.Fatalf("expected failure when -o is missing")
	}

	// Invalid -width
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "brickwall", "-width", "0", "-o", outPath}, nil, &stdout, &stderr); code == 0 {
		t.Fatalf("expected failure when -width is 0")
	}

	// Invalid -bond
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "brickwall", "-bond", "unknown", "-o", outPath}, nil, &stdout, &stderr); code == 0 {
		t.Fatalf("expected failure for unknown -bond")
	}

	// Unexpected positional argument
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "brickwall", "-o", outPath, "extra"}, nil, &stdout, &stderr); code == 0 {
		t.Fatalf("expected failure for positional args")
	}
}
