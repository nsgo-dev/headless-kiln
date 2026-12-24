package clitests11

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
)

// writeTexArrayLayers writes n distinct w x h RGBA layers named layer<i>.png into dir and returns their paths.
func writeTexArrayLayers(t *testing.T, dir string, n, w, h int) []string {
	t.Helper()
	var paths []string
	for i := range n {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for j := range img.Pix {
			img.Pix[j] = uint8(j*13 + i*71 + 3)
		}
		p := filepath.Join(dir, fmt.Sprintf("layer%d.png", i))
		if err := mediaexr.WritePNG(p, img); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	return paths
}

func runTexArray(t *testing.T, args ...string) (clitintmask.TexarrayResult, int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"texarray", "-json"}, args...), nil, &stdout, &stderr)
	var doc clitintmask.TexarrayResult
	if code == clicore.ExitOK {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
		}
	}
	return doc, code, stderr.String() + stdout.String()
}

func TestTexArrayRoundTripsLayersInOrder(t *testing.T) {
	dir := t.TempDir()
	layers := writeTexArrayLayers(t, dir, 6, 8, 4)
	for _, c := range []struct {
		layout     string
		cols, rows int
	}{{"columns", 6, 1}, {"rows", 1, 6}, {"grid", 3, 2}} {
		out := filepath.Join(dir, "out", c.layout+".png")
		doc, code, msg := runTexArray(t, "-in", filepath.Join(dir, "layer*.png"), "-o", out, "-layout", c.layout)
		if code != clicore.ExitOK {
			t.Fatalf("%s: exit %d: %s", c.layout, code, msg)
		}
		if doc.Columns != c.cols || doc.Rows != c.rows || doc.Width != 8*c.cols || doc.Height != 4*c.rows || doc.Channels != "rgba8" || doc.Role != "color" {
			t.Fatalf("%s: unexpected report %+v", c.layout, doc)
		}
		sheet := clitest4.DecodeExportPNG(t, out)
		for i, p := range layers {
			if doc.Layers[i].File != p || doc.Layers[i].Column != i%c.cols || doc.Layers[i].Row != i/c.cols {
				t.Fatalf("%s: layer %d reported as %+v", c.layout, i, doc.Layers[i])
			}
			want := clitest4.DecodeExportPNG(t, p)
			got, err := mediatexdelight.TexArrayLayer(sheet, c.cols, c.rows, i)
			if err != nil {
				t.Fatal(err)
			}
			for y := range 4 {
				for x := range 8 {
					if !clitest3.SameRGBA(got.At(got.Bounds().Min.X+x, got.Bounds().Min.Y+y), want.At(x, y)) {
						t.Fatalf("%s: slice %d pixel (%d,%d) differs from %s", c.layout, i, x, y, p)
					}
				}
			}
		}
	}
	// Explicit order wins over name order.
	out := filepath.Join(dir, "rev.png")
	doc, code, msg := runTexArray(t, "-in", layers[2], layers[0], layers[1], "-o", out)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if doc.Layers[0].File != layers[2] || doc.Layers[1].File != layers[0] || doc.Layers[2].File != layers[1] {
		t.Fatalf("layer order not kept: %+v", doc.Layers)
	}
}

