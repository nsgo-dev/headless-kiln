package render

import (
	"errors"
	"flag"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gametest"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

var update = flag.Bool("update", false, "rewrite the golden PNGs in testdata/golden")

// Golden policy (design §8): at most 64x36, channel tolerance 3, at most 0.5% of the pixels.
const (
	goldenTol  = 3
	goldenFrac = 0.005
)

func buildScene(t *testing.T, data []byte, file string) *scenemodel.Built {
	t.Helper()
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: file})
	if err != nil {
		t.Fatalf("parse %s: %v", file, err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS("testdata")))
	if err != nil {
		t.Fatalf("build %s: %v", file, err)
	}
	return built
}

func loadBasic(t *testing.T) *scenemodel.Built {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "basic.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return buildScene(t, data, "basic.scene.yaml")
}

func newSession(t *testing.T, b *scenemodel.Built, o Options) *Session {
	t.Helper()
	s, err := NewSession(b, o)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return s
}

func frame(t *testing.T, s *Session) (*image.RGBA, Stats) {
	t.Helper()
	cam, ok := s.Camera()
	if !ok {
		t.Fatal("scene has no active camera")
	}
	img, st, err := s.Frame(cam)
	if err != nil {
		t.Fatalf("Frame: %v", err)
	}
	return img, st
}

// assertGolden compares got with testdata/golden/<name>.png under the tolerant policy. On a mismatch it writes <name>.got.png and <name>.diff.png next to the golden (gitignored) so the difference can be inspected after the test.
func assertGolden(t *testing.T, name string, got *image.RGBA) {
	t.Helper()
	dir := filepath.Join("testdata", "golden")
	path := filepath.Join(dir, name+".png")
	gotPath, diffPath := filepath.Join(dir, name+".got.png"), filepath.Join(dir, name+".diff.png")
	if *update {
		if err := gametest.WritePNG(path, got); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := gametest.ReadPNG(path)
	if err != nil {
		t.Fatalf("read golden: %v (go test ./internal/render -run %s -update writes it)", err, t.Name())
	}
	want := image.NewRGBA(raw.Bounds())
	for y := raw.Bounds().Min.Y; y < raw.Bounds().Max.Y; y++ {
		for x := raw.Bounds().Min.X; x < raw.Bounds().Max.X; x++ {
			want.Set(x, y, raw.At(x, y))
		}
	}
	bad, ok := Compare(got, want, goldenTol, goldenFrac)
	if ok {
		_ = os.Remove(gotPath)
		_ = os.Remove(diffPath)
		return
	}
	diff, _ := gametest.DiffImage(got, want)
	if err := gametest.WritePNG(gotPath, got); err != nil {
		t.Error(err)
	}
	if err := gametest.WritePNG(diffPath, diff); err != nil {
		t.Error(err)
	}
	t.Fatalf("%s: %d of %d pixels differ by more than %d (limit %.1f%%); wrote %s and %s", name, bad, got.Bounds().Dx()*got.Bounds().Dy(), goldenTol, goldenFrac*100, gotPath, diffPath)
}

func TestGoldens(t *testing.T) {
	b := loadBasic(t)
	for _, tc := range []struct {
		name string
		ss   int
	}{
		{"basic", 1},
		{"ssaa2", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSession(t, b, Options{W: 64, H: 36, SS: tc.ss})
			img, st := frame(t, s)
			if got := img.Bounds(); got != image.Rect(0, 0, 64, 36) {
				t.Fatalf("bounds %v, want 64x36", got)
			}
			if st.Width != 64 || st.Height != 36 || st.SS != tc.ss {
				t.Errorf("stats size %dx%d ss %d", st.Width, st.Height, st.SS)
			}
			if st.VisibleItems == 0 || st.DrawCalls == 0 || st.Triangles == 0 {
				t.Errorf("stats %+v: expected visible items, draw calls and triangles", st)
			}
			for _, id := range []string{"ground", "crate", "ball", "vase"} {
				if !s.Visible(id) {
					t.Errorf("Visible(%q) = false", id)
				}
			}
			if s.Visible("no-such-object") {
				t.Error("Visible of an unknown id = true")
			}
			assertGolden(t, tc.name, img)
		})
	}
}

