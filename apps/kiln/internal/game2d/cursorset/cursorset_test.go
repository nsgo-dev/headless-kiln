package cursorset

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo/core"
)

func options(style string) Options {
	return Options{Style: style, Size: DefaultSize, Scales: DefaultScales, FG: DefaultFG, BG: DefaultBG, Frames: DefaultFrames, Rate: DefaultRate}
}

func mustBuild(t *testing.T, o Options) *Set {
	t.Helper()
	s, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func alphaBounds(img *image.NRGBA) image.Rectangle {
	var b image.Rectangle
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			if img.NRGBAAt(x, y).A > 0 {
				b = b.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return b
}

// TestBuildSizesAndHotspots holds every built-in cursor in every style to its exact size at every scale, a hotspot that is the 1x one times the scale and inside the image, art that stays clear of the edges, and the busy cursor's frame count.
func TestBuildSizesAndHotspots(t *testing.T) {
	for _, style := range inputprompts.Styles {
		s := mustBuild(t, options(style))
		if got := len(s.Cursors); got != len(Names()) {
			t.Fatalf("%s: %d cursors, want %d", style, got, len(Names()))
		}
		for _, c := range s.Cursors {
			wantFrames := 1
			if c.Name == "busy" {
				wantFrames = DefaultFrames
			}
			if len(c.Frames) != wantFrames || c.Animated() != (wantFrames > 1) {
				t.Errorf("%s %s: %d frames, want %d", style, c.Name, len(c.Frames), wantFrames)
			}
			for _, row := range c.Frames {
				for j, k := range s.Scales {
					img := row[j]
					px := DefaultSize * k
					if img.Rect != image.Rect(0, 0, px, px) {
						t.Errorf("%s %s @%dx: %v, want %dx%d", style, c.Name, k, img.Rect, px, px)
					}
					h := c.HotspotAt(k)
					if h != c.Hotspot.Mul(k) || !h.In(img.Rect) {
						t.Errorf("%s %s @%dx: hotspot %v outside %v or not %v times %d", style, c.Name, k, h, img.Rect, c.Hotspot, k)
					}
					b := alphaBounds(img)
					if b.Empty() || b.Min.X == 0 || b.Min.Y == 0 || b.Max.X == px || b.Max.Y == px {
						t.Errorf("%s %s @%dx: art %v touches the %dx%d edge", style, c.Name, k, b, px, px)
					}
				}
			}
		}
	}
}

// TestDefaultHotspots holds the hotspots the shapes put at their points: the arrow and sword tips, the fingertip and the centre of the symmetric shapes, each on a drawn pixel or the centre of its ring.
func TestDefaultHotspots(t *testing.T) {
	s := mustBuild(t, options(inputprompts.StyleFlat))
	want := map[string]image.Point{"arrow": {4, 1}, "pointer": {11, 1}, "crosshair": {16, 14}, "attack": {3, 1}, "busy": {16, 14}, "text": {16, 13}}
	for _, c := range s.Cursors {
		if w, ok := want[c.Name]; ok && c.Hotspot != w {
			t.Errorf("%s hotspot %v, want %v", c.Name, c.Hotspot, w)
		}
		if c.Name == "busy" || c.Name == "forbidden" {
			continue
		}
		// Every other tip or centre sits on ink, or within a pixel of it.
		img := c.Frames[0][0]
		near := false
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if img.NRGBAAt(c.Hotspot.X+dx, c.Hotspot.Y+dy).A > 0 {
					near = true
				}
			}
		}
		if !near {
			t.Errorf("%s hotspot %v is not on the drawing", c.Name, c.Hotspot)
		}
	}

	o := options(inputprompts.StyleFlat)
	o.Shapes, o.Hotspot = []string{"crosshair"}, &image.Point{3, 5}
	if c := mustBuild(t, o).Cursors[0]; c.Hotspot != (image.Point{3, 5}) || c.HotspotAt(3) != (image.Point{9, 15}) {
		t.Errorf("-hotspot 3,5 gave %v and %v at 3x", c.Hotspot, c.HotspotAt(3))
	}
}

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		edit func(*Options)
		want string
	}{
		{func(o *Options) { o.Style = "neon" }, "-style"},
		{func(o *Options) { o.Size = 8 }, "-size"},
		{func(o *Options) { o.Scales = []int{2, 3} }, "include 1"},
		{func(o *Options) { o.Scales = []int{1, 3, 2} }, "rise"},
		{func(o *Options) { o.Size, o.Scales = 128, []int{1, 3} }, "at most 256"},
		{func(o *Options) { o.Shapes = []string{"teapot"} }, "unknown cursor"},
		{func(o *Options) { o.Hotspot = &image.Point{1, 1} }, "exactly one"},
		{func(o *Options) { o.Shapes, o.Hotspot = []string{"arrow"}, &image.Point{32, 0} }, "outside"},
		{func(o *Options) { o.Frames = 1 }, "-frames"},
		{func(o *Options) { o.Rate = 0 }, "-rate"},
	} {
		o := options(inputprompts.StyleFlat)
		tc.edit(&o)
		if err := Validate(o); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v: error %v, want one containing %q", o, err, tc.want)
		}
	}
	if s, err := ParseScales("1, 2,4"); err != nil || !slices.Equal(s, []int{1, 2, 4}) {
		t.Errorf("ParseScales: %v %v", s, err)
	}
	if _, err := ParseScales("1,1.5"); err == nil {
		t.Error("ParseScales took 1.5")
	}
	if p, err := ParseHotspot("7, 9"); err != nil || p != (image.Point{7, 9}) {
		t.Errorf("ParseHotspot: %v %v", p, err)
	}
	for _, bad := range []string{"7", "7,x", "1,2,3"} {
		if _, err := ParseHotspot(bad); err == nil {
			t.Errorf("ParseHotspot took %q", bad)
		}
	}
}

