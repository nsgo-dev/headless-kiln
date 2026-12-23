package cmdco

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeStrip writes an 8x2 indexed image whose pixels are indices 0..7 in each row, over an 8-colour palette, and returns its path.
func writeStrip(t *testing.T, dir string) string {
	t.Helper()
	pal := make(color.Palette, 8)
	for i := range pal {
		pal[i] = color.NRGBA{R: uint8(30 * i), G: 100, B: uint8(255 - 30*i), A: 255}
	}
	img := image.NewPaletted(image.Rect(0, 0, 8, 2), pal)
	for i := range img.Pix {
		img.Pix[i] = uint8(i % 8)
	}
	path := filepath.Join(dir, "strip.png")
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runColorcycle(t *testing.T, wantCode int, args ...string) ColorcycleResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"colorcycle", "-json"}, args...), bytes.NewReader(nil), &out, &errBuf)
	var doc ColorcycleResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("colorcycle %v: %v\n%s\n%s", args, err, out.String(), errBuf.String())
	}
	if code != wantCode {
		t.Fatalf("colorcycle %v exited %d, want %d: %s", args, code, wantCode, doc.Error)
	}
	return doc
}

func TestColorcycleDefaults(t *testing.T) {
	dir := t.TempDir()
	in := writeStrip(t, dir)
	doc := runColorcycle(t, ExitOK, in, "-range", "0:3:6", "-fps", "6")
	if doc.Output != filepath.Join(dir, "strip-colorcycle.png") || doc.Meta != filepath.Join(dir, "strip-colorcycle.json") {
		t.Errorf("outputs %q %q", doc.Output, doc.Meta)
	}
	if doc.Frames != 4 || doc.LoopFrames != 4 || !doc.Seamless || doc.Ranges[0].PeriodSeconds != 4.0/6 {
		t.Errorf("result %+v", doc)
	}
	var atlas struct {
		FPS    int `json:"fps"`
		Frames []struct {
			Name     string `json:"name"`
			Duration int    `json:"duration"`
		} `json:"frames"`
	}
	data, err := os.ReadFile(doc.Meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &atlas); err != nil {
		t.Fatal(err)
	}
	if atlas.FPS != 6 || len(atlas.Frames) != 4 || atlas.Frames[0].Name != "strip-colorcycle_001" || atlas.Frames[0].Duration != 167 {
		t.Errorf("atlas %s", data)
	}
}

func TestColorcycleRuntimeOnly(t *testing.T) {
	dir := t.TempDir()
	in := writeStrip(t, dir)
	rt := filepath.Join(dir, "gpu")
	doc := runColorcycle(t, ExitOK, in, "-range", "0:3", "-range", "4:7:2:pingpong", "-runtime", rt)
	if doc.Output != "" || doc.Meta != "" {
		t.Errorf("-runtime alone wrote %q %q", doc.Output, doc.Meta)
	}
	for _, name := range []string{"strip-index.png", "strip-palette.png", "strip.colorcycle.wgsl", "strip.colorcycle.gdshader", "strip.colorcycle.json"} {
		if _, err := os.Stat(filepath.Join(rt, name)); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "strip-colorcycle.png")); err == nil {
		t.Error("-runtime alone also wrote a sheet")
	}
}

func TestColorcycleLoopCapped(t *testing.T) {
	dir := t.TempDir()
	in := writeStrip(t, dir)
	// Periods of 4 and 3 frames at one step a frame loop after 12, beyond -max-frames 10.
	doc := runColorcycle(t, ExitOK, in, "-range", "0:3:12", "-range", "4:6:12", "-max-frames", "10", "-o", filepath.Join(dir, "x.gif"))
	if doc.Frames != 10 || doc.Seamless || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != "loop-seam" {
		t.Errorf("result frames %d seamless %v diagnostics %+v", doc.Frames, doc.Seamless, doc.Diagnostics)
	}
	doc = runColorcycle(t, ExitOK, in, "-range", "0:3:12", "-seconds", "2", "-o", filepath.Join(dir, "y.gif"))
	if doc.Frames != 24 || !doc.Seamless || len(doc.Diagnostics) != 0 {
		t.Errorf("-seconds 2: frames %d seamless %v diagnostics %+v", doc.Frames, doc.Seamless, doc.Diagnostics)
	}
}

func TestColorcycleUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := writeStrip(t, dir)
	rgb := filepath.Join(dir, "rgb.png")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rgb, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{in}, "at least one -range"},
		{[]string{in, "-range", "0:4", "-range", "4:7"}, "both hold index 4"},
		{[]string{in, "-range", "0:8"}, "palette has 8 colours"},
		{[]string{in, "-range", "0:3:fast"}, "rate"},
		{[]string{rgb, "-range", "0:1"}, "give -palette"},
		{[]string{in, "-range", "0:3", "-frames", "4", "-seconds", "1"}, "not both"},
		{[]string{in, "-range", "0:3", "-o", "x.webp"}, ".png or .gif"},
		{[]string{in, "-range", "0:3", "-o", "x.gif", "-cols", "2"}, "describe a .png sheet"},
		{[]string{in, "-range", "0:3", "-atlas-format", "unity"}, "kiln or texturepacker"},
		{[]string{in, "-range", "0:3", "-fps", "0"}, "-fps"},
	} {
		doc := runColorcycle(t, ExitUsage, tc.args...)
		if !strings.Contains(doc.Error, tc.want) {
			t.Errorf("%v: error %q, want it to mention %q", tc.args, doc.Error, tc.want)
		}
	}
}
