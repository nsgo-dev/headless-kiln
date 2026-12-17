package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func writeTestNRGBA(t *testing.T, path string, img *image.NRGBA) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}

func readTestNRGBA(t *testing.T, path string) *image.NRGBA {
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
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			out.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}
	return out
}

func solidNRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexPackManualAndSwizzle(t *testing.T) {
	dir := t.TempDir()
	ormPath := filepath.Join(dir, "orm.png")
	roughPath := filepath.Join(dir, "rough.png")
	outPath := filepath.Join(dir, "packed.png")

	writeTestNRGBA(t, ormPath, solidNRGBA(3, 5, color.NRGBA{R: 220, G: 100, B: 40, A: 255}))
	writeTestNRGBA(t, roughPath, solidNRGBA(2, 2, color.NRGBA{R: 51, G: 51, B: 51, A: 255}))

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texpack",
		"-r", ormPath + ":b",
		"-g", "1.0",
		"-b", "0.0",
		"-a", "~" + roughPath,
		"-pot",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc texpackResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Mode != "pack" || doc.Width != 4 || doc.Height != 8 {
		t.Fatalf("unexpected result doc: %+v", doc)
	}
	got := readTestNRGBA(t, outPath)
	if got.Bounds().Dx() != 4 || got.Bounds().Dy() != 8 {
		t.Fatalf("output size = %dx%d, want 4x8", got.Bounds().Dx(), got.Bounds().Dy())
	}
	p := got.NRGBAAt(2, 4)
	if p != (color.NRGBA{R: 40, G: 255, B: 0, A: 204}) {
		t.Fatalf("pixel = %+v, want {40 255 0 204}", p)
	}
}

func TestTexPackPresets(t *testing.T) {
	dir := t.TempDir()
	aoPath := filepath.Join(dir, "ao.png")
	roughPath := filepath.Join(dir, "rough.png")
	metalPath := filepath.Join(dir, "metal.png")
	albedoPath := filepath.Join(dir, "albedo.png")
	alphaPath := filepath.Join(dir, "alpha.png")

	writeTestNRGBA(t, aoPath, solidNRGBA(4, 4, color.NRGBA{R: 200, G: 200, B: 200, A: 255}))
	writeTestNRGBA(t, roughPath, solidNRGBA(4, 4, color.NRGBA{R: 60, G: 60, B: 60, A: 255}))
	writeTestNRGBA(t, metalPath, solidNRGBA(4, 4, color.NRGBA{R: 250, G: 250, B: 250, A: 255}))
	writeTestNRGBA(t, albedoPath, solidNRGBA(4, 4, color.NRGBA{R: 10, G: 20, B: 30, A: 255}))
	writeTestNRGBA(t, alphaPath, solidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := []struct {
		name string
		args []string
		want color.NRGBA
	}{
		{
			name: "orm",
			args: []string{"-preset", "orm", "-ao", aoPath, "-roughness", roughPath, "-metallic", metalPath},
			want: color.NRGBA{R: 200, G: 60, B: 250, A: 255},
		},
		{
			name: "rma",
			args: []string{"-preset", "rma", "-ao", aoPath, "-roughness", roughPath, "-metallic", metalPath},
			want: color.NRGBA{R: 60, G: 250, B: 200, A: 255},
		},
		{
			name: "unity-mask",
			args: []string{"-preset", "unity-mask", "-ao", aoPath, "-roughness", roughPath, "-metallic", metalPath},
			want: color.NRGBA{R: 250, G: 200, B: 255, A: 195},
		},
		{
			name: "albedo-alpha",
			args: []string{"-preset", "albedo-alpha", "-albedo", albedoPath, "-alpha", alphaPath},
			want: color.NRGBA{R: 10, G: 20, B: 30, A: 128},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".png")
			var stdout, stderr bytes.Buffer
			args := append([]string{"texpack"}, tc.args...)
			args = append(args, "-o", outPath)
			if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("exit %d, stderr=%s", code, stderr.String())
			}
			got := readTestNRGBA(t, outPath).NRGBAAt(1, 1)
			if got != tc.want {
				t.Fatalf("preset %s pixel = %+v, want %+v", tc.name, got, tc.want)
			}
		})
	}
}

