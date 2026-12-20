package clitests5

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"golang.org/x/image/font/gofont/goregular"
)

func TestFontAtlasWritesAtlasAndLayouts(t *testing.T) {
	dir := t.TempDir()
	fontPath := filepath.Join(dir, "goregular.ttf")
	if err := os.WriteFile(fontPath, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	charsFile := filepath.Join(dir, "chars.txt")
	if err := os.WriteFile(charsFile, []byte("Kiln\u4e00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"fontatlas", "-out-dir", out, "-type", "mtsdf", "-em-size", "16", "-charset", "48-57", "-charset-file", charsFile, "-preview", "Kiln 42", "-json", fontPath}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln fontatlas exited %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc climatops.FontatlasResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode %s: %v", stdout.String(), err)
	}
	if doc.Glyphs != 14 || len(doc.Missing) != 1 || doc.Missing[0] != "U+4E00" || doc.Type != "mtsdf" || doc.Family != "Go" {
		t.Errorf("result %+v", doc)
	}
	for _, p := range []string{doc.Image, doc.BMFont, doc.Layout, doc.Preview} {
		if filepath.Dir(p) != out || !strings.HasPrefix(filepath.Base(p), "goregular") {
			t.Errorf("output %s not named after the font in %s", p, out)
		}
	}
	f, err := os.Open(doc.Image)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != doc.Width || b.Dy() != doc.Height {
		t.Errorf("atlas is %v, result says %dx%d", b, doc.Width, doc.Height)
	}
	fnt, err := os.ReadFile(doc.BMFont)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(fnt, []byte(`page id=0 file="goregular.png"`)) || !bytes.Contains(fnt, []byte("chars count=14\n")) || !bytes.Contains(fnt, []byte("distanceField fieldType=mtsdf distanceRange=4\n")) {
		t.Errorf("BMFont file:\n%s", fnt)
	}
}

func TestFontAtlasRejectsBadFlags(t *testing.T) {
	for _, args := range [][]string{
		{"fontatlas", "-out-dir", t.TempDir(), "-type", "psdf", "x.ttf"},
		{"fontatlas", "-out-dir", t.TempDir(), "-charset", "z-a", "x.ttf"},
		{"fontatlas", "x.ttf"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v exited %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

// TestFontAtlasLabelStyle writes a label style beside a distance field atlas of a font file: it names the font's family at the baked em size, and NSGo Game loads the font from the .fnt and lays out the preview text with it.
func TestFontAtlasLabelStyle(t *testing.T) {
	dir := t.TempDir()
	fontPath := filepath.Join(dir, "goregular.ttf")
	if err := os.WriteFile(fontPath, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	style := filepath.Join(dir, "body.labelstyle.yaml")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"fontatlas", "-out-dir", filepath.Join(dir, "out"), "-em-size", "24", "-preview", "Kiln", "-label-style", style, "-json", fontPath}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln fontatlas exited %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc climatops.FontatlasResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	r := doc.LabelStyle
	if r == nil || r.Font != "Go" || r.Size != 24 || r.Color != "#ffffff" || r.SampleText != "Kiln" || r.SampleWidth <= 0 || r.LineHeight <= r.Base {
		t.Fatalf("label style %+v", r)
	}
	data, err := os.ReadFile(style)
	if err != nil || !strings.Contains(string(data), "type: labelStyle") || !strings.Contains(string(data), "font: Go") {
		t.Errorf("label style file (%v):\n%s", err, data)
	}
}
