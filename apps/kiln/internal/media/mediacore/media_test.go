package mediacore

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var clearColor = color.RGBA{0x10, 0x14, 0x1c, 0xff}

// solid returns a w x h image filled with c.
func solid(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(img, img.Rect, c)
	return img
}

// movingSquare returns frame i of a small animation: a red 4x4 square moving right over the clear colour, and a green column that appears from the second frame.
func movingSquare(i int) *image.RGBA {
	img := solid(24, 16, clearColor)
	fill(img, image.Rect(2+3*i, 6, 6+3*i, 10), color.RGBA{0xe0, 0x30, 0x20, 0xff})
	if i > 0 {
		fill(img, image.Rect(20, 0, 22, 16), color.RGBA{0x20, 0xc0, 0x40, 0xff})
	}
	return img
}

// gradient returns a frame with far more than 256 colours.
func gradient(w, h, shift int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{uint8(x*200/(w-1) + shift), uint8(y * 255 / (h - 1)), uint8(2*(x+y) + shift), 0xff})
		}
	}
	return img
}

func encodeGIF(t *testing.T, frames []*image.RGBA, fps int, loop bool, keep ...color.RGBA) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := EncodeGIF(&buf, frames, fps, loop, keep...); err != nil {
		t.Fatalf("EncodeGIF: %v", err)
	}
	return buf.Bytes()
}

// composite plays g back the way a viewer does with DisposalNone: each frame is drawn over what is shown, transparent pixels keeping the previous frame.
func composite(g *gif.GIF) []*image.RGBA {
	shown := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
	var out []*image.RGBA
	for _, p := range g.Image {
		draw.Draw(shown, p.Bounds(), p, p.Bounds().Min, draw.Over)
		out = append(out, image.NewRGBA(shown.Rect))
		copy(out[len(out)-1].Pix, shown.Pix)
	}
	return out
}

func TestGIFRoundTrip(t *testing.T) {
	frames := []*image.RGBA{movingSquare(0), movingSquare(1), movingSquare(2)}
	for _, tc := range []struct {
		fps       int
		loop      bool
		delay     int
		loopCount int
	}{
		{fps: 12, loop: true, delay: 8, loopCount: 0},
		{fps: 24, loop: false, delay: 4, loopCount: -1},
		{fps: 7, loop: true, delay: 14, loopCount: 0},
		{fps: 30, loop: true, delay: 3, loopCount: 0},
	} {
		data := encodeGIF(t, frames, tc.fps, tc.loop, clearColor)
		g, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("fps %d: DecodeAll: %v", tc.fps, err)
		}
		if len(g.Image) != len(frames) {
			t.Fatalf("fps %d: %d frames, want %d", tc.fps, len(g.Image), len(frames))
		}
		for i, d := range g.Delay {
			if d != tc.delay {
				t.Errorf("fps %d: frame %d delay %d, want %d", tc.fps, i+1, d, tc.delay)
			}
		}
		if g.LoopCount != tc.loopCount {
			t.Errorf("fps %d loop %v: LoopCount %d, want %d", tc.fps, tc.loop, g.LoopCount, tc.loopCount)
		}
		if g.Config.Width != 24 || g.Config.Height != 16 {
			t.Errorf("fps %d: size %dx%d, want 24x16", tc.fps, g.Config.Width, g.Config.Height)
		}
		// Few colours in distinct bins: every pixel must come back exactly.
		for i, got := range composite(g) {
			if !bytes.Equal(got.Pix, frames[i].Pix) {
				t.Errorf("fps %d: frame %d does not play back exactly", tc.fps, i+1)
			}
		}
	}
}

func TestGIFDeterministic(t *testing.T) {
	frames := []*image.RGBA{gradient(40, 30, 0), gradient(40, 30, 5), gradient(40, 30, 10)}
	a := encodeGIF(t, frames, 12, true, clearColor)
	b := encodeGIF(t, frames, 12, true, clearColor)
	if !bytes.Equal(a, b) {
		t.Fatal("two encodings of the same frames differ")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "anim.gif")
	if err := WriteGIF(path, frames, 12, true, clearColor); err != nil {
		t.Fatalf("WriteGIF: %v", err)
	}
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(onDisk, a) {
		t.Fatal("WriteGIF wrote other bytes than EncodeGIF")
	}
	assertOnlyFiles(t, dir, "anim.gif")
}