func TestFrameRepeatsExactly(t *testing.T) {
	s := newSession(t, loadBasic(t), Options{W: 32, H: 18})
	a, _ := frame(t, s)
	b, _ := frame(t, s)
	if ha, hb := PixelHash(a), PixelHash(b); ha != hb {
		t.Fatalf("same frame rendered twice: %s != %s", ha, hb)
	}
}

// TestPosesRenderIndependently poses the scene differently at every frame, as an animation does, and checks that one long-lived device renders each pose exactly as a fresh device does, in order and out of order, so no state of an earlier frame leaks into a later one.
func TestPosesRenderIndependently(t *testing.T) {
	b := loadBasic(t)
	crate, ball := b.Objects["crate"], b.Objects["ball"]
	if crate == nil || ball == nil {
		t.Fatal("basic scene has no crate or ball")
	}
	crateRest, ballRest := crate.Local, ball.Local
	pose := func(i int) {
		c := crateRest
		c.Pos.X += 0.15 * float32(i)
		c.Rot = math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, 0.4*float32(i)).Mul(crateRest.Rot)
		crate.SetLocal(c)
		bl := ballRest
		bl.Pos.Y += 0.1 * float32(i)
		ball.SetLocal(bl)
	}
	fresh := make([]string, 5)
	for i := range fresh {
		pose(i)
		img, _ := frame(t, newSession(t, b, Options{W: 32, H: 18}))
		fresh[i] = PixelHash(img)
	}
	for i := 1; i < len(fresh); i++ {
		if fresh[i] == fresh[i-1] {
			t.Fatalf("poses %d and %d render the same; the test needs every pose to differ", i-1, i)
		}
	}
	for _, order := range [][]int{{0, 1, 2, 3, 4}, {4, 3, 2, 1, 0}} {
		s := newSession(t, b, Options{W: 32, H: 18})
		for _, i := range order {
			pose(i)
			img, _ := frame(t, s)
			if got := PixelHash(img); got != fresh[i] {
				t.Errorf("order %v, pose %d: one session %s, fresh session %s", order, i, got, fresh[i])
			}
		}
	}
}

func TestMSAA(t *testing.T) {
	b := loadBasic(t)
	one := newSession(t, b, Options{W: 64, H: 36, MSAA: 1})
	four := newSession(t, b, Options{W: 64, H: 36, MSAA: 4})
	if one.Options().MSAA != 1 || four.Options().MSAA != 4 {
		t.Fatalf("resolved msaa %d and %d, want 1 and 4", one.Options().MSAA, four.Options().MSAA)
	}
	a, _ := frame(t, one)
	img, st := frame(t, four)
	if st.MSAA != 4 || st.VisibleItems == 0 {
		t.Fatalf("stats %+v: want msaa 4 and visible items", st)
	}
	if PixelHash(a) == PixelHash(img) {
		t.Error("msaa 4 renders the same pixels as msaa 1; the edges should be blended")
	}
	assertGolden(t, "msaa4", img)
}

// TestMSAAFromScene checks that MSAA 0 follows the scene's environment.antialiasing.
func TestMSAAFromScene(t *testing.T) {
	for _, tc := range []struct {
		aa   string
		want int
	}{{"", 1}, {"none", 1}, {"fxaa", 1}, {"msaa2x", 4}, {"msaa4x", 4}} {
		t.Run(tc.aa, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", "basic.scene.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			src := string(data)
			if tc.aa != "" {
				if !strings.Contains(src, "environment:\n") {
					t.Fatal("basic scene has no environment block")
				}
				src = strings.Replace(src, "environment:\n", "environment:\n  antialiasing: "+tc.aa+"\n", 1)
			}
			s := newSession(t, buildScene(t, []byte(src), "basic.scene.yaml"), Options{W: 16, H: 9})
			if got := s.Options().MSAA; got != tc.want {
				t.Errorf("antialiasing %q: msaa %d, want %d", tc.aa, got, tc.want)
			}
		})
	}
}

// awayScene has one box behind a camera that looks down -Z, so frustum culling leaves nothing to draw.
const awayScene = `version: 4
name: Away
environment:
  sky:
    kind: gradient
layers:
  - name: main
    objects:
      - id: cam
        camera:
          fov: 45
          current: true
      - id: sun
        rotX: -0.9
        light:
          kind: directional
          intensity: 3
      - id: box
        posZ: 10
        csg:
          shape: box
          size: [1, 1, 1]
`

