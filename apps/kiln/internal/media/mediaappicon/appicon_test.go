package mediaappicon

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo/project"
)

// wideSubject is a transparent render holding a wide orange bar with a blue cap, the hardest shape to keep inside a circle.
func wideSubject() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	for y := 100; y < 156; y++ {
		for x := 20; x < 236; x++ {
			c := color.RGBA{R: 230, G: 120, B: 30, A: 255}
			if x > 200 {
				c = color.RGBA{R: 30, G: 90, B: 220, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func buildSet(t *testing.T, bg string, pad float64, outline int, shadow bool) *Set {
	t.Helper()
	b, err := ParseBackground(bg)
	if err != nil {
		t.Fatal(err)
	}
	item, sil := Compose(wideSubject(), mediatexdelight.IconOptions{Size: 512, Outline: outline, OutlineColor: color.RGBA{A: 255}, DropShadow: shadow})
	s, err := Build(item, sil, Options{Pad: pad, Background: b})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestBuildSizes holds every output to the exact size NSGo reads it at.
func TestBuildSizes(t *testing.T) {
	s := buildSet(t, "#204060", 0, 0, false)
	for _, c := range []struct {
		name string
		img  *image.RGBA
		w, h int
	}{
		{"png", s.PNG, 1024, 1024}, {"macos", s.MacOS, 1024, 1024}, {"watchos", s.WatchOS, 1024, 1024},
		{"windows", s.Windows, 256, 256}, {"linux", s.Linux, 512, 512},
		{"foreground", s.Foreground, 432, 432}, {"background", s.Background, 432, 432}, {"monochrome", s.Monochrome, 432, 432},
		{"legacy", s.Legacy, 192, 192},
	} {
		if c.img.Rect != image.Rect(0, 0, c.w, c.h) {
			t.Errorf("%s is %v, want %dx%d", c.name, c.img.Rect, c.w, c.h)
		}
	}
	want := map[string][2]int{
		"App Icon.imagestack/Front.imagestacklayer/Content.imageset/front@1x.png":             {400, 240},
		"App Icon.imagestack/Back.imagestacklayer/Content.imageset/back@2x.png":               {800, 480},
		"App Icon - App Store.imagestack/Front.imagestacklayer/Content.imageset/front@1x.png": {1280, 768},
		"Top Shelf Image.imageset/shelf@2x.png":                                               {3840, 1440},
		"Top Shelf Image Wide.imageset/shelf@1x.png":                                          {2320, 720},
	}
	// Two layers of the icon at 1x and 2x and of the App Store icon at 1x, and both top shelf images at 1x and 2x.
	if len(s.TV) != 10 {
		t.Errorf("%d tvOS images, want 10", len(s.TV))
	}
	for _, img := range s.TV {
		if wh, ok := want[img.Path]; ok {
			if img.Img.Rect.Dx() != wh[0] || img.Img.Rect.Dy() != wh[1] {
				t.Errorf("%s is %v, want %dx%d", img.Path, img.Img.Rect, wh[0], wh[1])
			}
			delete(want, img.Path)
		}
	}
	if len(want) > 0 {
		t.Errorf("missing tvOS images %v", want)
	}
	for _, img := range []*image.RGBA{s.PNG, s.WatchOS, s.Background} {
		if !opaque(img) {
			t.Error("an opaque layer has transparent pixels")
		}
	}
}

// TestForegroundInsideSafeCircle keeps the subject, outline and shadow included, inside Android's 66 dp circle, and the other circular and wide outputs inside theirs.
func TestForegroundInsideSafeCircle(t *testing.T) {
	for _, c := range []struct {
		name    string
		pad     float64
		outline int
		shadow  bool
	}{{"plain", 0, 0, false}, {"outline and shadow", 0, 12, true}, {"pad", 0.1, 0, false}} {
		t.Run(c.name, func(t *testing.T) {
			s := buildSet(t, "none", c.pad, c.outline, c.shadow)
			b := mediatexdelight.AlphaBounds(s.Foreground, 0)
			if b.Empty() {
				t.Fatal("empty foreground")
			}
			r := float64(AndroidSafe) / 2 * (1 - 2*c.pad)
			for _, p := range []image.Point{b.Min, {b.Max.X, b.Min.Y}, {b.Min.X, b.Max.Y}, b.Max} {
				if d := math.Hypot(float64(p.X)-AndroidLayer/2, float64(p.Y)-AndroidLayer/2); d > r {
					t.Errorf("foreground box %v corner %v is %.1f px from the centre, outside the %.0f px safe radius", b, p, d, r)
				}
			}
			// The wide bar fills the circle rather than shrinking far inside it.
			if d := math.Hypot(float64(b.Dx()), float64(b.Dy())); d < 2*r*0.8 {
				t.Errorf("foreground box %v spans %.1f px of the %.0f px circle", b, d, 2*r)
			}
			wb := mediatexdelight.AlphaBounds(s.Windows, 0)
			if wb.Min.X < 0 || wb.Max.X > WindowsSize {
				t.Errorf("windows box %v", wb)
			}
		})
	}
}

// TestMonochromeIsWhiteSilhouette checks the themed layer is one colour with alpha and leaves out the shadow.
func TestMonochromeIsWhiteSilhouette(t *testing.T) {
	s := buildSet(t, "#ff0000", 0, 6, true)
	alphas := map[uint8]bool{}
	for i := 0; i < len(s.Monochrome.Pix); i += 4 {
		p := s.Monochrome.Pix[i : i+4]
		if p[3] == 0 {
			continue
		}
		alphas[p[3]] = true
		// Premultiplied white: every channel equals alpha.
		if p[0] != p[3] || p[1] != p[3] || p[2] != p[3] {
			t.Fatalf("monochrome pixel %v is not white", p)
		}
	}
	if !alphas[255] || len(alphas) < 3 {
		t.Errorf("monochrome alphas %d levels, want opaque and antialiased", len(alphas))
	}
	mono := mediatexdelight.AlphaBounds(s.Monochrome, 0)
	fg := mediatexdelight.AlphaBounds(s.Foreground, 0)
	if !mono.In(fg) || mono == fg {
		t.Errorf("monochrome box %v should sit inside the shadowed foreground's %v", mono, fg)
	}
}

// TestBuildDeterministic writes the same bytes twice.
func TestBuildDeterministic(t *testing.T) {
	dirs := [2]string{t.TempDir(), t.TempDir()}
	for _, d := range dirs {
		if _, err := buildSet(t, "#112233,#445566", 0.05, 4, true).Write(d); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	err := filepath.WalkDir(dirs[0], func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dirs[0], p)
		a, _ := os.ReadFile(p)
		b, err := os.ReadFile(filepath.Join(dirs[1], rel))
		if err != nil || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs (%v)", rel, err)
		}
		n++
		return nil
	})
	if err != nil || n < 30 {
		t.Fatalf("walked %d files: %v", n, err)
	}
}

// TestWriteLoadsInNSGo writes a set beside an nsgo.yaml holding the snippet and loads it with NSGo's own loader, which checks every path and extension.
func TestWriteLoadsInNSGo(t *testing.T) {
	root := t.TempDir()
	files, err := buildSet(t, "#336699", 0, 0, false).Write(filepath.Join(root, "icons"))
	if err != nil {
		t.Fatal(err)
	}
	snippet, err := Snippet(files, "icons")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(snippet), "icon:\n") {
		t.Fatalf("snippet:\n%s", snippet)
	}
	if err := os.WriteFile(filepath.Join(root, "nsgo.yaml"), append([]byte("name: App\n"), snippet...), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := project.Load(root)
	if err != nil {
		t.Fatalf("nsgo rejects the snippet: %v\n%s", err, snippet)
	}
	icons := cfg.Icon
	a := icons.Android
	if a == nil {
		t.Fatal("no android icon")
	}
	for key, p := range map[string]string{
		"apple": icons.Apple, "png": icons.PNG, "windows": icons.Windows, "linux": icons.Linux, "tvos": icons.TVOS, "watchos": icons.WatchOS,
		"android.png": a.PNG, "android.foreground": a.Foreground, "android.background": a.Background, "android.monochrome": a.Monochrome,
	} {
		if p == "" || !filepath.IsAbs(p) {
			t.Errorf("%s resolved to %q", key, p)
			continue
		}
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s: %v", key, err)
		}
	}
	for _, f := range files {
		if f.Key == "" || f.Key == "apple" || f.Key == "tvos" {
			continue
		}
		w, h := decodeSize(t, filepath.Join(root, "icons", f.Path))
		if w != f.Width || h != f.Height {
			t.Errorf("%s is %dx%d, reported %dx%d", f.Path, w, h, f.Width, f.Height)
		}
	}
	checkICNS(t, filepath.Join(root, "icons", FileICNS))
	checkBrandAssets(t, filepath.Join(root, "icons", FileTVOS))
}

// checkICNS reads the .icns's entries back and checks each PNG's size.
func checkICNS(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data[:4]) != "icns" || int(binary.BigEndian.Uint32(data[4:8])) != len(data) {
		t.Fatalf("bad icns header % x", data[:8])
	}
	sizes := map[int]bool{}
	for off := 8; off < len(data); {
		n := int(binary.BigEndian.Uint32(data[off+4 : off+8]))
		cfg, err := png.DecodeConfig(bytes.NewReader(data[off+8 : off+n]))
		if err != nil || cfg.Width != cfg.Height {
			t.Fatalf("icns entry %s: %v %+v", data[off:off+4], err, cfg)
		}
		sizes[cfg.Width] = true
		off += n
	}
	for _, s := range []int{16, 32, 64, 128, 256, 512, 1024} {
		if !sizes[s] {
			t.Errorf("icns has no %d px entry", s)
		}
	}
}

// checkBrandAssets follows every Contents.json of the brand assets to images of the size the catalog names.
func checkBrandAssets(t *testing.T, dir string) {
	t.Helper()
	var top struct {
		Assets []struct{ Filename, Size string }
	}
	readJSON(t, filepath.Join(dir, "Contents.json"), &top)
	if len(top.Assets) != 4 {
		t.Fatalf("%d brand assets, want 4", len(top.Assets))
	}
	for _, asset := range top.Assets {
		var w, h int
		if _, err := fmt.Sscanf(asset.Size, "%dx%d", &w, &h); err != nil {
			t.Fatal(err)
		}
		sets := []string{filepath.Join(dir, asset.Filename)}
		if strings.HasSuffix(asset.Filename, ".imagestack") {
			var stack struct{ Layers []struct{ Filename string } }
			readJSON(t, filepath.Join(sets[0], "Contents.json"), &stack)
			sets = nil
			for _, l := range stack.Layers {
				sets = append(sets, filepath.Join(dir, asset.Filename, l.Filename, "Content.imageset"))
			}
		}
		for _, set := range sets {
			var images struct {
				Images []struct{ Filename, Scale string }
			}
			readJSON(t, filepath.Join(set, "Contents.json"), &images)
			for _, img := range images.Images {
				scale := int(img.Scale[0] - '0')
				gw, gh := decodeSize(t, filepath.Join(set, img.Filename))
				if gw != w*scale || gh != h*scale {
					t.Errorf("%s is %dx%d, want %dx%d", filepath.Join(set, img.Filename), gw, gh, w*scale, h*scale)
				}
			}
		}
	}
}

// TestParseBackground reads each -bg form and refuses a bad one.
func TestParseBackground(t *testing.T) {
	dir := t.TempDir()
	pic := filepath.Join(dir, "bg.png")
	src := image.NewRGBA(image.Rect(0, 0, 40, 10))
	for i := range src.Pix {
		src.Pix[i] = 200
	}
	f, err := os.Create(pic)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, src); err != nil {
		t.Fatal(err)
	}
	f.Close()
	for spec, kind := range map[string]BackgroundKind{"none": None, "": None, "#102030": Solid, "#000000, #ffffff": Gradient, pic: Picture} {
		b, err := ParseBackground(spec)
		if err != nil || b.Kind != kind {
			t.Errorf("%q: %v %v, want %v", spec, b.Kind, err, kind)
		}
	}
	g, _ := ParseBackground("#000000,#ffffff")
	img := g.Fill(4, 100)
	if top, bottom := img.Pix[0], img.Pix[img.PixOffset(0, 99)]; top > 5 || bottom < 250 {
		t.Errorf("gradient runs %d to %d", top, bottom)
	}
	p, _ := ParseBackground(pic)
	if c := p.Fill(64, 64).RGBAAt(32, 32); c.R != 200 || c.A != 200 {
		t.Errorf("image background pixel %v", c)
	}
	for _, bad := range []string{"#12345", "#zzzzzz", "#000000,red", filepath.Join(dir, "missing.png")} {
		if _, err := ParseBackground(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	if !opaque(buildSet(t, "none", 0, 0, false).Background) {
		t.Error("Android background is not opaque without -bg")
	}
}

// TestPreviewSheet lays out sixteen tiles.
func TestPreviewSheet(t *testing.T) {
	sheet := PreviewSheet(buildSet(t, "#223344", 0, 0, false))
	if want := 4*tileSize + 3*2; sheet.Rect.Dx() != want || sheet.Rect.Dy() != want {
		t.Errorf("sheet is %v, want %dx%d", sheet.Rect, want, want)
	}
	// The ninth tile, the foreground, carries the safe circle.
	if c := sheet.RGBAAt(206, 2*(tileSize+2)+128); c != guideSafe {
		t.Errorf("safe circle pixel %v, want %v", c, guideSafe)
	}
}

func TestBuildEmpty(t *testing.T) {
	empty := image.NewRGBA(image.Rect(0, 0, 64, 64))
	if _, err := Build(empty, empty, Options{}); err != ErrEmpty {
		t.Errorf("empty render: %v", err)
	}
}

func opaque(img *image.RGBA) bool {
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 255 {
			return false
		}
	}
	return true
}

func decodeSize(t *testing.T, path string) (int, int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return cfg.Width, cfg.Height
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}
