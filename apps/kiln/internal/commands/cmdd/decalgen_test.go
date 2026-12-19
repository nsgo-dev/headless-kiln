package cmdd

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecalGenCLISingle(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "bullet")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"decalgen",
		"-type", "bullet-hole",
		"-out-dir", outDir,
		"-size", "64",
		"-seed", "3",
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("decalgen single exit %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}

	var doc decalgenResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "decalgen" || doc.Sheet || doc.Cols != 1 || doc.Rows != 1 ||
		doc.CellSize != 64 || doc.Width != 64 || doc.Height != 64 || doc.Seed != 3 ||
		doc.AtlasFile != "" || len(doc.Decals) != 1 || doc.Decals[0].Type != "bullet-hole" {
		t.Fatalf("unexpected single decalgen result: %+v", doc)
	}

	for _, name := range []string{"albedo.png", "normal.png", "orm.png"} {
		img := decodeDecalPNG(t, filepath.Join(outDir, name))
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s bounds = %v, want 64x64", name, img.Bounds())
		}
	}
	if _, err := os.Stat(filepath.Join(outDir, "atlas.json")); !os.IsNotExist(err) {
		t.Fatalf("single decal should not write atlas.json")
	}
}

func TestDecalGenCLISheet(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "sheet")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"decalgen",
		"-type", "sheet",
		"-out-dir", outDir,
		"-size", "48",
		"-seed", "5",
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("decalgen sheet exit %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}

	var doc decalgenResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || !doc.Sheet || doc.Cols != 4 || doc.Rows != 2 ||
		doc.Width != 192 || doc.Height != 96 || len(doc.Decals) != 8 {
		t.Fatalf("unexpected sheet decalgen result: %+v", doc)
	}

	for _, name := range []string{"albedo.png", "normal.png", "orm.png"} {
		img := decodeDecalPNG(t, filepath.Join(outDir, name))
		if img.Bounds().Dx() != 192 || img.Bounds().Dy() != 96 {
			t.Fatalf("%s bounds = %v, want 192x96", name, img.Bounds())
		}
	}

	raw, err := os.ReadFile(filepath.Join(outDir, "atlas.json"))
	if err != nil {
		t.Fatalf("read atlas.json: %v", err)
	}
	var manifest decalAtlasManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("unmarshal atlas.json: %v", err)
	}
	if manifest.Cols != 4 || manifest.Rows != 2 || manifest.CellSize != 48 ||
		manifest.Width != 192 || manifest.Height != 96 || len(manifest.Decals) != 8 {
		t.Fatalf("unexpected atlas.json manifest: %+v", manifest)
	}
	for i, d := range manifest.Decals {
		if d.UV[0] < 0 || d.UV[1] < 0 || d.UV[2] > 1 || d.UV[3] > 1 || d.UV[2] <= d.UV[0] || d.UV[3] <= d.UV[1] {
			t.Fatalf("decal %d (%s) invalid UV rect: %v", i, d.Type, d.UV)
		}
	}
}

func TestDecalGenCLICustomSubset(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "subset")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"decalgen",
		"-type", "crack,vent,rivets,warning",
		"-out-dir", outDir,
		"-size", "48",
		"-color", "#ff8800",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("decalgen subset exit %d; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "generated 2x2 decal atlas") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	img := decodeDecalPNG(t, filepath.Join(outDir, "albedo.png"))
	if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
		t.Fatalf("albedo.png bounds = %v, want 96x96", img.Bounds())
	}
}

func TestDecalGenCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing out-dir", []string{"decalgen", "-type", "crack"}},
		{"unknown type", []string{"decalgen", "-type", "bogus", "-out-dir", dir}},
		{"extra positional", []string{"decalgen", "-out-dir", dir, "extra"}},
		{"bad size", []string{"decalgen", "-type", "vent", "-out-dir", dir, "-size", "8"}},
		{"bad color", []string{"decalgen", "-type", "rune", "-out-dir", dir, "-color", "nope"}},
		{"bad normal strength", []string{"decalgen", "-type", "grate", "-out-dir", dir, "-normal-strength", "0"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(append(tc.args, "-json"), bytes.NewReader(nil), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("exit = %d, want %d; stderr:\n%s", code, ExitUsage, stderr.String())
			}
			var doc clikit.Result
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("expected valid JSON error envelope, got %v\n%s", err, stdout.String())
			}
			if doc.OK || doc.Command != "decalgen" || doc.Error == "" {
				t.Fatalf("unexpected failure JSON envelope: %+v", doc)
			}
		})
	}
}

func decodeDecalPNG(t *testing.T, path string) image.Image {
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