func TestEmptyRender(t *testing.T) {
	s := newSession(t, buildScene(t, []byte(awayScene), "away.scene.yaml"), Options{W: 16, H: 9})
	cam, ok := s.Camera()
	if !ok {
		t.Fatal("no camera")
	}
	img, st, err := s.Frame(cam)
	if !errors.Is(err, ErrEmptyRender) {
		t.Fatalf("Frame err = %v, want ErrEmptyRender", err)
	}
	if img == nil || img.Bounds() != image.Rect(0, 0, 16, 9) {
		t.Fatalf("empty frame image %v, want a 16x9 image", img)
	}
	if st.VisibleItems != 0 || st.TotalItems == 0 {
		t.Errorf("stats %+v: want items present but none visible", st)
	}
	if s.Visible("box") {
		t.Error("Visible(box) = true for a box behind the camera")
	}
}

func TestUniform(t *testing.T) {
	c := rgba8(ClearColor)
	if c != (color.RGBA{0x10, 0x14, 0x1c, 0xff}) {
		t.Fatalf("rgba8(ClearColor) = %v", c)
	}
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:], []uint8{c.R, c.G, c.B, c.A})
	}
	if !uniform(img, c) {
		t.Error("an image filled with the clear color is not uniform")
	}
	img.SetRGBA(2, 1, color.RGBA{0x10, 0x14, 0x1d, 0xff})
	if uniform(img, c) {
		t.Error("an image with one different pixel is uniform")
	}
	if !uniform(img.SubImage(image.Rect(0, 0, 2, 2)).(*image.RGBA), c) {
		t.Error("a sub-image of clear pixels is not uniform")
	}
}

