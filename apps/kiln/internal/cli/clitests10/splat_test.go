package clitests10

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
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
	if err := mediaexr.WritePNG(path, img); err != nil {
		t.Fatalf("write test heightmap: %v", err)
	}
}

func TestSplatGenerateFromHeightmapCLI(t *testing.T) {
	tmp := t.TempDir()
	hmPath := filepath.Join(tmp, "height.png")
	outDir := filepath.Join(tmp, "out")
	writeTestHeightmapPNG(t, hmPath, 32, 32)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"splat",
		"-heightmap", hmPath,
		"-biome", "alpine",
		"-noise", "0.2",
		"-contrast", "0.18",
		"-out-dir", outDir,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s, stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clitexpack.SplatResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Mode != "splatmap" || doc.Biome != "alpine" {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if len(doc.Layers) != 4 {
		t.Fatalf("expected 4 layers, got %d", len(doc.Layers))
	}

	splatImg, err := clitexpack.DecodeTextureImage(filepath.Join(outDir, "splatmap.png"))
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
	var man clitexpack.SplatManifest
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
	code := cliassetgraph.Run([]string{"splat", "-heightmap", hmPath, "-biome", "forest", "-out-dir", genDir}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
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
		if err := mediaexr.WritePNG(p, im); err != nil {
			t.Fatal(err)
		}
	}
	makeSolidPNG(filepath.Join(layerDir, "albedo.png"), color.NRGBA{R: 40, G: 160, B: 50, A: 255})
	makeSolidPNG(filepath.Join(layerDir, "height.png"), color.NRGBA{R: 200, G: 200, B: 200, A: 255})
	makeSolidPNG(filepath.Join(layerDir, "orm.png"), color.NRGBA{R: 230, G: 180, B: 0, A: 255})

	// Step 2: bake composite PBR maps using splatmap + custom layer 0 + procedural layers 1..3.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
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
	if code != clicore.ExitOK {
		t.Fatalf("bake exit %d, stderr=%s, stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clitexpack.SplatResult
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

	for _, biome := range mediasprite.SplatBiomes() {
		outDir := filepath.Join(tmp, biome)
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{
			"splat",
			"-heightmap", hmPath,
			"-biome", biome,
			"-bake",
			"-layer-size", "32",
			"-out-dir", outDir,
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("biome %s exit %d: %s", biome, code, stderr.String())
		}
		var doc clitexpack.SplatResult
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
		{"splat", "-heightmap", filepath.Join(tmp, "missing.png"), "-biome", "jungle", "-out-dir", tmp},
		{"splat", "-heightmap", filepath.Join(tmp, "missing.png"), "-contrast", "0", "-out-dir", tmp},
		{"splat", "-heightmap", filepath.Join(tmp, "missing.png"), "-noise", "2.0", "-out-dir", tmp},
	}
	for i, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Fatalf("case %d (%v): got exit %d, want ExitUsage (%d)", i, args, code, clicore.ExitUsage)
		}
	}
}

func TestSplatEightLayersUseTwoMaps(t *testing.T) {
	dir := t.TempDir()
	hm := filepath.Join(dir, "h.png")
	writeTestHeightmapPNG(t, hm, 32, 32)
	out := filepath.Join(dir, "gen")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"splat", "-heightmap", hm, "-rules", ",,,,e=0-0.3:0-1,f=0.3-0.6:0-1,g=0.6-1:0-0.5,h=0-1:0.5-1", "-out-dir", out, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("splat exited %d: %s", code, stderr.String())
	}
	var doc clitexpack.SplatResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Layers) != 8 || doc.Layers[4].Map != 1 || doc.Layers[4].Channel != "R" || doc.Layers[7].Name != "h" {
		t.Fatalf("unexpected layers: %+v", doc.Layers)
	}
	m0 := clitest4.DecodeExportPNG(t, filepath.Join(out, "splatmap.png")).(*image.NRGBA)
	m1 := clitest4.DecodeExportPNG(t, filepath.Join(out, "splatmap1.png")).(*image.NRGBA)
	for i := 0; i < len(m0.Pix); i += 4 {
		s := 0
		for c := range 4 {
			s += int(m0.Pix[i+c]) + int(m1.Pix[i+c])
		}
		if s != 255 {
			t.Fatalf("texel %d sums to %d across both maps", i/4, s)
		}
	}

	// Baking 8 layers needs both maps and an albedo for layers 5-8.
	albedo := filepath.Join(dir, "a.png")
	writeTestHeightmapPNG(t, albedo, 16, 16)
	layers := ",,,," + albedo + "," + albedo + "," + albedo + "," + albedo
	maps := filepath.Join(out, "splatmap.png") + "," + filepath.Join(out, "splatmap1.png")
	stdout.Reset()
	if code := cliassetgraph.Run([]string{"splat", "-splatmap", maps, "-layers", layers, "-layer-size", "16", "-out-dir", filepath.Join(dir, "bake"), "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("8-layer bake exited %d: %s", code, stderr.String())
	}
	if code := cliassetgraph.Run([]string{"splat", "-splatmap", filepath.Join(out, "splatmap.png"), "-layers", layers, "-out-dir", filepath.Join(dir, "bad")}, nil, &stdout, &stderr); code == clicore.ExitOK {
		t.Fatalf("8 layers with one splatmap should fail")
	}

	// Four layers keep the single-map output and manifest.
	four := filepath.Join(dir, "four")
	if code := cliassetgraph.Run([]string{"splat", "-heightmap", hm, "-out-dir", four}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("4-layer splat exited %d", code)
	}
	if _, err := os.Stat(filepath.Join(four, "splatmap1.png")); !os.IsNotExist(err) {
		t.Fatalf("4 layers should not write splatmap1.png")
	}
	if m := string(clitest3.ReadFile(t, filepath.Join(four, "splat.json"))); strings.Contains(m, "splatmap1") || strings.Contains(m, `"map"`) {
		t.Fatalf("4-layer manifest gained 8-layer keys:\n%s", m)
	}
}

