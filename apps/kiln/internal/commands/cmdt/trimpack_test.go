package cmdt

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
)

func TestTrimPackCLIAllStylesAndTrimCompat(t *testing.T) {
	for _, style := range append(mediatrimsheet.TrimStyles(), mediatrimsheet.WeatheredTrimStyles()...) {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)

			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"trimpack",
				"-style", style,
				"-out-dir", outDir,
				"-size", "128",
				"-seed", "7",
				"-width", "2.0",
				"-json",
			}, bytes.NewReader(nil), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("trimpack %s exit %d; stderr:\n%s\nstdout:\n%s", style, code, stderr.String(), stdout.String())
			}

			var doc trimpackResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "trimpack" || string(doc.Style) != style ||
				doc.Size != 128 || doc.Width != 2.0 || doc.Seed != 7 || doc.BitDepth != 16 ||
				len(doc.Strips) < 5 || (doc.Wear != nil) != mediatrimsheet.TrimStyle(style).Weathered() {
				t.Fatalf("unexpected trimpack result: %+v", doc)
			}

			maps := []string{"albedo.png", "normal.png", "orm.png", "roughness.png", "metallic.png", "ao.png", "height.png"}
			if doc.Emissive != "" {
				maps = append(maps, "emissive.png")
			}
			for _, name := range maps {
				img := decodeTrimPackPNG(t, filepath.Join(outDir, name))
				if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
					t.Fatalf("%s bounds = %v, want 128x128", name, img.Bounds())
				}
			}

			raw, err := os.ReadFile(filepath.Join(outDir, "trimsheet.json"))
			if err != nil {
				t.Fatalf("read trimsheet.json: %v", err)
			}
			var manifest mediatrimsheet.TrimSheetManifest
			if err := json.Unmarshal(raw, &manifest); err != nil {
				t.Fatalf("unmarshal trimsheet.json: %v", err)
			}
			if string(manifest.Style) != style || manifest.Size != 128 || manifest.Width != 2.0 || len(manifest.Strips) != len(doc.Strips) || manifest.Trim != trimpackSheet || (manifest.Emissive == "") != (doc.Emissive == "") {
				t.Fatalf("unexpected trimsheet.json: %+v", manifest)
			}

			// The sheet must load as kiln trim loads it, strictly, and keep every strip and the sheet's width and size.
			spec, err := scenevetclinic.LoadTrimSheetSpec(doc.Trim)
			if err != nil {
				t.Fatalf("kiln trim rejects %s: %v", doc.Trim, err)
			}
			if spec.Width != 2.0 || spec.Size != 128 || len(spec.Strips) != len(manifest.Strips) {
				t.Fatalf("unexpected trim sheet: %+v", spec)
			}
			if last := spec.Strips[len(spec.Strips)-1]; last.Match != "default" {
				t.Fatalf("the default strip should come last so kiln trim map tries every other first: %+v", spec.Strips)
			}
			guideImg, err := scenevetclinic.RenderTrimGuide(spec, 128)
			if err != nil {
				t.Fatalf("RenderTrimGuide rejected trimpack manifest for %s: %v", style, err)
			}
			if guideImg.Bounds().Dx() != 128 || guideImg.Bounds().Dy() != 128 {
				t.Fatalf("unexpected guide bounds: %v", guideImg.Bounds())
			}
		})
	}
}

func TestTrimPackCLIHumanOutputAndBitDepth8(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "wood8")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"trimpack",
		"-style", "wood",
		"-out-dir", outDir,
		"-size", "64",
		"-bit-depth", "8",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("trimpack exit %d; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "generated wood trim sheet (64x64 px") ||
		!strings.Contains(stdout.String(), "8-bit height") {
		t.Fatalf("unexpected human stdout: %q", stdout.String())
	}
	hImg := decodeTrimPackPNG(t, filepath.Join(outDir, "height.png"))
	if _, ok := hImg.(*image.Gray); !ok {
		t.Fatalf("expected 8-bit *image.Gray for -bit-depth 8, got %T", hImg)
	}
}

func TestTrimPackCLIUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing out-dir", []string{"trimpack", "-style", "scifi"}},
		{"bad style", []string{"trimpack", "-style", "neon", "-out-dir", t.TempDir()}},
		{"bad size", []string{"trimpack", "-size", "16", "-out-dir", t.TempDir()}},
		{"bad bit-depth", []string{"trimpack", "-bit-depth", "32", "-out-dir", t.TempDir()}},
		{"bad width", []string{"trimpack", "-width", "0", "-out-dir", t.TempDir()}},
		{"positional arg", []string{"trimpack", "extra", "-out-dir", t.TempDir()}},
		{"wear on a plain style", []string{"trimpack", "-style", "wood", "-wear", "0.5", "-out-dir", t.TempDir()}},
		{"wear out of range", []string{"trimpack", "-style", "cyber-trim", "-wear", "2", "-out-dir", t.TempDir()}},
		{"weathered size too large", []string{"trimpack", "-style", "ornate-wood", "-size", "4096", "-out-dir", t.TempDir()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(append(tc.args, "-json"), bytes.NewReader(nil), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d; stdout=%s stderr=%s", ExitUsage, code, stdout.String(), stderr.String())
			}
			var doc clikit.Result
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("expected JSON error envelope, got %q: %v", stdout.String(), err)
			}
			if doc.OK || doc.Command != "trimpack" || doc.Error == "" {
				t.Fatalf("unexpected JSON error envelope: %+v", doc)
			}
		})
	}
}

func decodeTrimPackPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png %s: %v", path, err)
	}
	return img
}

// TestTrimPackCLIWeatheredWearAndDirectX runs a weathered style as kiln trimtex ran its themes: -wear and -directx reach the report and manifest, and the glowing style writes its emissive map.
func TestTrimPackCLIWeatheredWearAndDirectX(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "cyber")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"trimpack", "-style", "cyber-trim", "-wear", "0.6", "-directx", "-size", "64", "-seed", "9", "-out-dir", outDir, "-json"}, bytes.NewReader(nil), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("trimpack exit %d; stderr:\n%s", code, stderr.String())
	}
	var doc trimpackResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if doc.Wear == nil || *doc.Wear != 0.6 || !doc.DirectX || doc.Emissive == "" {
		t.Fatalf("unexpected weathered result: %+v", doc)
	}
	raw, err := os.ReadFile(doc.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var manifest mediatrimsheet.TrimSheetManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Wear == nil || *manifest.Wear != 0.6 || !manifest.DirectX || manifest.Emissive != "emissive.png" {
		t.Fatalf("unexpected trimsheet.json: %+v", manifest)
	}
	decodeTrimPackPNG(t, doc.Emissive)
}