func TestGIFQuantizesManyColours(t *testing.T) {
	frames := []*image.RGBA{gradient(64, 36, 0), gradient(64, 36, 7)}
	// A border in the clear colour, which must stay exact.
	for _, f := range frames {
		fill(f, image.Rect(0, 0, 64, 2), clearColor)
	}
	g, err := gif.DecodeAll(bytes.NewReader(encodeGIF(t, frames, 12, true, clearColor)))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(g.Config.ColorModel.(color.Palette)); n > 256 {
		t.Fatalf("palette has %d colours", n)
	}
	for i, got := range composite(g) {
		maxErr := 0
		for o := 0; o < len(got.Pix); o += 4 {
			for c := range 3 {
				maxErr = max(maxErr, absInt(int(got.Pix[o+c])-int(frames[i].Pix[o+c])))
			}
		}
		// 253 median-cut colours over two smooth gradients of about 4600 distinct colours: the worst pixel stays within two 5-5-5 bins of its source.
		if maxErr > 16 {
			t.Errorf("frame %d: worst channel error %d", i+1, maxErr)
		}
		for x := range 64 {
			if c := got.RGBAAt(x, 0); c != clearColor {
				t.Fatalf("frame %d: clear colour came back as %v", i+1, c)
			}
		}
	}
}

func TestGIFUnchangedFrame(t *testing.T) {
	f := movingSquare(1)
	g, err := gif.DecodeAll(bytes.NewReader(encodeGIF(t, []*image.RGBA{f, f, f}, 10, true)))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 3 {
		t.Fatalf("%d frames, want 3", len(g.Image))
	}
	if b := g.Image[1].Bounds(); b.Dx() != 1 || b.Dy() != 1 {
		t.Errorf("unchanged frame stored as %v, want one transparent pixel", b)
	}
	for i, got := range composite(g) {
		if !bytes.Equal(got.Pix, f.Pix) {
			t.Errorf("frame %d does not play back exactly", i+1)
		}
	}
}

func TestGIFSingleFrame(t *testing.T) {
	g, err := gif.DecodeAll(bytes.NewReader(encodeGIF(t, []*image.RGBA{movingSquare(0)}, 12, true)))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 1 || !bytes.Equal(composite(g)[0].Pix, movingSquare(0).Pix) {
		t.Fatal("single frame does not round-trip")
	}
}