// TestCURRoundTrip reads every .cur back: one entry per scale with its size, its scaled hotspot, the exact pixels and an AND mask marking the transparent ones.
func TestCURRoundTrip(t *testing.T) {
	s := mustBuild(t, options(inputprompts.Style3D))
	for _, c := range s.Cursors {
		hots := make([]image.Point, len(s.Scales))
		for j, k := range s.Scales {
			hots[j] = c.HotspotAt(k)
		}
		data, err := CUR(c.Frames[0], hots)
		if err != nil {
			t.Fatal(err)
		}
		entries, err := ParseCUR(data)
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		if len(entries) != len(s.Scales) {
			t.Fatalf("%s: %d entries", c.Name, len(entries))
		}
		for j, e := range entries {
			px := s.Size * s.Scales[j]
			if e.Width != px || e.Height != px || e.Hotspot != hots[j] || !e.MaskOK {
				t.Errorf("%s entry %d: %dx%d hotspot %v mask %v, want %dx%d at %v", c.Name, j, e.Width, e.Height, e.Hotspot, e.MaskOK, px, px, hots[j])
			}
			if !bytes.Equal(e.Image.Pix, c.Frames[0][j].Pix) {
				t.Errorf("%s entry %d: pixels differ from the PNG's", c.Name, j)
			}
		}
	}

	// 256 pixels is stored as 0 in the directory and read back as 256.
	big := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	big.SetNRGBA(10, 20, color.NRGBA{1, 2, 3, 4})
	data, err := CUR([]*image.NRGBA{big}, []image.Point{{255, 0}})
	if err != nil {
		t.Fatal(err)
	}
	if data[6] != 0 || data[7] != 0 {
		t.Errorf("256 stored as %d x %d", data[6], data[7])
	}
	e, err := ParseCUR(data)
	if err != nil || e[0].Width != 256 || e[0].Hotspot != (image.Point{255, 0}) || e[0].Image.NRGBAAt(10, 20) != (color.NRGBA{1, 2, 3, 4}) || !e[0].MaskOK {
		t.Errorf("256 round trip: %+v %v", e, err)
	}
	if _, err := CUR([]*image.NRGBA{big}, []image.Point{{256, 0}}); err == nil {
		t.Error("CUR took a hotspot outside the image")
	}
}

