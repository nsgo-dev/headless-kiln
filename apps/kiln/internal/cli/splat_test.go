package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

func writeTestHeightmapPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewGray16(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ny := float64(y) / float64(h-1)
		for x := 0; x < w; x++ {
			nx := float64(x) / float64(w-1)
			dx := nx - 0.65
			dy := ny - 0.35
			elev := math.Exp(-(dx*dx+dy*dy)*8.0)*0.85 + 0.12*nx
			if elev > 1 {
				elev = 1
			}
			img.SetGray16(x, y, color.Gray16{Y: uint16(math.Round(elev * 65535.0))})
		}
	}
	if err := media.WritePNG(path, img); err != nil {
		t.Fatalf("write test heightmap: %v", err)
	}
}

func TestSplatGenerateFromHeightmapCLI(t *testing.T) {
	tmp := t.TempDir()
	hmPath := filepath.Join(tmp, "height.png")
	outDir := filepath.Join(tmp, "out")
	writeTestHeightmapPNG(t, hmPath, 32, 32)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"splat",
		"-heightmap", hmPath,
		"-biome", "alpine",
		"-noise", "0.2",
		"-contrast", "0.18",
		"-out-dir", outDir,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr=%s, stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc splatResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Mode != "splatmap" || doc.Biome != "alpine" {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if len(doc.Layers) != 4 {
		t.Fatalf("expected 4 layers, got %d", len(doc.Layers))
	}

	splatImg, err := decodeTextureImage(filepath.Join(outDir, "splatmap.png"))
	if err != nil {
		t.Fatalf("read splatmap.png: %v", err)
	}
	nrgba, ok := splatImg.(*image.NRGBA)
	if !ok {
		t.Fatalf("expected NRGBA splatmap, got %T", splatImg)
	}
	for y := 0; y < nrgba.Bounds().Dy(); y++ {
		for x := 0; x < nrgba.Bounds().Dx(); x++ {
			c := nrgba.NRGBAAt(x, y)
			if sum := int(c.R) + int(c.G) + int(c.B) + int(c.A); sum != 255 {
				t.Fatalf("splatmap pixel (%d,%d): R+G+B+A=%d, want 255", x, y, sum)
			}
		}
	}

	rawManifest, err := os.ReadFile(filepath.Join(outDir, "splat.json"))
	if err != nil {
		t.Fatalf("read splat.json: %v", err)
	}
	var man splatManifest
	if err := json.Unmarshal(rawManifest, &man); err != nil {
		t.Fatalf("parse splat.json: %v", err)
	}
	if man.Biome != "alpine" || man.Splatmap != "splatmap.png" {
		t.Fatalf("unexpected manifest: %+v", man)
	}
}

func TestSplatBakeFromSplatmapAndCustomLayersCLI(t *testing.T) {
	tmp := t.TempDir()
	hmPath := filepath.Join(tmp, "height.png")
	genDir := filepath.Join(tmp, "gen")
	bakeDir := filepath.Join(tmp, "bake")
	writeTestHeightmapPNG(t, hmPath, 32, 32)

	// Step 1: generate splatmap.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"splat", "-heightmap", hmPath, "-biome", "forest", "-out-dir", genDir}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("generate exit %d: %s", code, stderr.String())
	}

	// Create one custom layer directory (albedo + height + orm).
	layerDir := filepath.Join(tmp, "custom_moss")
	if err := os.MkdirAll(layerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	makeSolidPNG := func(p string, c color.NRGBA) {
		im := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				im.SetNRGBA(x, y, c)
			}
		}
		if err := media.WritePNG(p, im); err != nil {
			t.Fatal(err)
		}
	}
	makeSolidPNG(filepath.Join(layerDir, "albedo.png"), color.NRGBA{R: 40, G: 160, B: 50, A: 255})
	makeSolidPNG(filepath.Join(layerDir, "height.png"), color.NRGBA{R: 200, G: 200, B: 200, A: 255})
	makeSolidPNG(filepath.Join(layerDir, "orm.png"), color.NRGBA{R: 230, G: 180, B: 0, A: 255})

	// Step 2: bake composite PBR maps using splatmap + custom layer 0 + procedural layers 1..3.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"splat",
		"-splatmap", filepath.Join(genDir, "splatmap.png"),
		"-heightmap", hmPath,
		"-biome", "forest",
		"-layers", layerDir,
		"-contrast", "0.12",
		"-layer-size", "32",
		"-out-dir", bakeDir,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("bake exit %d, stderr=%s, stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc splatResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Mode != "bake" || doc.PixelStats == nil {
		t.Fatalf("unexpected bake result: %+v", doc)
	}
	for _, fname := range []string{"albedo.png", "normal.png", "orm.png", "splat.json"} {
		if _, err := os.Stat(filepath.Join(bakeDir, fname)); err != nil {
			t.Fatalf("expected output %s: %v", fname, err)
		}
	}
}

func TestSplatGenerateAndBakeCombinedCLI(t *testing.T) {
	tmp := t.TempDir()
	hmPath := filepath.Join(tmp, "height.png")
	writeTestHeightmapPNG(t, hmPath, 24, 24)

	for _, biome := range media.SplatBiomes() {
		outDir := filepath.Join(tmp, biome)
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"splat",
			"-heightmap", hmPath,
			"-biome", biome,
			"-bake",
			"-layer-size", "32",
			"-out-dir", outDir,
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("biome %s exit %d: %s", biome, code, stderr.String())
		}
		var doc splatResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("biome %s decode json: %v", biome, err)
		}
		if doc.Mode != "generate+bake" || doc.TerrainStats == nil || doc.PixelStats == nil {
			t.Fatalf("biome %s unexpected result: %+v", biome, doc)
		}
		for _, fname := range []string{"splatmap.png", "albedo.png", "normal.png", "orm.png", "splat.json"} {
			if _, err := os.Stat(filepath.Join(outDir, fname)); err != nil {
				t.Fatalf("biome %s missing %s: %v", biome, fname, err)
			}
		}
	}
}

func TestSplatCLIUsageErrors(t *testing.T) {
	tmp := t.TempDir()
	cases := [][]string{
		{"splat"},
		{"splat", "-out-dir", tmp},
		{"splat", "-heightmap", filepath.Join(tmp, "missing.png"), "-biome", "tundra", "-out-dir", tmp},
		{"splat", "-heightmap", filepath.Join(tmp, "missing.png"), "-contrast", "0", "-out-dir", tmp},
		{"splat", "-heightmap", filepath.Join(tmp, "missing.png"), "-noise", "2.0", "-out-dir", tmp},
	}
	for i, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("case %d (%v): got exit %d, want ExitUsage (%d)", i, args, code, ExitUsage)
		}
	}
}