func TestTexPackNormalMap(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "nrm.png")
	outPath := filepath.Join(dir, "nrm_gl.png")

	writeTestNRGBA(t, inPath, solidNRGBA(4, 4, color.NRGBA{R: 180, G: 60, B: 200, A: 255}))

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texpack",
		"-normal", inPath,
		"-flip-y",
		"-normal-strength", "1.5",
		"-renormalize",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc texpackResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !doc.OK || doc.Mode != "normal" || !doc.FlipY || !doc.Renormalize || doc.NormalStrength == nil || *doc.NormalStrength != 1.5 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	got := readTestNRGBA(t, outPath).NRGBAAt(0, 0)
	if got.G <= 128 {
		t.Fatalf("expected flipped green > 128 (original G=60), got %+v", got)
	}
	nx := (float64(got.R)/255.0)*2 - 1
	ny := (float64(got.G)/255.0)*2 - 1
	nz := (float64(got.B)/255.0)*2 - 1
	length := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if math.Abs(length-1.0) > 0.02 {
		t.Fatalf("normal %+v length = %.4f, want ~1.0", got, length)
	}
}

func TestTexPackDilate(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "island.png")
	outPath := filepath.Join(dir, "dilated.png")

	src := image.NewNRGBA(image.Rect(0, 0, 5, 5))
	src.SetNRGBA(2, 2, color.NRGBA{R: 180, G: 90, B: 30, A: 255})
	writeTestNRGBA(t, inPath, src)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texpack", "-in", inPath, "-dilate", "1", "-o", outPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}
	got := readTestNRGBA(t, outPath)
	// Adjacent pixel must have bled RGB and preserved A=0.
	if p := got.NRGBAAt(1, 2); p != (color.NRGBA{R: 180, G: 90, B: 30, A: 0}) {
		t.Fatalf("dilated neighbor (1,2) = %+v, want {180 90 30 0}", p)
	}
	// Pixel at distance 2 must still be zero.
	if p := got.NRGBAAt(0, 0); p != (color.NRGBA{R: 0, G: 0, B: 0, A: 0}) {
		t.Fatalf("outside dilation (0,0) = %+v, want {0 0 0 0}", p)
	}
}

func TestTexPackUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")
	cases := [][]string{
		{"texpack", "-r", "1.0"}, // missing -o
		{"texpack", "-o", out},   // missing mode/inputs
		{"texpack", "-o", out, "-preset", "bogus"},
		{"texpack", "-o", out, "-r", "1.0", "-flip-y"},
		{"texpack", "-o", out, "-r", "1.0", "-dilate", "-1"},
		{"texpack", "-o", out, "-r", "1.0", "-normal", "n.png"},
		{"texpack", "-o", out, "-r", "1.0", "extra.png"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}

func TestTexPackHDRPDetail(t *testing.T) {
	dir := t.TempDir()
	albedo := filepath.Join(dir, "albedo.png")
	normal := filepath.Join(dir, "normal.png")
	rough := filepath.Join(dir, "rough.png")
	out := filepath.Join(dir, "detail.png")
	writeTestNRGBA(t, albedo, solidNRGBA(4, 4, color.NRGBA{R: 200, G: 100, B: 50, A: 255}))
	writeTestNRGBA(t, normal, solidNRGBA(4, 4, color.NRGBA{R: 60, G: 190, B: 230, A: 255}))
	writeTestNRGBA(t, rough, solidNRGBA(4, 4, color.NRGBA{R: 51, G: 51, B: 51, A: 255}))

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texpack", "-preset", "hdrp-detail", "-albedo", albedo, "-normal", normal, "-roughness", rough, "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc texpackResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Mode != "pack" || doc.Preset != "hdrp-detail" {
		t.Fatalf("doc = %+v", doc)
	}
	// R is the albedo's luminance (0.2126, 0.7152, 0.0722), G the normal's Y, B the smoothness (1 - roughness), A the normal's X.
	luma := (0.2126*200 + 0.7152*100 + 0.0722*50)
	p := readTestNRGBA(t, out).NRGBAAt(1, 1)
	if math.Abs(float64(p.R)-luma) > 1 || p.G != 190 || p.B != 204 || p.A != 60 {
		t.Fatalf("pixel = %+v, want R~%.1f G 190 B 204 A 60", p, luma)
	}

	// Without sources every channel is the neutral 0.5.
	stdout.Reset()
	if code := Run([]string{"texpack", "-preset", "hdrp-detail", "-size", "2x2", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}
	if p := readTestNRGBA(t, out).NRGBAAt(0, 0); p.R < 127 || p.R > 128 || p.G != p.R || p.B != p.R || p.A != p.R {
		t.Fatalf("neutral pixel = %+v", p)
	}
}