// TestANIStructure parses the busy cursor's .ani: a RIFF ACON form whose sizes add up, an anih header with the frame count, step count, rate and icon flag, and one icon chunk per frame, each a .cur of every scale.
func TestANIStructure(t *testing.T) {
	o := options(inputprompts.StyleFlat)
	o.Shapes, o.Frames, o.Rate = []string{"busy"}, 12, 5
	c := mustBuild(t, o).Cursors[0]
	var curs [][]byte
	for _, row := range c.Frames {
		data, err := CUR(row, []image.Point{c.HotspotAt(1), c.HotspotAt(2), c.HotspotAt(3)})
		if err != nil {
			t.Fatal(err)
		}
		curs = append(curs, data)
	}
	data := ANI(curs, c.Rate)
	if string(data[:4]) != "RIFF" || int(uint32(data[4])|uint32(data[5])<<8|uint32(data[6])<<16|uint32(data[7])<<24) != len(data)-8 || string(data[8:12]) != "ACON" {
		t.Fatalf("RIFF header %q", data[:12])
	}
	a, err := ParseANI(data)
	if err != nil {
		t.Fatal(err)
	}
	if a.Frames != 12 || a.Steps != 12 || a.Rate != 5 || a.Flags != aniIcon || len(a.Icons) != 12 {
		t.Fatalf("anih %+v with %d icons", a, len(a.Icons))
	}
	for i, ic := range a.Icons {
		if !bytes.Equal(ic, curs[i]) {
			t.Errorf("frame %d differs from its .cur", i)
		}
		if e, err := ParseCUR(ic); err != nil || len(e) != 3 || e[2].Width != 96 {
			t.Errorf("frame %d: %v %v", i, len(e), err)
		}
	}
	// The spinner turns: consecutive frames differ.
	if bytes.Equal(c.Frames[0][0].Pix, c.Frames[1][0].Pix) {
		t.Error("busy frames 0 and 1 are the same")
	}
}

// TestWriteDeterministic writes the whole set twice and compares every file, and holds the sidecar to the files written.
func TestWriteDeterministic(t *testing.T) {
	var dirs [2]string
	for i := range dirs {
		dirs[i] = filepath.Join(t.TempDir(), "cursors")
		if _, err := mustBuild(t, options(inputprompts.StyleOutline)).Write(dirs[i], WriteOptions{Source: "builtin", GoPackage: "cursors"}); err != nil {
			t.Fatal(err)
		}
	}
	files, err := os.ReadDir(dirs[0])
	if err != nil {
		t.Fatal(err)
	}
	// 14 still cursors at 3 scales, 8 busy frames at 3 scales and their animated PNG at each, 15 .cur, one .ani, the sidecar and the Go file.
	if want := 14*3 + 8*3 + 3 + 15 + 1 + 2; len(files) != want {
		t.Errorf("%d files, want %d", len(files), want)
	}
	for _, f := range files {
		a, _ := os.ReadFile(filepath.Join(dirs[0], f.Name()))
		b, err := os.ReadFile(filepath.Join(dirs[1], f.Name()))
		if err != nil || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs (%v)", f.Name(), err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dirs[0], FileSidecar))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"name": "resize-nesw"`, `"fallback": "nesw-resize"`, `"ani": "busy.ani"`, `"frameMillis": 100`, `"png": "arrow@3x.png"`, `"busy-7@2x.png"`, `"animated": "busy-animated@3x.png"`} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("sidecar lacks %s", want)
		}
	}
	f, err := os.Open(filepath.Join(dirs[0], "arrow@2x.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil || cfg.Width != 64 || cfg.Height != 64 {
		t.Errorf("arrow@2x.png is %dx%d (%v)", cfg.Width, cfg.Height, err)
	}
}

// TestStylesDiffer draws the arrow in each style and holds them apart: the outline style leaves the body hollow and the 3d style casts a shadow below the flat one's art.
func TestStylesDiffer(t *testing.T) {
	art := map[string]*image.NRGBA{}
	for _, style := range inputprompts.Styles {
		o := options(style)
		o.Shapes = []string{"arrow"}
		art[style] = mustBuild(t, o).Cursors[0].Frames[0][0]
	}
	// A point inside the arrow's body.
	if a := art[inputprompts.StyleFlat].NRGBAAt(7, 14); a.A != 0xFF || a.R != 0xFF {
		t.Errorf("flat body %v, want the -bg-color white", a)
	}
	if a := art[inputprompts.StyleOutline].NRGBAAt(7, 14); a.A != 0 {
		t.Errorf("outline body %v, want hollow", a)
	}
	if f, d := alphaBounds(art[inputprompts.StyleFlat]), alphaBounds(art[inputprompts.Style3D]); d.Max.Y <= f.Max.Y {
		t.Errorf("3d art %v reaches no lower than flat %v", d, f)
	}
}

