package texmi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tmipWriteTestPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if (x+y)%2 == 0 {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			}
		}
	}
	if err := mediaexr.WritePNG(path, img); err != nil {
		t.Fatalf("write test PNG %s: %v", path, err)
	}
}

func TestTexMipEndToEndStripAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "checker.png")
	tmipWriteTestPNG(t, inPath, 16, 16)

	outDir := filepath.Join(dir, "mips")
	stripPath := filepath.Join(dir, "strip.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texmip",
		"-in", inPath,
		"-out-dir", outDir,
		"-filter", "lanczos",
		"-strip", stripPath,
		"-prefix", "tile_",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln texmip exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmipResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout JSON: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texmip" || doc.LevelCount != 5 || doc.Filter != "lanczos" || !doc.SRGB {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}
	if doc.Strip != stripPath {
		t.Fatalf("got strip=%q, want %q", doc.Strip, stripPath)
	}
	for _, lvl := range doc.Levels {
		p := filepath.Join(outDir, lvl.Filename)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing mip level file %s: %v", p, err)
		}
	}
	if _, err := os.Stat(stripPath); err != nil {
		t.Fatalf("missing strip file %s: %v", stripPath, err)
	}
}

func TestTexMipPlainOutputAndNormalMap(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "normal.png")
	tmipWriteTestPNG(t, inPath, 8, 8)
	outDir := filepath.Join(dir, "out")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texmip",
		"-in", inPath,
		"-out-dir", outDir,
		"-normal-map",
		"-max-levels", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln texmip plain exited %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "generated 2 mip levels") || !strings.Contains(stdout.String(), "normalMap=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestTexMipErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	tmipWriteTestPNG(t, inPath, 8, 8)

	// Missing -in -> ExitUsage
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texmip", "-out-dir", dir}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for missing -in, got %d", code)
	}

	// Missing -out-dir -> ExitUsage
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texmip", "-in", inPath}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for missing -out-dir, got %d", code)
	}

	// Bad -filter -> ExitUsage with JSON failure envelope
	stdout.Reset()
	stderr.Reset()
	code := Run([]string{"texmip", "-in", inPath, "-out-dir", dir, "-filter", "bogus", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage for bogus filter, got %d", code)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("expected valid failure JSON: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texmip" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}

	// Nonexistent input file -> ExitFailed
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texmip", "-in", filepath.Join(dir, "missing.png"), "-out-dir", dir}, strings.NewReader(""), &stdout, &stderr); code != ExitFailed {
		t.Fatalf("expected ExitFailed for missing input file, got %d", code)
	}
}

func TestTexMipRoughnessFromNormal(t *testing.T) {
	dir := t.TempDir()
	ormPath := filepath.Join(dir, "orm.png")
	orm := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	normal := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			orm.SetNRGBA(x, y, color.NRGBA{255, 100, 0, 255})
			nx := uint8(165)
			if (x+y)%2 == 1 {
				nx = 90
			}
			normal.SetNRGBA(x, y, color.NRGBA{nx, 128, 249, 255})
		}
	}
	normalPath := filepath.Join(dir, "normal.png")
	for p, img := range map[string]*image.NRGBA{ormPath: orm, normalPath: normal} {
		if err := mediaexr.WritePNG(p, img); err != nil {
			t.Fatal(err)
		}
	}
	ktx2Path := filepath.Join(dir, "orm.ktx2")
	outDir := filepath.Join(dir, "mips")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texmip", "-in", ormPath, "-roughness-from-normal", normalPath, "-out-dir", outDir, "-o", ktx2Path, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc tmipResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.SRGB || doc.RoughnessChannel != "g" || doc.KTX2 != ktx2Path || doc.LevelCount != 5 || doc.Levels[0].RoughnessRaise != 0 || doc.Levels[1].RoughnessRaise <= 0 {
		t.Fatalf("unexpected report: %+v", doc.TexMipReport)
	}
	data, err := os.ReadFile(ktx2Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, lvl := range doc.Levels {
		f, err := os.Open(filepath.Join(outDir, lvl.Filename))
		if err != nil {
			t.Fatal(err)
		}
		want, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		got, err := ktx2.DecodeRGBA(data, lvl.Level)
		if err != nil {
			t.Fatal(err)
		}
		_, g, _, _ := want.At(0, 0).RGBA()
		wantG := uint8(g >> 8)
		if d := int(got.Pix[1]) - int(wantG); d < -2 || d > 2 {
			t.Fatalf("level %d: KTX2 roughness %d, PNG %d", lvl.Level, got.Pix[1], wantG)
		}
		if lvl.Level > 0 && wantG <= 100 {
			t.Fatalf("level %d roughness %d not raised", lvl.Level, wantG)
		}
	}

	for _, args := range [][]string{
		{"-o", filepath.Join(dir, "x.png")},
		{"-o", ktx2Path, "-channel", "x"},
		{"-o", ktx2Path, "-strength", "-1"},
		{"-o", ktx2Path, "-roughness-from-normal", normalPath, "-normal-map"},
		{"-o", ktx2Path, "-max-levels", "2"},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := Run(append([]string{"texmip", "-in", ormPath}, args...), strings.NewReader(""), &stdout, &stderr); code == ExitOK {
			t.Fatalf("%v: exit 0", args)
		}
	}
}

