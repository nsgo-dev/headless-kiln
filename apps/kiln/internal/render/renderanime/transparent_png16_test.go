package renderanime

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

const transparentSphereScene = `version: 4
name: TransparentSphere
environment:
  sky:
    kind: gradient
layers:
  - name: main
    objects:
      - id: cam
        posZ: 3
        camera:
          fov: 40
          current: true
      - id: sun
        rotX: -0.8
        light:
          kind: directional
          intensity: 3
      - id: ball
        mesh: sphere
`

const bandingScene = `version: 4
name: banding
environment:
  sky:
    kind: color
    color: '#0b1020'
  ambientIntensity: 0.05
  tonemapping: aces
  exposure: 0.4
layers:
  - name: main
    objects:
      - id: cam
        posZ: 3
        camera:
          fov: 35
          current: true
      - id: key
        rotX: -0.2
        rotY: 1.4
        light:
          kind: directional
          intensity: 2
      - id: ball
        mesh: sphere
`

// TestTransparentBackground covers #19: RGBA alpha 0 corners, opaque center RGB parity, MSAA/SS partial edges with premultiplied invariant r,g,b <= a, determinism, ErrEmptyRender, and fog-volume refusal.
func TestTransparentBackground(t *testing.T) {
	b := buildScene(t, []byte(transparentSphereScene), "transparent.scene.yaml")
	sOpaque := newSession(t, b, rendercore.Options{W: 64, H: 36})
	sTrans := newSession(t, b, rendercore.Options{W: 64, H: 36, Transparent: true})
	imgOpaque, _ := frame(t, sOpaque)
	imgTrans, _ := frame(t, sTrans)

	// Corner pixels must be exact (0,0,0,0).
	for _, pt := range [][2]int{{0, 0}, {63, 0}, {0, 35}, {63, 35}} {
		if got := imgTrans.RGBAAt(pt[0], pt[1]); got != (color.RGBA{0, 0, 0, 0}) {
			t.Errorf("corner (%d,%d) = %v, want (0,0,0,0)", pt[0], pt[1], got)
		}
	}
	// Center pixel on the sphere must be opaque and match non-transparent RGB identically.
	centerO := imgOpaque.RGBAAt(32, 18)
	centerT := imgTrans.RGBAAt(32, 18)
	if centerT.A != 255 {
		t.Fatalf("sphere center alpha = %d, want 255", centerT.A)
	}
	if centerT != centerO {
		t.Errorf("sphere center transparent=%v != opaque=%v", centerT, centerO)
	}

	// Premultiplied invariant r,g,b <= a everywhere.
	for y := range 36 {
		for x := range 64 {
			p := imgTrans.RGBAAt(x, y)
			if p.R > p.A || p.G > p.A || p.B > p.A {
				t.Fatalf("pixel (%d,%d) violates premultiplied invariant: %v", x, y, p)
			}
		}
	}

	// MSAA 4 and SS 2 must yield partial-alpha edges and straight-alpha PNG roundtrip consistency.
	for _, tc := range []struct {
		name string
		opts rendercore.Options
	}{
		{"msaa4", rendercore.Options{W: 64, H: 36, MSAA: 4, Transparent: true}},
		{"ss2", rendercore.Options{W: 64, H: 36, SS: 2, Transparent: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSession(t, b, tc.opts)
			img, _ := frame(t, s)
			partial := 0
			for y := range 36 {
				for x := range 64 {
					p := img.RGBAAt(x, y)
					if p.R > p.A || p.G > p.A || p.B > p.A {
						t.Fatalf("pixel (%d,%d) violates premultiplied invariant: %v", x, y, p)
					}
					if p.A > 0 && p.A < 255 {
						partial++
					}
				}
			}
			if partial == 0 {
				t.Errorf("%s produced no partial-alpha silhouette pixels", tc.name)
			}
			// Round-trip through PNG (straight alpha NRGBA) and verify premultiplied re-encode matches within 1.
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				t.Fatal(err)
			}
			dec, err := png.Decode(&buf)
			if err != nil {
				t.Fatal(err)
			}
			for y := range 36 {
				for x := range 64 {
					want := img.RGBAAt(x, y)
					got := color.RGBAModel.Convert(dec.At(x, y)).(color.RGBA)
					if absDiff8(want.R, got.R) > 1 || absDiff8(want.G, got.G) > 1 || absDiff8(want.B, got.B) > 1 || absDiff8(want.A, got.A) > 1 {
						t.Fatalf("(%d,%d) PNG roundtrip got %v, want %v", x, y, got, want)
					}
				}
			}
		})
	}

	// Determinism.
	imgTrans2, _ := frame(t, sTrans)
	if PixelHash(imgTrans) != PixelHash(imgTrans2) {
		t.Error("transparent render is not deterministic")
	}
	assertGolden(t, "transparent", imgTrans)

	// Empty render under -transparent still triggers ErrEmptyRender.
	sEmpty := newSession(t, buildScene(t, []byte(awayScene), "away.scene.yaml"), rendercore.Options{W: 16, H: 9, Transparent: true})
	cam, _ := sEmpty.Camera()
	if _, _, err := sEmpty.Frame(cam); !errors.Is(err, rendercore.ErrEmptyRender) {
		t.Errorf("empty transparent frame err = %v, want ErrEmptyRender", err)
	}

	// Fog volume scene refuses -transparent.
	bFog := buildScene(t, []byte(fogShaftsScene), "shafts.scene.yaml")
	if s, err := NewSession(bFog, rendercore.Options{W: 16, H: 9, Transparent: true}); err == nil {
		s.Close()
		t.Error("NewSession accepted Transparent with fog volumes")
	}
}

