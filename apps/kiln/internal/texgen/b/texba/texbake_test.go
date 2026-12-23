package texba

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

func TestTexBakeCLIList(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "tex", "bake", "-list", "-json"}, bytes.NewReader(nil), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen tex bake -list -json exit %d; stderr:\n%s", code, stderr.String())
	}
	var doc texbakeListResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal list json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || len(doc.Materials) != 16 {
		t.Fatalf("unexpected list result: ok=%v cmd=%q len=%d", doc.OK, doc.Command, len(doc.Materials))
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"gen", "tex", "bake", "-list"}, bytes.NewReader(nil), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen tex bake -list exit %d; stderr:\n%s", code, stderr.String())
	}
	for _, name := range mediasprite.PBRMaterials() {
		if !strings.Contains(stdout.String(), name) {
			t.Fatalf("expected %q in -list output:\n%s", name, stdout.String())
		}
	}
}

func TestTexBakeCLIAll16Materials(t *testing.T) {
	for _, mat := range mediasprite.PBRMaterials() {
		t.Run(mat, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), mat)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "bake",
				"-material", mat,
				"-size", "64",
				"-scale", "1",
				"-wear", "0.15",
				"-normal-strength", "2.5",
				"-seed", "5",
				"-out-dir", outDir,
				"-json",
			}, bytes.NewReader(nil), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen tex bake %s exit %d; stderr:\n%s\nstdout:\n%s", mat, code, stderr.String(), stdout.String())
			}

			var doc texbakeResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || string(doc.Material) != mat ||
				doc.Size != 64 || doc.Scale != 1 || doc.Seed != 5 {
				t.Fatalf("unexpected gen tex bake result: %+v", doc)
			}

			for _, name := range []string{"albedo.png", "normal.png", "orm.png", "height.png"} {
				img := decodeTexBakePNG(t, filepath.Join(outDir, name))
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", name, img.Bounds())
				}
			}

			raw, err := os.ReadFile(filepath.Join(outDir, "material.json"))
			if err != nil {
				t.Fatalf("read material.json: %v", err)
			}
			var manifest mediasprite.PBRMaterialManifest
			if err := json.Unmarshal(raw, &manifest); err != nil {
				t.Fatalf("unmarshal material.json: %v", err)
			}
			if string(manifest.Material) != mat || manifest.Size != 64 || manifest.Seed != 5 ||
				manifest.TileabilityError != doc.TileabilityError {
				t.Fatalf("unexpected material.json: %+v", manifest)
			}
		})
	}
}

func TestTexBakeCLIHumanOutputAndDeterminism(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "run1")
	dir2 := filepath.Join(t.TempDir(), "run2")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "bake",
		"-material", "metal-plate",
		"-size", "64",
		"-scale", "2",
		"-seed", "11",
		"-out-dir", dir1,
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen tex bake exit %d; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "baked metal-plate PBR material (64x64 px") {
		t.Fatalf("unexpected human stdout: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "bake",
		"-material", "metal-plate",
		"-size", "64",
		"-scale", "2",
		"-seed", "11",
		"-out-dir", dir2,
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen tex bake second run exit %d; stderr:\n%s", code, stderr.String())
	}

	for _, name := range []string{"albedo.png", "normal.png", "orm.png", "height.png", "material.json"} {
		b1, err := os.ReadFile(filepath.Join(dir1, name))
		if err != nil {
			t.Fatalf("read %s run1: %v", name, err)
		}
		b2, err := os.ReadFile(filepath.Join(dir2, name))
		if err != nil {
			t.Fatalf("read %s run2: %v", name, err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("%s differs between identical deterministic runs", name)
		}
	}
}

func TestTexBakeCLIUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing out-dir", []string{"gen", "tex", "bake", "-material", "brick"}},
		{"bad material", []string{"gen", "tex", "bake", "-material", "lava", "-out-dir", t.TempDir()}},
		{"bad size", []string{"gen", "tex", "bake", "-size", "4", "-out-dir", t.TempDir()}},
		{"bad scale", []string{"gen", "tex", "bake", "-scale", "0", "-out-dir", t.TempDir()}},
		{"bad wear", []string{"gen", "tex", "bake", "-wear", "1.5", "-out-dir", t.TempDir()}},
		{"bad normal-strength", []string{"gen", "tex", "bake", "-normal-strength", "0", "-out-dir", t.TempDir()}},
		{"positional arg", []string{"gen", "tex", "bake", "extra", "-out-dir", t.TempDir()}},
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
			if doc.OK || doc.Command != "gen" || doc.Error == "" {
				t.Fatalf("unexpected JSON error envelope: %+v", doc)
			}
		})
	}
}

func decodeTexBakePNG(t *testing.T, path string) image.Image {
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
