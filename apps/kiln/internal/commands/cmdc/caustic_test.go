package cmdc

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCausticCommandDefaultAndJSON(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "pool-caustics")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"caustic",
		"-style", "pool",
		"-cols", "4",
		"-rows", "4",
		"-frame-size", "32",
		"-fps", "30",
		"-dispersion", "0.3",
		"-seed", "7",
		"-out-dir", outDir,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc causticResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "caustic" {
		t.Fatalf("unexpected envelope: %+v", doc)
	}
	if doc.Style != mediatrimsheet.CausticStylePool || doc.Cols != 4 || doc.Rows != 4 || doc.Frames != 16 || doc.FrameSize != 32 || doc.FPS != 30 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if !doc.Tileable || !doc.Loopable || doc.ChromaticDispersion != 0.3 {
		t.Fatalf("unexpected shader flags: %+v", doc)
	}
	if doc.WaterHeight != "" {
		t.Fatalf("expected no waterHeight without -with-height, got %q", doc.WaterHeight)
	}

	// Verify caustics.png and water_normal.png exist and have expected 128x128 dimensions.
	for _, name := range []string{"caustics.png", "water_normal.png"} {
		p := filepath.Join(outDir, name)
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("%s: got %dx%d, want 128x128", name, img.Bounds().Dx(), img.Bounds().Dy())
		}
	}

	// Verify water_height.png was not written.
	if _, err := os.Stat(filepath.Join(outDir, "water_height.png")); !os.IsNotExist(err) {
		t.Fatalf("water_height.png should not exist without -with-height")
	}

	// Verify caustics.json contents.
	raw, err := os.ReadFile(filepath.Join(outDir, "caustics.json"))
	if err != nil {
		t.Fatalf("read caustics.json: %v", err)
	}
	var manifest mediatrimsheet.CausticManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("unmarshal caustics.json: %v", err)
	}
	if manifest.Cols != 4 || manifest.Rows != 4 || manifest.Frames != 16 || manifest.FrameSize != 32 ||
		manifest.FPS != 30 || !manifest.Tileable || !manifest.Loopable || manifest.ChromaticDispersion != 0.3 {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
}

func TestCausticCommandWithHeightAndStyles(t *testing.T) {
	for _, style := range mediatrimsheet.CausticStyles() {
		outDir := filepath.Join(t.TempDir(), style)
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"caustic",
			"-style", style,
			"-cols", "2",
			"-rows", "2",
			"-frame-size", "24",
			"-with-height",
			"-out-dir", outDir,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("style %s: exit %d, stderr=%s", style, code, stderr.String())
		}
		heightPath := filepath.Join(outDir, "water_height.png")
		f, err := os.Open(heightPath)
		if err != nil {
			t.Fatalf("style %s: open water_height.png: %v", style, err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("style %s: decode water_height.png: %v", style, err)
		}
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("style %s: water_height.png got %dx%d, want 48x48", style, img.Bounds().Dx(), img.Bounds().Dy())
		}

		raw, err := os.ReadFile(filepath.Join(outDir, "caustics.json"))
		if err != nil {
			t.Fatalf("style %s: read caustics.json: %v", style, err)
		}
		var manifest mediatrimsheet.CausticManifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatalf("style %s: unmarshal caustics.json: %v", style, err)
		}
		if manifest.WaterHeight != "water_height.png" {
			t.Fatalf("style %s: expected waterHeight in manifest, got %q", style, manifest.WaterHeight)
		}
	}
}

func TestCausticCommandUsageErrors(t *testing.T) {
	outDir := t.TempDir()
	cases := [][]string{
		{"caustic"},
		{"caustic", "-out-dir", outDir, "extra-arg"},
		{"caustic", "-out-dir", outDir, "-style", "unknown"},
		{"caustic", "-out-dir", outDir, "-dispersion", "1.5"},
		{"caustic", "-out-dir", outDir, "-cols", "0"},
		{"caustic", "-out-dir", outDir, "-fps", "0"},
		{"caustic", "-out-dir", outDir, "-normal-strength", "0"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("args %v: got exit %d, want ExitUsage (%d)", args, code, ExitUsage)
		}
	}
}