func TestTexMipBlockFormatsAndRoles(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	tmipWriteTestPNG(t, inPath, 16, 16)
	run := func(args ...string) (tmipResult, int, string) {
		var stdout, stderr bytes.Buffer
		code := Run(append([]string{"texmip", "-in", inPath, "-json"}, args...), strings.NewReader(""), &stdout, &stderr)
		var doc tmipResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal %v: %v\n%s", args, err, stdout.String())
		}
		return doc, code, stdout.String()
	}

	dds, ktx := filepath.Join(dir, "n.dds"), filepath.Join(dir, "n.ktx2")
	doc, code, out := run("-role", "normal", "-dds", dds, "-o", ktx)
	if code != ExitOK || doc.Format != "bc5" || !doc.NormalMap || doc.SRGB || doc.DDS != dds || doc.KTX2 != ktx || doc.LevelCount != 5 {
		t.Fatalf("normal role: code %d %s", code, out)
	}
	for _, l := range doc.Levels {
		if l.PSNR == nil || l.PSNR.R == nil || l.PSNR.G == nil || l.PSNR.B != nil || l.PSNR.A != nil {
			t.Fatalf("level %d PSNR %+v, want red and green", l.Level, l.PSNR)
		}
	}
	if doc.MinPSNR <= 0 || doc.MinPSNR != min(*doc.Levels[0].PSNR.R, *doc.Levels[0].PSNR.G) {
		t.Fatalf("minPSNR %v", doc.MinPSNR)
	}
	data, err := os.ReadFile(ktx)
	if err != nil {
		t.Fatal(err)
	}
	if h, _, err := ktx2.DecodeHeader(data); err != nil || h.VkFormat != 141 || h.LevelCount != 5 {
		t.Fatalf("bc5 KTX2 header %+v %v", h, err)
	}

	doc, code, out = run("-role", "color", "-target", "mobile", "-o", ktx, "-max-levels", "2")
	if code != ExitOK || doc.Format != "astc4x4" || !doc.SRGB || doc.LevelCount != 2 {
		t.Fatalf("mobile color role: code %d %s", code, out)
	}
	if doc, code, out := run("-format", "astc4", "-srgb", "-o", ktx, "-max-levels", "2"); code != ExitOK || doc.Format != "astc4x4" {
		t.Fatalf("-format astc4: code %d %s", code, out)
	}
	data, _ = os.ReadFile(ktx)
	if h, _, err := ktx2.DecodeHeader(data); err != nil || h.VkFormat != 158 || h.LevelCount != 2 {
		t.Fatalf("astc KTX2 header %+v %v", h, err)
	}

	// A linear-only format turns the default -srgb off; DDS refuses formats it cannot hold.
	if doc, code, out = run("-format", "bc4", "-dds", dds); code != ExitOK || doc.SRGB || doc.Format != "bc4" {
		t.Fatalf("bc4: code %d %s", code, out)
	}
	for _, args := range [][]string{
		{"-format", "etc2", "-dds", dds},
		{"-dds", dds},
		{"-format", "bc5", "-srgb", "-o", ktx},
		{"-format", "bc9", "-o", ktx},
		{"-role", "albedo", "-o", ktx},
		{"-target", "mobile", "-o", ktx},
		{"-format", "bc7", "-out-dir", dir},
	} {
		if _, code, out := run(args...); code == ExitOK {
			t.Errorf("%v succeeded: %s", args, out)
		}
	}
}

// TestTexMipManifest covers -manifest, the JSON report kiln mipchain wrote as mipchain.json: it holds what -json prints of the chain, in a directory it creates, and leaves the default output alone.
func TestTexMipManifest(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	tmipWriteTestPNG(t, inPath, 8, 4)
	outDir := filepath.Join(dir, "mips")
	manifest := filepath.Join(dir, "meta", "mipchain.json")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texmip", "-in", inPath, "-out-dir", outDir, "-wrap=false", "-manifest", manifest, "-json"}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmip -manifest: exit %d, stderr=%s", code, stderr.String())
	}
	var doc tmipResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout: %v\n%s", err, stdout.String())
	}
	if doc.Manifest != manifest {
		t.Fatalf("report names manifest %q, want %q", doc.Manifest, manifest)
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var written struct {
		OutDir     string `json:"outDir"`
		LevelCount int    `json:"levelCount"`
		Levels     []struct {
			Width, Height int
			Filename      string
		} `json:"levels"`
	}
	if err := json.Unmarshal(data, &written); err != nil {
		t.Fatalf("unmarshal manifest: %v\n%s", err, data)
	}
	if written.OutDir != outDir || written.LevelCount != 4 || len(written.Levels) != 4 || written.Levels[3].Width != 1 || written.Levels[3].Filename != "mip_3.png" {
		t.Fatalf("unexpected manifest: %s", data)
	}
	for _, l := range written.Levels {
		if _, err := os.Stat(filepath.Join(outDir, l.Filename)); err != nil {
			t.Fatalf("manifest names %s, which was not written: %v", l.Filename, err)
		}
	}
	if !strings.Contains(stdout.String(), `"manifest"`) {
		t.Fatalf("expected the manifest path in -json output")
	}

	stdout.Reset()
	if code := Run([]string{"texmip", "-in", inPath, "-out-dir", outDir}, strings.NewReader(""), &stdout, &stderr); code != ExitOK || strings.Contains(stdout.String(), "manifest") {
		t.Fatalf("plain texmip: exit %d, stdout %q mentions a manifest", code, stdout.String())
	}
}