// TestSplatSingleFileWrapAndTundra covers what kiln texsplat and texsplatmap did before they were merged into splat: -o for the splatmap alone, -wrap for a tiling heightmap, the tundra biome and a JPEG heightmap.
func TestSplatSingleFileWrapAndTundra(t *testing.T) {
	tmp := t.TempDir()
	hmPath := filepath.Join(tmp, "height.png")
	writeTestHeightmapPNG(t, hmPath, 24, 24)
	run := func(args ...string) clitexpack.SplatResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"splat", "-json"}, args...), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("splat %v: exit %d: %s", args, code, stderr.String())
		}
		var doc clitexpack.SplatResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v", err)
		}
		return doc
	}

	// -o writes the splatmap alone, the same one -out-dir writes, and no splat.json.
	single := filepath.Join(tmp, "single", "splat.png")
	doc := run("-heightmap", hmPath, "-biome", "tundra", "-o", single)
	if doc.Splatmap != single || doc.ManifestFile != "" || doc.OutDir != "" || doc.Mode != "splatmap" || doc.Biome != "tundra" {
		t.Fatalf("unexpected -o result: %+v", doc)
	}
	if names := []string{doc.Layers[0].Name, doc.Layers[3].Name}; names[0] != "lichen_grass" || names[1] != "snow" {
		t.Fatalf("tundra layers = %v", names)
	}
	if _, err := os.Stat(filepath.Join(tmp, "single", "splat.json")); !os.IsNotExist(err) {
		t.Fatalf("-o wrote splat.json: %v", err)
	}
	dirDoc := run("-heightmap", hmPath, "-biome", "tundra", "-out-dir", filepath.Join(tmp, "dir"))
	a, err := os.ReadFile(single)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(dirDoc.Splatmap)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("-o and -out-dir wrote different splatmaps")
	}

	// Tundra snow reaches lower than alpine snow.
	alpine := run("-heightmap", hmPath, "-o", filepath.Join(tmp, "alpine.png"))
	if doc.Layers[3].CoveragePct <= alpine.Layers[3].CoveragePct {
		t.Fatalf("tundra snow %.2f%% <= alpine snow %.2f%%", doc.Layers[3].CoveragePct, alpine.Layers[3].CoveragePct)
	}

	// -wrap samples slopes across the borders, which changes the splatmap's edge columns only.
	wrapped := filepath.Join(tmp, "wrap.png")
	if doc := run("-heightmap", hmPath, "-wrap", "-o", wrapped); !doc.Wrap {
		t.Fatalf("unexpected -wrap result: %+v", doc)
	}
	clamped := splatReadNRGBA(t, filepath.Join(tmp, "alpine.png"))
	wrapImg := splatReadNRGBA(t, wrapped)
	edgeDiff := false
	for y := 2; y < 22; y++ {
		if wrapImg.NRGBAAt(0, y) != clamped.NRGBAAt(0, y) {
			edgeDiff = true
		}
		for x := 2; x < 22; x++ {
			if wrapImg.NRGBAAt(x, y) != clamped.NRGBAAt(x, y) {
				t.Fatalf("-wrap changed interior pixel (%d, %d)", x, y)
			}
		}
	}
	if !edgeDiff {
		t.Fatal("-wrap left the edge column unchanged")
	}

	// A JPEG heightmap reads like a PNG one.
	jpgPath := filepath.Join(tmp, "height.jpg")
	if err := mediaexr.WriteFileAtomic(jpgPath, func(w io.Writer) error {
		return jpeg.Encode(w, splatReadNRGBA(t, hmPath), &jpeg.Options{Quality: 95})
	}); err != nil {
		t.Fatal(err)
	}
	if doc := run("-heightmap", jpgPath, "-o", filepath.Join(tmp, "fromjpg.png")); doc.Width != 24 || doc.Height != 24 {
		t.Fatalf("unexpected JPEG heightmap result: %+v", doc)
	}

	for i, args := range [][]string{
		{"splat", "-heightmap", hmPath, "-o", single, "-out-dir", tmp},
		{"splat", "-heightmap", hmPath, "-o", single, "-bake"},
		{"splat", "-splatmap", single, "-o", filepath.Join(tmp, "x.png")},
		{"splat", "-splatmap", single, "-wrap", "-out-dir", tmp},
		{"splat", "-heightmap", hmPath, "-o", single, "-rules", "0-1:0-1,0-1:0-1,0-1:0-1,0-1:0-1,0-1:0-1"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("case %d (%v): exit %d, want ExitUsage; stderr %s", i, args, code, stderr.String())
		}
	}
}

func splatReadNRGBA(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}