func TestTexArrayRejectsMismatchedLayers(t *testing.T) {
	dir := t.TempDir()
	layers := writeTexArrayLayers(t, dir, 2, 8, 4)
	odd := filepath.Join(dir, "odd.png")
	if err := mediaexr.WritePNG(odd, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	gray := filepath.Join(dir, "gray.png")
	if err := mediaexr.WritePNG(gray, image.NewGray(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.png")
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"-in", layers[0], odd, "-o", out}, clicore.ExitFailed, "same size"},
		{[]string{"-in", layers[0], gray, "-o", out}, clicore.ExitFailed, "same channels"},
		{[]string{"-in", layers[0], layers[1], "-o", filepath.Join(dir, "out.ktx2"), "-engine", "nsgo"}, clicore.ExitUsage, "imported as it is"},
		{[]string{"-in", layers[0], layers[1], "-o", filepath.Join(dir, "out.ktx2"), "-layout", "grid"}, clicore.ExitUsage, "no layout"},
		{[]string{"-in", layers[0], "-in", layers[1], gray, "-o", out}, clicore.ExitUsage, "ambiguous"},
		{[]string{"-in", layers[0], "-o", out, "-srgb", "-linear"}, clicore.ExitUsage, "exclude"},
	} {
		_, code, msg := runTexArray(t, c.args...)
		if code != c.code || !strings.Contains(msg, c.want) {
			t.Errorf("%v: exit %d, %q; want exit %d mentioning %q", c.args, code, msg, c.code, c.want)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a rejected run wrote the sheet")
	}
}

// pngWithChunk inserts an ancillary chunk after the IHDR of a PNG.
func pngWithChunk(t *testing.T, path, typ string, body []byte) {
	t.Helper()
	data := clitest3.ReadFile(t, path)
	const ihdrEnd = 8 + 8 + 13 + 4
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
	chunk = append(append(chunk, typ...), body...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	out := append(append(slices.Clone(data[:ihdrEnd]), chunk...), data[ihdrEnd:]...)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTexArrayColorSpaceTags(t *testing.T) {
	dir := t.TempDir()
	layers := writeTexArrayLayers(t, dir, 2, 4, 4)
	pngWithChunk(t, layers[0], "gAMA", []byte{0, 1, 0x86, 0xa0}) // 100000: linear
	tag, err := clitintmask.PngColorTag(layers[0])
	if err != nil || tag != "linear" {
		t.Fatalf("gAMA 1.0 read as %q, %v", tag, err)
	}
	out := filepath.Join(dir, "out.png")
	doc, code, msg := runTexArray(t, "-in", layers[0], layers[1], "-o", out)
	if code != clicore.ExitOK || doc.Role != "data" || doc.SRGB {
		t.Fatalf("a linear-tagged layer set: exit %d role %q: %s", code, doc.Role, msg)
	}
	pngWithChunk(t, layers[1], "sRGB", []byte{0})
	if _, code, msg := runTexArray(t, "-in", layers[0], layers[1], "-o", out); code != clicore.ExitFailed || !strings.Contains(msg, "one color space") {
		t.Fatalf("mixed sRGB and linear layers: exit %d: %s", code, msg)
	}
}

func TestTexArrayEngineSettings(t *testing.T) {
	dir := t.TempDir()
	layers := writeTexArrayLayers(t, dir, 8, 4, 4)
	out := filepath.Join(dir, "terrain_albedo.png")
	doc, code, msg := runTexArray(t, "-in", filepath.Join(dir, "layer*.png"), "-o", out, "-layout", "grid", "-engine", "unity,godot,unreal,nsgo")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if doc.Columns != 4 || doc.Rows != 2 {
		t.Fatalf("grid of 8 is %dx%d", doc.Columns, doc.Rows)
	}

	meta := yamlishKeys(t, out+".meta")
	for k, v := range map[string]string{"textureShape": "4", "flipbookColumns": "4", "flipbookRows": "2", "sRGBTexture": "1", "enableMipMap": "1", "textureType": "0"} {
		if meta[k] != v {
			t.Errorf("unity .meta %s = %q, want %q", k, meta[k], v)
		}
	}

	godot := string(clitest3.ReadFile(t, out+".import"))
	wantGodot := "[remap]\n\nimporter=\"2d_array_texture\"\ntype=\"CompressedTexture2DArray\"\n\n[params]\n\ncompress/mode=2\ncompress/high_quality=true\ncompress/channel_pack=0\nmipmaps/generate=true\nslices/horizontal=4\nslices/vertical=2\n"
	if godot != wantGodot {
		t.Errorf("godot .import:\n%s\nwant:\n%s", godot, wantGodot)
	}

	script := string(clitest3.ReadFile(t, filepath.Join(dir, "terrain_albedo_texarray.py")))
	var names []string
	for i := range layers {
		names = append(names, fmt.Sprintf("    \"layer%d\",", i))
	}
	for _, want := range []string{"ARRAY = \"terrain_albedo\"", "LAYERS = [\n" + strings.Join(names, "\n") + "\n]", "unreal.Texture2DArrayFactory()", "\"source_textures\"", "TextureCompressionSettings.TC_BC7", "\"srgb\": True"} {
		if !strings.Contains(script, want) {
			t.Errorf("unreal script lacks %q:\n%s", want, script)
		}
	}

	f, err := importsettings.Parse(clitest3.ReadFile(t, out+importsettings.Suffix))
	if err != nil {
		t.Fatal(err)
	}
	if f.Image == nil || f.Image.SRGB == nil || !*f.Image.SRGB || f.Image.Mipmaps == nil || !*f.Image.Mipmaps {
		t.Fatalf("nsgo sidecar image settings: %+v", f.Image)
	}
	if a := f.Image.Array; a == nil || a.Columns != 4 || a.Rows != 2 {
		t.Fatalf("nsgo sidecar array: %+v", a)
	}
	// NSGo Game's import settings cut the sheet the sidecar names into the layers in order.
	sheet := clitest3.ReadTestNRGBA(t, out)
	cells, err := f.Image.Array.Layers(sheet)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range cells {
		want := clitest3.ReadTestNRGBA(t, layers[i])
		if !sameNRGBA(c, want) {
			t.Errorf("nsgo array layer %d is not %s", i, layers[i])
		}
	}

	// A normal array without mips.
	nout := filepath.Join(dir, "normal.png")
	if _, code, msg := runTexArray(t, "-in", layers[0], layers[1], "-o", nout, "-normal", "-mips=false", "-engine", "unity,godot"); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, msg)
	}
	nmeta := yamlishKeys(t, nout+".meta")
	if nmeta["textureType"] != "1" || nmeta["sRGBTexture"] != "0" || nmeta["enableMipMap"] != "0" || nmeta["flipbookColumns"] != "2" || nmeta["flipbookRows"] != "1" {
		t.Errorf("unity normal array .meta: %v", nmeta)
	}
	ng := string(clitest3.ReadFile(t, nout+".import"))
	if !strings.Contains(ng, "compress/channel_pack=2\n") || !strings.Contains(ng, "mipmaps/generate=false\n") {
		t.Errorf("godot normal array .import:\n%s", ng)
	}
}

// yamlishKeys reads the first value of each "key: value" line of a Unity .meta.
func yamlishKeys(t *testing.T, path string) map[string]string {
	t.Helper()
	out := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(clitest3.ReadFile(t, path)))
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), ":")
		if !ok {
			continue
		}
		if _, seen := out[k]; !seen {
			out[k] = strings.TrimSpace(v)
		}
	}
	return out
}

