package cmdp

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPBRTexCLI(t *testing.T) {
	t.Run("json-cobblestone", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "cobble")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"pbrtex",
			"-preset", "cobblestone",
			"-size", "64",
			"-scale", "3",
			"-wear", "0.45",
			"-tint", "#ffeecc",
			"-directx",
			"-seed", "99",
			"-out-dir", outDir,
			"-json",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}

		var doc pbrtexResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "pbrtex" || doc.Preset != "cobblestone" {
			t.Fatalf("unexpected doc: %+v", doc)
		}
		if doc.Size != 64 || doc.Scale != 3 || !doc.DirectX || doc.Seed != 99 || doc.Tint != "#ffeecc" {
			t.Fatalf("unexpected params in doc: %+v", doc)
		}
		if len(doc.Files) != 7 {
			t.Fatalf("expected 7 files in doc, got %d: %+v", len(doc.Files), doc.Files)
		}
		for _, key := range []string{"albedo", "normal", "roughness", "metallic", "ao", "height", "orm"} {
			p, ok := doc.Files[key]
			if !ok {
				t.Fatalf("missing key %q in files map", key)
			}
			if _, err := os.Stat(p); err != nil {
				t.Fatalf("expected file %s for %s: %v", p, key, err)
			}
			img := clikittest.ReadNRGBA(t, p)
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("%s size = %dx%d, want 64x64", key, img.Bounds().Dx(), img.Bounds().Dy())
			}
		}
	})

	t.Run("plain-default-brick", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "brick")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"pbrtex",
			"-size", "64",
			"-out-dir", outDir,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		if !strings.Contains(stdout.String(), "brick") {
			t.Fatalf("expected plain summary mentioning brick, got %q", stdout.String())
		}
		for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "metallic.png", "ao.png", "height.png", "orm.png"} {
			if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
				t.Fatalf("missing %s: %v", name, err)
			}
		}
	})
}

func TestPBRTexCLIUsageErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "err")
	cases := [][]string{
		{"pbrtex"},
		{"pbrtex", "-preset", "brick"},
		{"pbrtex", "-preset", "unknown-mat", "-out-dir", outDir},
		{"pbrtex", "-size", "32", "-out-dir", outDir},
		{"pbrtex", "-size", "4096", "-out-dir", outDir},
		{"pbrtex", "-scale", "0", "-out-dir", outDir},
		{"pbrtex", "-scale", "17", "-out-dir", outDir},
		{"pbrtex", "-wear", "-0.1", "-out-dir", outDir},
		{"pbrtex", "-wear", "1.5", "-out-dir", outDir},
		{"pbrtex", "-tint", "not-hex", "-out-dir", outDir},
		{"pbrtex", "extra-arg", "-out-dir", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