// TestFromImage fits a wide image into every scale's square, centred, keeping the hotspot.
func TestFromImage(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	draw.Draw(src, src.Rect, image.NewUniform(color.NRGBA{200, 10, 10, 255}), image.Point{}, draw.Src)
	s, err := FromImage("gem", src, 32, []int{1, 2}, image.Point{2, 3})
	if err != nil {
		t.Fatal(err)
	}
	c := s.Cursors[0]
	for j, k := range s.Scales {
		img := c.Frames[0][j]
		if img.Rect.Dx() != 32*k || img.Rect.Dy() != 32*k {
			t.Errorf("@%dx: %v", k, img.Rect)
		}
		if b := alphaBounds(img); b != image.Rect(0, 8*k, 32*k, 24*k) {
			t.Errorf("@%dx: art %v, want the 2:1 image centred", k, b)
		}
	}
	if c.HotspotAt(2) != (image.Point{4, 6}) || c.Fallback != "CursorDefault" {
		t.Errorf("hotspot %v fallback %s", c.HotspotAt(2), c.Fallback)
	}
	if _, err := FromImage("Gem", src, 32, []int{1}, image.Point{}); err == nil {
		t.Error("FromImage took an upper case name")
	}
}

func TestGoNames(t *testing.T) {
	for in, want := range map[string]string{"arrow": "Arrow", "resize-ew": "ResizeEW", "resize-nwse": "ResizeNWSE", "my_gem-2": "MyGem2"} {
		if got := GoIdent(in); got != want {
			t.Errorf("GoIdent(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"out/cursors": "cursors", "UI-Cursors": "uicursors", "2d": "d", "-": "cursors", "main": "cursors"} {
		if got := GoPackageName(in); got != want {
			t.Errorf("GoPackageName(%q) = %q, want %q", in, got, want)
		}
	}
}

// snippetDir holds a generated Go file, renamed to a test file so only go test compiles it, with its PNGs: package nsgocheck's own test then type-checks it against NSGo's real core.CustomCursor and loads its images.
var snippetDir = filepath.Join("nsgocheck")

// TestGoFileMatchesNSGoCheck regenerates nsgocheck's cursors and holds the Go file to the copy there byte for byte; with -update it rewrites them. The PNGs only need to exist, since pixels may differ across GOARCH.
func TestGoFileMatchesNSGoCheck(t *testing.T) {
	o := options(inputprompts.StyleFlat)
	o.Size, o.Scales, o.Shapes, o.Frames = 16, DefaultScales, []string{"arrow", "resize-ew", "busy"}, 2
	s := mustBuild(t, o)
	dir := t.TempDir()
	if _, err := s.Write(dir, WriteOptions{Source: "builtin", GoPackage: "nsgocheck"}); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join(dir, FileGo))
	if err != nil {
		t.Fatal(err)
	}
	pngs, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	// The frames of the busy cursor on their own are for other engines: the Go file embeds its animated PNGs.
	pngs = slices.DeleteFunc(pngs, func(p string) bool { return !bytes.Contains(src, []byte("//go:embed "+filepath.Base(p)+"\n")) })
	if len(pngs) != 9 {
		t.Errorf("the Go file embeds %d of the PNGs, want 3 of each cursor", len(pngs))
	}
	if gametest.ShouldUpdateGolden() {
		old, _ := filepath.Glob(filepath.Join(snippetDir, "*.png"))
		for _, p := range old {
			_ = os.Remove(p)
		}
		for _, p := range pngs {
			data, _ := os.ReadFile(p)
			if err := os.WriteFile(filepath.Join(snippetDir, filepath.Base(p)), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(snippetDir, "cursors_test.go"), src, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(filepath.Join(snippetDir, "cursors_test.go"))
	if err != nil || !bytes.Equal(src, want) {
		t.Fatalf("nsgocheck/cursors_test.go is stale (%v); rerun with -update:\n%s", err, src)
	}
	for _, p := range pngs {
		if _, err := os.Stat(filepath.Join(snippetDir, filepath.Base(p))); err != nil {
			t.Errorf("nsgocheck lacks %s; rerun with -update", filepath.Base(p))
		}
	}
	for _, w := range []string{"Image2x: core.ImageSource{Data: imgArrowX2}, Image3x: core.ImageSource{Data: imgArrowX3}", "//go:embed busy-animated@3x.png\nvar imgBusyX3 []byte", "Hotspot: core.Point{X: 2, Y: 0}", "Fallback: core.CursorColResize"} {
		if !bytes.Contains(src, []byte(w)) {
			t.Errorf("Go file lacks %s", w)
		}
	}
}

// TestGoFileScales declares only the images a set has: a 2x image left out leaves no gap in the file, and NSGo has no field for one over 3x.
func TestGoFileScales(t *testing.T) {
	o := options(inputprompts.StyleFlat)
	o.Shapes, o.Scales = []string{"arrow"}, []int{1, 3, 4}
	src, err := mustBuild(t, o).GoFile("cursors")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(src, []byte("{Image: core.ImageSource{Data: imgArrowX1}, Image3x: core.ImageSource{Data: imgArrowX3}, Hotspot:")) || bytes.Contains(src, []byte("2x")) || bytes.Contains(src, []byte("4x")) {
		t.Errorf("Go file of scales 1, 3 and 4:\n%s", src)
	}
}

// TestAPNGPlaysInNSGo reads the busy cursor's animated PNG as NSGo does: every frame is the one drawn, each shows for its rate, and it plays for ever. A reader of still PNGs gets the first frame.
func TestAPNGPlaysInNSGo(t *testing.T) {
	o := options(inputprompts.Style3D)
	o.Shapes, o.Frames, o.Rate = []string{"busy"}, 5, 9
	var frames []*image.NRGBA
	for _, row := range mustBuild(t, o).Cursors[0].Frames {
		frames = append(frames, row[2])
	}
	data, err := APNG(frames, o.Rate)
	if err != nil {
		t.Fatal(err)
	}
	same := func(got image.Image, want *image.NRGBA) bool {
		if got.Bounds() != want.Rect {
			return false
		}
		for y := range want.Rect.Dy() {
			for x := range want.Rect.Dx() {
				r, g, b, a := got.At(x, y).RGBA()
				R, G, B, A := want.At(x, y).RGBA()
				for _, d := range []int{int(r) - int(R), int(g) - int(G), int(b) - int(B), int(a) - int(A)} {
					if d < -0x101 || d > 0x101 {
						return false
					}
				}
			}
		}
		return true
	}
	still, err := png.Decode(bytes.NewReader(data))
	if err != nil || !same(still, frames[0]) {
		t.Errorf("as a still PNG it is not the first frame (%v)", err)
	}
	a, err := core.DecodeImageFrames(t.Context(), data, core.DecodeImageOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if a.Plays != 0 || len(a.Delays) != 5 || a.Delays[0] != 150*time.Millisecond {
		t.Errorf("plays %d times at %v", a.Plays, a.Delays)
	}
	i := 0
	for img, err := range a.Frames {
		if err != nil {
			t.Fatal(err)
		}
		if !same(img, frames[i]) {
			t.Errorf("frame %d is not the one drawn", i)
		}
		i++
	}
	if _, err := APNG([]*image.NRGBA{frames[0], image.NewNRGBA(image.Rect(0, 0, 4, 4))}, 6); err == nil {
		t.Error("frames of two sizes were accepted")
	}
	if _, err := APNG(nil, 6); err == nil {
		t.Error("no frames were accepted")
	}
}

// TestGolden holds the flat arrow and the 3d pointer at 32 pixels side by side.
func TestGolden(t *testing.T) {
	strip := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for i, pick := range []struct{ style, name string }{{inputprompts.StyleFlat, "arrow"}, {inputprompts.Style3D, "pointer"}} {
		o := options(pick.style)
		o.Shapes, o.Scales = []string{pick.name}, []int{1}
		img := mustBuild(t, o).Cursors[0].Frames[0][0]
		draw.Draw(strip, img.Rect.Add(image.Pt(32*i, 0)), img, image.Point{}, draw.Src)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "arrow-pointer.png"), strip, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestPreview lays a row per scale and a column per cursor and marks each hotspot red.
func TestPreview(t *testing.T) {
	o := options(inputprompts.StyleFlat)
	o.Shapes, o.Scales = []string{"arrow", "crosshair"}, []int{1, 2}
	s := mustBuild(t, o)
	p := s.Preview()
	if p.Rect.Dx() != previewGap+2*(64+previewGap) || p.Rect.Dy() != previewGap+2*(64+previewGap) {
		t.Fatalf("sheet %v", p.Rect)
	}
	h := s.Cursors[1].HotspotAt(2).Add(image.Pt(previewGap+64+previewGap, previewGap+64+previewGap))
	if p.NRGBAAt(h.X, h.Y) != (color.NRGBA{0xFF, 0x2D, 0x55, 0xFF}) {
		t.Errorf("hotspot %v not marked: %v", h, p.NRGBAAt(h.X, h.Y))
	}
}