func TestTexArrayDeterministic(t *testing.T) {
	var sums [2][]string
	for run := range 2 {
		dir := t.TempDir()
		writeTexArrayLayers(t, dir, 3, 4, 4)
		out := filepath.Join(dir, "a.png")
		if _, code, msg := runTexArray(t, "-in", filepath.Join(dir, "layer*.png"), "-o", out, "-engine", "unity,godot,unreal,nsgo"); code != clicore.ExitOK {
			t.Fatalf("exit %d: %s", code, msg)
		}
		for _, suffix := range []string{"a.png", "a.png.meta", "a.png.import", "a_texarray.py", "a.png" + importsettings.Suffix} {
			data := string(clitest3.ReadFile(t, filepath.Join(dir, suffix)))
			sums[run] = append(sums[run], strings.ReplaceAll(data, dir, "DIR"))
		}
	}
	for i := range sums[0] {
		if sums[0][i] != sums[1][i] {
			t.Errorf("output %d differs between runs", i)
		}
	}
}

func TestTexsettingsShapeArray(t *testing.T) {
	dir := t.TempDir()
	writeTexArrayLayers(t, dir, 4, 4, 4)
	sheet := filepath.Join(dir, "sheet.png")
	if _, code, msg := runTexArray(t, "-in", filepath.Join(dir, "layer*.png"), "-o", sheet, "-layout", "grid"); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, msg)
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"texsettings", "-engine", "godot", "-shape", "array:2x2", "-role", "data", "-json", sheet}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	g := string(clitest3.ReadFile(t, sheet+".import"))
	for _, want := range []string{"importer=\"2d_array_texture\"", "compress/channel_pack=1\n", "slices/horizontal=2\n", "slices/vertical=2\n"} {
		if !strings.Contains(g, want) {
			t.Errorf("godot .import lacks %q:\n%s", want, g)
		}
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"texsettings", "-engine", "unity", "-shape", "array:3x1", sheet}, nil, &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stderr.String()+stdout.String(), "does not divide") {
		t.Errorf("a 3x1 grid on an 8x8 sheet: exit %d: %s", code, stderr.String())
	}
	for _, bad := range []string{"array:0x2", "array:2", "cube", "array:2x2x2"} {
		if _, err := clitintmask.ParseTexShape(bad); err == nil {
			t.Errorf("-shape %q accepted", bad)
		}
	}
	if a, err := clitintmask.ParseTexShape("array:4x2"); err != nil || a.Columns != 4 || a.Rows != 2 {
		t.Errorf("array:4x2 = %+v, %v", a, err)
	}
}

func sameNRGBA(a, b image.Image) bool {
	if a.Bounds().Size() != b.Bounds().Size() {
		return false
	}
	ab, bb := a.Bounds(), b.Bounds()
	for y := range ab.Dy() {
		for x := range ab.Dx() {
			if color.NRGBAModel.Convert(a.At(ab.Min.X+x, ab.Min.Y+y)) != color.NRGBAModel.Convert(b.At(bb.Min.X+x, bb.Min.Y+y)) {
				return false
			}
		}
	}
	return true
}

func TestTexArrayWritesKTX2Array(t *testing.T) {
	dir := t.TempDir()
	layers := writeTexArrayLayers(t, dir, 3, 8, 4)
	out := filepath.Join(dir, "out.ktx2")
	doc, code, msg := runTexArray(t, "-in", filepath.Join(dir, "layer*.png"), "-o", out)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if doc.Layout != clitintmask.TexArrayLayoutKTX2 || doc.Columns != 3 || doc.Rows != 1 || doc.Width != 8 || doc.Height != 4 || !doc.SRGB {
		t.Fatalf("report %+v", doc)
	}
	tex, err := ktx2.Decode(clitest3.ReadFile(t, out))
	if err != nil {
		t.Fatal(err)
	}
	if tex.Layers != 3 || len(tex.Levels) != 4 || tex.Header.VkFormat != ktx2.VkFormatR8G8B8A8SRGB {
		t.Fatalf("KTX2 layers %d, levels %d, vkFormat %d", tex.Layers, len(tex.Levels), tex.Header.VkFormat)
	}
	for i, p := range layers {
		got, err := tex.DecodeLayerRGBA(0, i)
		if err != nil {
			t.Fatal(err)
		}
		want := clitest3.ReadTestNRGBA(t, p)
		if !sameNRGBA(got, want) {
			t.Errorf("KTX2 layer %d is not %s", i, p)
		}
	}
}
