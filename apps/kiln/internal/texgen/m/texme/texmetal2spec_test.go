package texme

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexMetal2SpecCLIOperations(t *testing.T) {
	dir := t.TempDir()
	const w, h = 16, 16

	// BaseColor: left half bright red (dielectric), right half gold (metal).
	base := image.NewNRGBA(image.Rect(0, 0, w, h))
	orm := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/2 {
				base.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 200})
				orm.SetNRGBA(x, y, color.NRGBA{R: 255, G: 64, B: 0, A: 255}) // roughness~0.25, metal=0
			} else {
				base.SetNRGBA(x, y, color.NRGBA{R: 255, G: 215, B: 64, A: 255})
				orm.SetNRGBA(x, y, color.NRGBA{R: 128, G: 64, B: 255, A: 255}) // roughness~0.25, metal=1
			}
		}
	}

	basePath := filepath.Join(dir, "basecolor.png")
	ormPath := filepath.Join(dir, "orm.png")
	clikittest.WriteNRGBA(t, basePath, base)
	clikittest.WriteNRGBA(t, ormPath, orm)

	// 1. ORM + -pack-gloss-alpha + -prefix + -json
	outDir1 := filepath.Join(dir, "out_orm")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texmetal2spec",
		"-basecolor", basePath,
		"-orm", ormPath,
		"-out-dir", outDir1,
		"-prefix", "prop",
		"-pack-gloss-alpha",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmetal2spec ORM exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tm2sResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texmetal2spec" || doc.Width != w || doc.Height != h ||
		doc.Prefix != "prop" || !doc.UsedORM || !doc.PackGlossInAlpha || len(doc.Files) != 3 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.MeanGlossiness-0.75) > 0.01 {
		t.Fatalf("MeanGlossiness got %v, want ~0.75", doc.MeanGlossiness)
	}
	if doc.MeanSpecLuma <= 0 {
		t.Fatalf("expected positive MeanSpecLuma, got %v", doc.MeanSpecLuma)
	}

	diffImg := clikittest.ReadNRGBA(t, doc.Files[0])
	specImg := clikittest.ReadNRGBA(t, doc.Files[1])
	glossImg := clikittest.ReadNRGBA(t, doc.Files[2])

	// Dielectric side: red diffuse preserving alpha=200, neutral specular with packed glossiness alpha.
	dpLeft := diffImg.NRGBAAt(2, 2)
	if dpLeft.R < 245 || dpLeft.G != 0 || dpLeft.B != 0 || dpLeft.A != 200 {
		t.Fatalf("dielectric diffuse got %+v", dpLeft)
	}
	spLeft := specImg.NRGBAAt(2, 2)
	gpLeft := glossImg.NRGBAAt(2, 2)
	if spLeft.R != spLeft.G || spLeft.G != spLeft.B || spLeft.A != gpLeft.R || gpLeft.A != 255 {
		t.Fatalf("dielectric specular/gloss mismatch: spec=%+v gloss=%+v", spLeft, gpLeft)
	}

	// Metal side: black diffuse, gold specular.
	dpRight := diffImg.NRGBAAt(12, 2)
	if dpRight != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("metal diffuse got %+v, want black", dpRight)
	}
	spRight := specImg.NRGBAAt(12, 2)
	if spRight.R < 253 || spRight.G < 213 || spRight.B < 62 {
		t.Fatalf("metal specular got %+v, want gold", spRight)
	}

	// 2. Separate scalar defaults and plain text output
	outDir2 := filepath.Join(dir, "out_plain")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texmetal2spec",
		"-basecolor", basePath,
		"-out-dir", outDir2,
		"-default-metallic", "0",
		"-default-roughness", "0.25",
		"-f0", "0.04",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmetal2spec plain exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outDir2) || !strings.Contains(plain, "orm=false") || !strings.Contains(plain, "files=3") {
		t.Fatalf("unexpected plain output: %q", plain)
	}
}

func TestTexMetal2SpecCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.png")
	outDir := filepath.Join(dir, "out")
	clikittest.WriteNRGBA(t, basePath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texmetal2spec"},
		{"texmetal2spec", "-basecolor", basePath},
		{"texmetal2spec", "-out-dir", outDir},
		{"texmetal2spec", "extra.png", "-basecolor", basePath, "-out-dir", outDir},
		{"texmetal2spec", "-basecolor", basePath, "-out-dir", outDir, "-f0", "-0.1"},
		{"texmetal2spec", "-basecolor", basePath, "-out-dir", outDir, "-f0", "1.5"},
		{"texmetal2spec", "-basecolor", basePath, "-out-dir", outDir, "-default-metallic", "-0.1"},
		{"texmetal2spec", "-basecolor", basePath, "-out-dir", outDir, "-default-metallic", "1.1"},
		{"texmetal2spec", "-basecolor", basePath, "-out-dir", outDir, "-default-roughness", "-0.1"},
		{"texmetal2spec", "-basecolor", basePath, "-out-dir", outDir, "-default-roughness", "2.0"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed with JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texmetal2spec",
		"-basecolor", filepath.Join(dir, "missing.png"),
		"-out-dir", outDir,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Error == "" {
		t.Fatalf("expected failed json envelope, got %+v", errDoc)
	}
}
