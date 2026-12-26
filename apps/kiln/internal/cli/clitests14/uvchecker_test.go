package clitests14

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

func decodeUVCheckerPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}

func TestUVCheckerCLIAllTypesAndJSON(t *testing.T) {
	dir := t.TempDir()

	for _, typ := range mediacore.UVCheckerTypes() {
		out := filepath.Join(dir, typ+".png")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{
			"gen", "tex", "uvchecker",
			"-type", typ,
			"-size", "256",
			"-tiles", "8",
			"-subtiles", "4",
			"-labels=true",
			"-o", out,
			"-json",
		}, bytes.NewReader(nil), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("uvchecker -type %s exit %d; stderr:\n%s\nstdout:\n%s", typ, code, stderr.String(), stdout.String())
		}

		var doc clitexpack.UvcheckerResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json (%s): %v\n%s", typ, err, stdout.String())
		}
		if !doc.OK || doc.Command != "gen" || doc.Generator != "tex/uvchecker" || string(doc.Type) != typ ||
			doc.Size != 256 || doc.Tiles != 8 || doc.Subtiles != 4 || !doc.Labels || doc.Output != out {
			t.Fatalf("unexpected JSON result for %s: %+v", typ, doc)
		}

		img := decodeUVCheckerPNG(t, out)
		if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
			t.Fatalf("%s bounds = %v, want 256x256", typ, img.Bounds())
		}
	}
}

func TestUVCheckerCLITextOutputAndNoLabels(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "nolabels.png")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "tex", "uvchecker",
		"-size", "128",
		"-tiles", "4",
		"-subtiles", "2",
		"-labels=false",
		"-o", out,
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("uvchecker exit %d; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "color-grid") || !strings.Contains(stdout.String(), "128x128") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	img := decodeUVCheckerPNG(t, out)
	if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
		t.Fatalf("bounds = %v, want 128x128", img.Bounds())
	}
}

func TestUVCheckerCLIErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.png")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "tex", "uvchecker"}},
		{"non-png -o", []string{"gen", "tex", "uvchecker", "-o", filepath.Join(dir, "bad.jpg")}},
		{"invalid type", []string{"gen", "tex", "uvchecker", "-type", "invalid-grid", "-o", out}},
		{"size too small", []string{"gen", "tex", "uvchecker", "-size", "32", "-o", out}},
		{"size too large", []string{"gen", "tex", "uvchecker", "-size", "8192", "-o", out}},
		{"tiles too small", []string{"gen", "tex", "uvchecker", "-tiles", "1", "-o", out}},
		{"tiles too large", []string{"gen", "tex", "uvchecker", "-tiles", "64", "-o", out}},
		{"subtiles too small", []string{"gen", "tex", "uvchecker", "-subtiles", "0", "-o", out}},
		{"subtiles too large", []string{"gen", "tex", "uvchecker", "-subtiles", "16", "-o", out}},
		{"extra positional arg", []string{"gen", "tex", "uvchecker", "-o", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, bytes.NewReader(nil), &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("%s: exit code = %d, want %d (stderr=%q)", tc.name, code, clicore.ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json failure envelope on invalid type.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"gen", "tex", "uvchecker", "-type", "nope", "-o", out, "-json"}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("json invalid type exit = %d, want %d", code, clicore.ExitUsage)
	}
	var env clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if env.OK || env.Command != "gen" || env.Generator != "tex/uvchecker" || env.Error == "" {
		t.Fatalf("unexpected failure json envelope: %+v", env)
	}
}