// TestPNG16ParityBandingAndGolden covers #25: 16-bit PNG encoding (bit depth 16), MSAA 1 parity with png, MSAA 4 interior parity, banding reduction (>= 4x distinct 16-bit values), background exactness, determinism, and 16-bit golden.
func TestPNG16ParityBandingAndGolden(t *testing.T) {
	b := loadBasic(t)

	// Parity at MSAA 1 for SS 1 and SS 2.
	for _, ss := range []int{1, 2} {
		s8 := newSession(t, b, rendercore.Options{W: 64, H: 36, SS: ss, MSAA: 1, Format: rendercore.FormatPNG})
		s16 := newSession(t, b, rendercore.Options{W: 64, H: 36, SS: ss, MSAA: 1, Format: rendercore.FormatPNG16})
		cam8, _ := s8.Camera()
		cam16, _ := s16.Camera()
		img8, _, err := s8.Frame(cam8)
		if err != nil {
			t.Fatal(err)
		}
		img16, _, _, err := s16.Frame16(cam16)
		if err != nil {
			t.Fatal(err)
		}
		within1 := 0
		total := 64 * 36
		for y := range 36 {
			for x := range 64 {
				p8 := img8.RGBAAt(x, y)
				p16 := img16.RGBA64At(x, y)
				dr := absDiff8(uint8(p16.R>>8), p8.R)
				dg := absDiff8(uint8(p16.G>>8), p8.G)
				db := absDiff8(uint8(p16.B>>8), p8.B)
				da := absDiff8(uint8(p16.A>>8), p8.A)
				m := max(dr, dg, db, da)
				if m > 2 {
					t.Errorf("ss=%d (%d,%d): png16>>8=(%d,%d,%d,%d) vs png8=%v (diff %d > 2)", ss, x, y, p16.R>>8, p16.G>>8, p16.B>>8, p16.A>>8, p8, m)
				}
				if m <= 1 {
					within1++
				}
			}
		}
		if float64(within1)/float64(total) < 0.999 {
			t.Errorf("ss=%d: only %d/%d pixels within 1 channel step", ss, within1, total)
		}
		if ss == 1 {
			// Determinism.
			img16b, _, _, err := s16.Frame16(cam16)
			if err != nil {
				t.Fatal(err)
			}
			if PixelHash64(img16) != PixelHash64(img16b) {
				t.Error("png16 is not deterministic")
			}
			// Verify encoded PNG header has bit depth 16 (colorType 2 RGB16 for opaque or 6 RGBA16 for alpha).
			var buf bytes.Buffer
			if err := png.Encode(&buf, img16); err != nil {
				t.Fatal(err)
			}
			raw := buf.Bytes()
			// PNG signature (8) + IHDR length (4) + "IHDR" (4) + width (4) + height (4) + bitDepth (1) + colorType (1)
			if len(raw) < 26 || raw[24] != 16 || (raw[25] != 2 && raw[25] != 6) {
				t.Errorf("PNG IHDR bitDepth=%d colorType=%d, want 16 and 2 or 6", raw[24], raw[25])
			}
			assertGolden16(t, "basic16", img16)
		}
	}

	// Parity at MSAA 4 on interior (uniform 3x3 neighbourhood) pixels.
	sM8 := newSession(t, b, rendercore.Options{W: 64, H: 36, MSAA: 4, Format: rendercore.FormatPNG})
	sM16 := newSession(t, b, rendercore.Options{W: 64, H: 36, MSAA: 4, Format: rendercore.FormatPNG16})
	cm8, _ := sM8.Camera()
	cm16, _ := sM16.Camera()
	m8, _, err := sM8.Frame(cm8)
	if err != nil {
		t.Fatal(err)
	}
	m16, _, _, err := sM16.Frame16(cm16)
	if err != nil {
		t.Fatal(err)
	}
	interior, interiorOK := 0, 0
	for y := 1; y < 35; y++ {
		for x := 1; x < 63; x++ {
			c := m8.RGBAAt(x, y)
			uniform3x3 := true
			for dy := -1; dy <= 1 && uniform3x3; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if m8.RGBAAt(x+dx, y+dy) != c {
						uniform3x3 = false
						break
					}
				}
			}
			if !uniform3x3 {
				continue
			}
			interior++
			p16 := m16.RGBA64At(x, y)
			d := max(
				absDiff8(uint8(p16.R>>8), c.R),
				absDiff8(uint8(p16.G>>8), c.G),
				absDiff8(uint8(p16.B>>8), c.B),
			)
			if d <= 1 {
				interiorOK++
			}
			if d > 2 {
				t.Errorf("msaa4 interior (%d,%d): diff %d > 2", x, y, d)
			}
		}
	}
	if interior == 0 || float64(interiorOK)/float64(interior) < 0.999 {
		t.Errorf("msaa4 interior parity: %d/%d within 1", interiorOK, interior)
	}

	// Banding check on repro scene: distinct 16-bit values in shaded sphere >= 4x distinct 8-bit values.
	bBand := buildScene(t, []byte(bandingScene), "banding.scene.yaml")
	sB8 := newSession(t, bBand, rendercore.Options{W: 128, H: 128, MSAA: 1, Format: rendercore.FormatPNG})
	sB16 := newSession(t, bBand, rendercore.Options{W: 128, H: 128, MSAA: 1, Format: rendercore.FormatPNG16})
	c8, _ := sB8.Camera()
	c16, _ := sB16.Camera()
	bImg8, _, err := sB8.Frame(c8)
	if err != nil {
		t.Fatal(err)
	}
	bImg16, _, _, err := sB16.Frame16(c16)
	if err != nil {
		t.Fatal(err)
	}
	vals8 := map[uint8]bool{}
	vals16 := map[uint16]bool{}
	for y := range 128 {
		for x := range 128 {
			vals8[bImg8.RGBAAt(x, y).R] = true
			vals16[bImg16.RGBA64At(x, y).R] = true
		}
	}
	if len(vals16) < 4*len(vals8) {
		t.Errorf("banding check: %d distinct 16-bit R values vs %d distinct 8-bit values (want >= 4x)", len(vals16), len(vals8))
	}

	// Background exactness for sky.kind: color (rounded 16-bit -> 8-bit matches SkyClearColor exactly).
	bg8 := bImg8.RGBAAt(0, 0)
	bg16 := bImg16.RGBA64At(0, 0)
	to8 := func(v uint16) uint8 { return uint8((uint32(v) + 128) / 257) }
	if to8(bg16.R) != bg8.R || to8(bg16.G) != bg8.G || to8(bg16.B) != bg8.B {
		t.Errorf("color sky background rounded(png16)=(%d,%d,%d) != png8=%v", to8(bg16.R), to8(bg16.G), to8(bg16.B), bg8)
	}

	// Background exactness for a scene with no sky (corner pixel matches ClearColor exactly after >> 8).
	noSky := `version: 4
name: NoSky
layers:
  - name: main
    objects:
      - id: cam
        posZ: 3
        camera:
          current: true
      - id: sun
        rotX: -0.8
        light:
          kind: directional
      - id: ball
        mesh: sphere
`
	bNoSky := buildScene(t, []byte(noSky), "nosky.scene.yaml")
	sN8 := newSession(t, bNoSky, rendercore.Options{W: 32, H: 18, Format: rendercore.FormatPNG})
	sN16 := newSession(t, bNoSky, rendercore.Options{W: 32, H: 18, Format: rendercore.FormatPNG16})
	cn8, _ := sN8.Camera()
	cn16, _ := sN16.Camera()
	nImg8, _, err := sN8.Frame(cn8)
	if err != nil {
		t.Fatal(err)
	}
	nImg16, _, _, err := sN16.Frame16(cn16)
	if err != nil {
		t.Fatal(err)
	}
	nb8 := nImg8.RGBAAt(0, 0)
	nb16 := nImg16.RGBA64At(0, 0)
	if uint8(nb16.R>>8) != nb8.R || uint8(nb16.G>>8) != nb8.G || uint8(nb16.B>>8) != nb8.B {
		t.Errorf("no-sky background png16>>8=(%d,%d,%d) != png8=%v", nb16.R>>8, nb16.G>>8, nb16.B>>8, nb8)
	}
}