func TestGIFErrors(t *testing.T) {
	many := make([]color.RGBA, 255)
	for i := range many {
		many[i] = color.RGBA{uint8(i), 0, 0, 0xff}
	}
	for name, run := range map[string]func() error{
		"no frames": func() error { return EncodeGIF(&bytes.Buffer{}, nil, 12, true) },
		"zero fps":  func() error { return EncodeGIF(&bytes.Buffer{}, []*image.RGBA{solid(2, 2, clearColor)}, 0, true) },
		"size mismatch": func() error {
			return EncodeGIF(&bytes.Buffer{}, []*image.RGBA{solid(2, 2, clearColor), solid(3, 2, clearColor)}, 12, true)
		},
		"nil frame": func() error { return EncodeGIF(&bytes.Buffer{}, []*image.RGBA{solid(2, 2, clearColor), nil}, 12, true) },
		"empty frame": func() error {
			return EncodeGIF(&bytes.Buffer{}, []*image.RGBA{image.NewRGBA(image.Rectangle{})}, 12, true)
		},
		"too many kept": func() error {
			return EncodeGIF(&bytes.Buffer{}, []*image.RGBA{solid(2, 2, clearColor), solid(2, 2, clearColor)}, 12, true, many...)
		},
	} {
		if err := run(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestMedianCutDeterministicAndBounded(t *testing.T) {
	hist := make([]histBin, 1<<15)
	for i := range hist {
		if i%7 == 0 {
			hist[i] = histBin{n: int64(i%13 + 1)}
		}
	}
	a, b := medianCut(hist, 200), medianCut(hist, 200)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("medianCut differs between runs")
	}
	if len(a) != 200 {
		t.Fatalf("%d boxes, want 200", len(a))
	}
	seen := map[int]bool{}
	for _, box := range a {
		if len(box) == 0 {
			t.Fatal("empty box")
		}
		for _, i := range box {
			if seen[i] || hist[i].n == 0 {
				t.Fatalf("bin %d repeated or empty", i)
			}
			seen[i] = true
		}
	}
	// Fewer distinct bins than boxes: one box per bin.
	small := make([]histBin, 1<<15)
	small[bin(0, 0, 0)].n, small[bin(255, 0, 0)].n, small[bin(0, 0, 255)].n = 5, 1, 1
	if got := medianCut(small, 200); len(got) != 3 {
		t.Fatalf("3 bins gave %d boxes", len(got))
	}
}

func TestSheetGrid(t *testing.T) {
	for _, tc := range []struct{ n, cols, rows int }{
		{1, 1, 1}, {2, 2, 1}, {3, 2, 2}, {4, 2, 2}, {5, 3, 2}, {9, 3, 3}, {10, 4, 3}, {24, 5, 5}, {25, 5, 5}, {26, 6, 5},
	} {
		if c, r := SheetGrid(tc.n); c != tc.cols || r != tc.rows {
			t.Errorf("SheetGrid(%d) = %d,%d, want %d,%d", tc.n, c, r, tc.cols, tc.rows)
		}
	}
}

// glyphPixels is how many font pixels the decimal digits of n light.
func glyphPixels(n int) int {
	total := 0
	for _, d := range []byte(strconv.Itoa(n)) {
		for _, row := range digitGlyphs[d-'0'] {
			total += bits.OnesCount8(row)
		}
	}
	return total
}

func TestContactSheet(t *testing.T) {
	blue := color.RGBA{0x20, 0x40, 0xa0, 0xff}
	for _, n := range []int{1, 3, 4, 5} {
		frames := make([]*image.RGBA, n)
		labels := make([]int, n)
		for i := range frames {
			frames[i] = solid(30, 20, blue)
			labels[i] = 1 + 6*i + 10*(i%2) // 1, 17, 13, 29, 25: one and two digits
		}
		sheet, err := ContactSheet(frames, labels, 0)
		if err != nil {
			t.Fatalf("n=%d: %v", n, err)
		}
		cols, rows := SheetGrid(n)
		want := image.Pt(cols*30+(cols+1)*sheetGap, rows*20+(rows+1)*sheetGap)
		if sheet.Bounds().Size() != want {
			t.Fatalf("n=%d: sheet %v, want %v", n, sheet.Bounds().Size(), want)
		}
		for i := range frames {
			at := image.Pt(sheetGap+(i%cols)*(30+sheetGap), sheetGap+(i/cols)*(20+sheetGap))
			cell := image.Rectangle{Min: at, Max: at.Add(image.Pt(30, 20))}
			ink, frame := 0, 0
			for y := cell.Min.Y; y < cell.Max.Y; y++ {
				for x := cell.Min.X; x < cell.Max.X; x++ {
					switch sheet.RGBAAt(x, y) {
					case LabelInk:
						ink++
					case blue:
						frame++
					}
				}
			}
			if ink != glyphPixels(labels[i]) {
				t.Errorf("n=%d cell %d: %d label pixels, want %d for %d", n, i, ink, glyphPixels(labels[i]), labels[i])
			}
			if frame == 0 {
				t.Errorf("n=%d cell %d: no frame pixels", n, i)
			}
		}
	}
}

func TestContactSheetMaxEdge(t *testing.T) {
	frames := []*image.RGBA{solid(64, 36, clearColor), solid(64, 36, clearColor), solid(64, 36, clearColor), solid(64, 36, clearColor), solid(64, 36, clearColor)}
	labels := []int{1, 2, 3, 4, 5}
	sheet, err := ContactSheet(frames, labels, 100)
	if err != nil {
		t.Fatal(err)
	}
	// 3 columns: factor 2 gives 3*32+8 = 104 > 100, factor 3 gives 3*22+8 = 74.
	if got, want := sheet.Bounds().Size(), image.Pt(3*22+4*sheetGap, 2*12+3*sheetGap); got != want {
		t.Fatalf("sheet %v, want %v", got, want)
	}
	// A maxEdge smaller than any sheet stops at one-pixel cells.
	tiny, err := ContactSheet(frames, labels, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tiny.Bounds().Size(), image.Pt(3+4*sheetGap, 2+3*sheetGap); got != want {
		t.Fatalf("tiny sheet %v, want %v", got, want)
	}
}

func TestContactSheetErrors(t *testing.T) {
	f := solid(4, 4, clearColor)
	for name, run := range map[string]func() error{
		"no frames":      func() error { _, err := ContactSheet(nil, nil, 0); return err },
		"label count":    func() error { _, err := ContactSheet([]*image.RGBA{f}, []int{1, 2}, 0); return err },
		"negative label": func() error { _, err := ContactSheet([]*image.RGBA{f}, []int{-1}, 0); return err },
		"size mismatch": func() error {
			_, err := ContactSheet([]*image.RGBA{f, solid(5, 4, clearColor)}, []int{1, 2}, 0)
			return err
		},
	} {
		if err := run(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestBoxDownscale(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 3))
	for i := range 9 {
		src.SetRGBA(i%3, i/3, color.RGBA{uint8(10 * i), 0, 0, 0xff})
	}
	dst := image.NewRGBA(image.Rect(0, 0, 2, 2))
	boxDownscale(dst, image.Point{}, src, 2)
	// Blocks: {0,10,30,40} -> 20, {20,50} -> 35, {60,70} -> 65, {80} -> 80.
	for i, want := range []uint8{20, 35, 65, 80} {
		if got := dst.RGBAAt(i%2, i/2).R; got != want {
			t.Errorf("pixel %d: %d, want %d", i, got, want)
		}
	}
}

func TestDrawNumber(t *testing.T) {
	if got := numberSize(1234, 2); got != image.Pt((4*3+3)*2, 10) {
		t.Fatalf("numberSize = %v", got)
	}
	img := solid(20, 7, color.RGBA{A: 0xff})
	drawNumber(img, image.Pt(1, 1), 8, 1, LabelInk)
	var rows []string
	for y := 1; y < 6; y++ {
		var b strings.Builder
		for x := 1; x < 4; x++ {
			if img.RGBAAt(x, y) == LabelInk {
				b.WriteByte('#')
			} else {
				b.WriteByte('.')
			}
		}
		rows = append(rows, b.String())
	}
	if got, want := strings.Join(rows, "/"), "###/#.#/###/#.#/###"; got != want {
		t.Fatalf("8 drawn as %s, want %s", got, want)
	}
}

func TestManifestRoundTrip(t *testing.T) {
	m := NewManifest()
	m.Scene, m.SceneSHA256 = "examples/pelican/pelican.scene.yaml", SHA256([]byte("scene"))
	m.Anim, m.AnimSHA256 = "examples/pelican/pelican.cutscene.yaml", SHA256([]byte("anim"))
	m.AnimFiles = []InputFile{{File: "examples/pelican/ride.animation.yaml", SHA256: SHA256([]byte("ride"))}}
	m.FPS, m.Frames, m.Length, m.Loop, m.Width, m.Height, m.SS = 12, 24, 2, true, 960, 540, 2
	m.Rendered = []ManifestFrame{
		{Frame: 1, T: 0, File: mediaexr.FrameName(1), CameraTrack: "shots", PixelSHA256: SHA256([]byte{1}), MS: 4012},
		{Frame: 13, T: 1, File: mediaexr.FrameName(13), PixelSHA256: SHA256([]byte{13}), MS: 3998},
	}
	m.GIF, m.ContactSheet, m.MP4 = "anim.gif", "contact.png", "anim.mp4"
	m.FFmpeg = mediaexr.FFmpegCommand("out/pelican", 1, 12, "out/pelican/anim.mp4")

	dir := t.TempDir()
	path := filepath.Join(dir, ManifestName)
	if err := m.Write(path); err != nil {
		t.Fatal(err)
	}
	got, err := ReadManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, m) {
		t.Fatalf("round trip:\n got %+v\nwant %+v", got, m)
	}
	data, _ := os.ReadFile(path)
	for _, key := range []string{`"goarch"`, `"sceneSha256"`, `"pixelSha256"`, `"renderer": "nsgo-software"`, `"ffmpeg": "ffmpeg -hide_banner`, `"animFiles"`, `"cameraTrack": "shots"`, `"loop": true`} {
		if !bytes.Contains(data, []byte(key)) {
			t.Errorf("manifest lacks %s:\n%s", key, data)
		}
	}
	if m.GOARCH == "" || m.GoVersion == "" || m.Version != ManifestVersion {
		t.Errorf("NewManifest left build fields empty: %+v", m)
	}
	assertOnlyFiles(t, dir, ManifestName)
}

func TestManifestStillAndStrict(t *testing.T) {
	var buf bytes.Buffer
	if err := NewManifest().Encode(&buf); err != nil {
		t.Fatal(err)
	}
	// A manifest with nothing rendered still lists frames as an array, and leaves out the absent outputs.
	if !bytes.Contains(buf.Bytes(), []byte(`"rendered": []`)) || bytes.Contains(buf.Bytes(), []byte(`"gif"`)) {
		t.Fatalf("empty manifest:\n%s", buf.Bytes())
	}
	dir := t.TempDir()
	for name, body := range map[string]string{
		"unknown field": `{"version":1,"bogus":true}`,
		"wrong version": `{"version":2}`,
		"not json":      `{`,
	} {
		path := filepath.Join(dir, "m.json")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadManifest(path); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestWritePNG(t *testing.T) {
	if mediaexr.FrameName(1) != "frame-000001.png" || mediaexr.FrameName(123456) != "frame-123456.png" {
		t.Fatalf("FrameName: %s %s", mediaexr.FrameName(1), mediaexr.FrameName(123456))
	}
	dir := t.TempDir()
	path := filepath.Join(dir, mediaexr.FrameName(3))
	img := movingSquare(2)
	if err := mediaexr.WritePNG(path, img); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dec, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	got := image.NewRGBA(dec.Bounds())
	draw.Draw(got, got.Rect, dec, dec.Bounds().Min, draw.Src)
	if !bytes.Equal(got.Pix, img.Pix) {
		t.Fatal("PNG does not decode to the same pixels")
	}
	assertOnlyFiles(t, dir, mediaexr.FrameName(3))

	if err := mediaexr.WritePNG(filepath.Join(dir, mediaexr.FrameName(3), "x.png"), img); err == nil {
		t.Fatal("writing into a folder that is a file: no error")
	}
	assertOnlyFiles(t, dir, mediaexr.FrameName(3))
	if err := mediaexr.WritePNG(filepath.Join(dir, "new", "x.png"), img); err != nil {
		t.Fatal(err)
	}
	assertOnlyFiles(t, filepath.Join(dir, "new"), "x.png")
}

// assertOnlyFiles fails unless dir holds exactly names, so no temporary file is left behind.
func assertOnlyFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !reflect.DeepEqual(got, names) {
		t.Fatalf("%s holds %v, want %v", dir, got, names)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func BenchmarkEncodeGIF(b *testing.B) {
	frames := make([]*image.RGBA, 24)
	for i := range frames {
		frames[i] = gradient(480, 270, i%10)
	}
	for b.Loop() {
		if err := EncodeGIF(io.Discard, frames, 12, true, clearColor); err != nil {
			b.Fatal(err)
		}
	}
}

func TestLabeledSheetLabelsGrowWithTiles(t *testing.T) {
	for _, tt := range []struct{ w, h, scale int }{{48, 36, 1}, {320, 240, 2}, {600, 400, 4}, {1800, 1200, 13}} {
		tile := fillImage(tt.w, tt.h, color.White)
		sheet := LabeledSheet([]*image.RGBA{tile, tile}, []string{"FRONT", "BACK"}, 2)
		if got, want := sheet.Bounds().Size(), image.Pt(2*tt.w+2, tt.h); got != want {
			t.Errorf("%dx%d tiles: sheet %v, want %v", tt.w, tt.h, got, want)
		}
		// The label's backing pill is 5 glyph rows plus padding on each side, all at the label scale.
		pill := 0
		for y := 4; y < tt.h && sheet.RGBAAt(4, y).A == 220; y++ {
			pill++
		}
		if want := 5*tt.scale + 2*max(2, 2*tt.scale); pill != want {
			t.Errorf("%dx%d tiles: label pill %d px tall, want %d (scale %d)", tt.w, tt.h, pill, want, tt.scale)
		}
	}
}