func TestDownsample(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	// Left 2x2 block: 0, 1, 2, 2 -> 5/4 rounds to 1. Right block: 255, 254, 254, 254 -> 1017/4 = 254.25 rounds to 254.
	vals := [2][4]uint8{{0, 1, 255, 254}, {2, 2, 254, 254}}
	for y := range 2 {
		for x := range 4 {
			v := vals[y][x]
			src.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	got := downsample(src, 2)
	if got.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("bounds %v", got.Bounds())
	}
	if p := got.RGBAAt(0, 0); p != (color.RGBA{1, 1, 1, 255}) {
		t.Errorf("left block %v, want 1", p)
	}
	if p := got.RGBAAt(1, 0); p != (color.RGBA{254, 254, 254, 255}) {
		t.Errorf("right block %v, want 254", p)
	}
	// 3x3 blocks round to nearest: sum 4 over 9 -> 0.44 -> 0; sum 5 over 9 -> 0.56 -> 1.
	for _, tc := range []struct {
		ones int
		want uint8
	}{{4, 0}, {5, 1}} {
		src := image.NewRGBA(image.Rect(0, 0, 3, 3))
		for i := range tc.ones {
			src.SetRGBA(i%3, i/3, color.RGBA{1, 0, 0, 0})
		}
		if p := downsample(src, 3).RGBAAt(0, 0); p.R != tc.want {
			t.Errorf("3x3 with %d ones: %d, want %d", tc.ones, p.R, tc.want)
		}
	}
	if downsample(src, 1) != src {
		t.Error("downsample by 1 copied the image")
	}
}

func TestNewSessionValidates(t *testing.T) {
	b := loadBasic(t)
	for _, tc := range []struct {
		name string
		o    Options
		want string
	}{
		{"zero size", Options{W: 0, H: 36}, "must be positive"},
		{"negative height", Options{W: 64, H: -1}, "must be positive"},
		{"ss too large", Options{W: 64, H: 36, SS: 4}, "outside 1..3"},
		{"ss negative", Options{W: 64, H: 36, SS: -1}, "outside 1..3"},
		{"internal edge", Options{W: 4097, H: 36, SS: 2}, "exceeds 8192"},
		{"msaa 2", Options{W: 64, H: 36, MSAA: 2}, "not 1 or 4"},
		{"shadow not a power of two", Options{W: 64, H: 36, ShadowRes: 1000}, "not a power of two"},
		{"shadow too large", Options{W: 64, H: 36, ShadowRes: 16384}, "not a power of two in [16, 8192]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := NewSession(b, tc.o)
			if err == nil {
				s.Close()
				t.Fatal("NewSession succeeded")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
	if _, err := NewSession(nil, Options{W: 1, H: 1}); err == nil {
		t.Error("NewSession(nil) succeeded")
	}
	s := newSession(t, b, Options{W: 8, H: 8})
	if o := s.Options(); o.SS != 1 || o.MSAA != 1 {
		t.Errorf("defaults: %+v", o)
	}
}

func TestClosedSession(t *testing.T) {
	s, err := NewSession(loadBasic(t), Options{W: 8, H: 8})
	if err != nil {
		t.Fatal(err)
	}
	cam, _ := s.Camera()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	if _, _, err := s.Frame(cam); err == nil {
		t.Error("Frame on a closed session succeeded")
	}
	if s.Visible("crate") {
		t.Error("Visible on a closed session = true")
	}
}

func TestFrameNilCamera(t *testing.T) {
	s := newSession(t, loadBasic(t), Options{W: 8, H: 8})
	if _, _, err := s.Frame(nil); err == nil {
		t.Error("Frame(nil) succeeded")
	}
}

func TestCompare(t *testing.T) {
	solid := func(w, h int, v uint8) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range img.Pix {
			img.Pix[i] = v
		}
		return img
	}
	base := solid(10, 10, 100)
	off := func(n int, delta uint8) *image.RGBA {
		img := solid(10, 10, 100)
		for i := range n {
			img.Pix[i*4+1] = 100 + delta
		}
		return img
	}
	for _, tc := range []struct {
		name    string
		got     *image.RGBA
		tol     uint8
		frac    float64
		wantBad int
		wantOK  bool
	}{
		{"equal", solid(10, 10, 100), 0, 0, 0, true},
		{"within tolerance", off(50, 3), 3, 0, 0, true},
		{"over tolerance at the limit", off(1, 4), 3, 0.01, 1, true},
		{"over tolerance past the limit", off(2, 4), 3, 0.01, 2, false},
		{"size mismatch", solid(10, 9, 100), 255, 1, 100, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad, ok := Compare(tc.got, base, tc.tol, tc.frac)
			if bad != tc.wantBad || ok != tc.wantOK {
				t.Errorf("Compare = %d, %v; want %d, %v", bad, ok, tc.wantBad, tc.wantOK)
			}
		})
	}
	// Sub-images compare by their own origin.
	big := solid(20, 20, 7)
	sub := big.SubImage(image.Rect(5, 5, 15, 15)).(*image.RGBA)
	if bad, ok := Compare(sub, solid(10, 10, 7), 0, 0); bad != 0 || !ok {
		t.Errorf("sub-image Compare = %d, %v", bad, ok)
	}
}

func TestPixelHash(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	// sha256 of 8 zero bytes.
	if got, want := PixelHash(img), "af5570f5a1810b7af78caf4bc70a660f0df51e42baf91d4de5b2328de0e83dfc"; got != want {
		t.Errorf("PixelHash = %s, want %s", got, want)
	}
	big := image.NewRGBA(image.Rect(0, 0, 4, 4))
	big.SetRGBA(0, 0, color.RGBA{9, 9, 9, 9})
	sub := big.SubImage(image.Rect(1, 1, 3, 2)).(*image.RGBA)
	if PixelHash(sub) != PixelHash(img) {
		t.Error("a zero sub-image with a wider stride hashes differently from a zero image")
	}
	img.SetRGBA(1, 0, color.RGBA{A: 1})
	if PixelHash(sub) == PixelHash(img) {
		t.Error("changing one byte did not change the hash")
	}
}

// TestShadowRes checks that ShadowRes reaches the renderer: the basic scene's shadow changes when its map is 16 texels instead of the default.
func TestShadowRes(t *testing.T) {
	b := loadBasic(t)
	frame := func(res int) string {
		s := newSession(t, b, Options{W: 64, H: 36, ShadowRes: res})
		cam, ok := s.Camera()
		if !ok {
			t.Fatal("no camera")
		}
		img, _, err := s.Frame(cam)
		if err != nil {
			t.Fatal(err)
		}
		return PixelHash(img)
	}
	if frame(0) != frame(512) {
		t.Error("ShadowRes 512 differs from the default")
	}
	if frame(0) == frame(16) {
		t.Error("ShadowRes 16 renders the same as the default 512")
	}
}