func assertGolden16(t *testing.T, name string, got *image.RGBA64) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name+".png")
	if *update {
		var buf bytes.Buffer
		if err := png.Encode(&buf, got); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("%v (go test ./internal/render -run %s -update writes it)", err, t.Name())
	}
	defer f.Close()
	wantImg, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	want64, ok := wantImg.(*image.RGBA64)
	if !ok {
		t.Fatalf("golden %s decoded as %T, want *image.RGBA64", path, wantImg)
	}
	// Compare with channel tolerance scaled to 16-bit (3 * 257 = 771) and max 0.5% pixels off.
	b := got.Bounds()
	if want64.Bounds() != b {
		t.Fatalf("bounds %v != %v", b, want64.Bounds())
	}
	tol := 3 * 257
	off := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			g, w := got.RGBA64At(x, y), want64.RGBA64At(x, y)
			if absDiff16(g.R, w.R) > tol || absDiff16(g.G, w.G) > tol || absDiff16(g.B, w.B) > tol || absDiff16(g.A, w.A) > tol {
				off++
			}
		}
	}
	total := b.Dx() * b.Dy()
	if float64(off)/float64(total) > gametest.GoldenTolerance(goldenTolerance).MaxRatio {
		t.Errorf("png16 golden %s: %d/%d pixels exceed tolerance", name, off, total)
	}
	_ = binary.BigEndian
	_ = math.Abs
}

func absDiff8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func absDiff16(a, b uint16) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
