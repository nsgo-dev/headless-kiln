package rotsprite

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// shipPalette colours the test ship: an outline, two blues, a white canopy, red engines, a yellow flame and a half-transparent glow.
var shipPalette = map[byte]color.NRGBA{
	'o': {R: 24, G: 20, B: 37, A: 255},
	'b': {R: 44, G: 110, B: 220, A: 255},
	'd': {R: 26, G: 58, B: 140, A: 255},
	'w': {R: 240, G: 246, B: 255, A: 255},
	'r': {R: 200, G: 40, B: 50, A: 255},
	'y': {R: 255, G: 210, B: 60, A: 255},
	'g': {R: 255, G: 160, B: 40, A: 128},
}

var shipRows = []string{
	"................",
	"..oo............",
	".obbo...........",
	".obddoo.........",
	"..obbbbooo......",
	"..obbbbbbboo....",
	"gyorrbbwwwbbo...",
	"yyorrbbwwwwbbo..",
	"yyorrbbwwwwbbo..",
	"gyorrbbwwwbbo...",
	"..obbbbbbboo....",
	"..obbbbooo......",
	".obddoo.........",
	".obbo...........",
	"..oo............",
	"................",
}

// drawRows paints rows of palette letters; any other letter is transparent with junk RGB, which must not leak into the result.
func drawRows(rows []string, pal map[byte]color.NRGBA) *image.NRGBA {
	w := 0
	for _, r := range rows {
		w = max(w, len(r))
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, len(rows)))
	for y, r := range rows {
		for x := 0; x < w; x++ {
			c := color.NRGBA{R: 90, G: 7, B: 200, A: 0}
			if x < len(r) {
				if p, ok := pal[r[x]]; ok {
					c = p
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func ship() *image.NRGBA { return drawRows(shipRows, shipPalette) }

// colours is the set of an image's colours, every fully transparent pixel counted as transparent black.
func colours(img *image.NRGBA) map[color.NRGBA]bool {
	set := map[color.NRGBA]bool{}
	for i := 0; i < len(img.Pix); i += 4 {
		c := color.NRGBA{R: img.Pix[i], G: img.Pix[i+1], B: img.Pix[i+2], A: img.Pix[i+3]}
		if c.A == 0 {
			c = color.NRGBA{}
		}
		set[c] = true
	}
	return set
}

func newRotator(t *testing.T, img image.Image, o Options) *Rotator {
	t.Helper()
	r, err := New(img, o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func turned(t *testing.T, img image.Image, p Pivot, deg float64) *image.NRGBA {
	t.Helper()
	r := newRotator(t, img, Options{})
	return r.Rotate(p, deg, r.Bounds(p, deg))
}

func letters(img *image.NRGBA, names map[color.NRGBA]byte) []string {
	var rows []string
	for y := 0; y < img.Rect.Dy(); y++ {
		var b strings.Builder
		for x := 0; x < img.Rect.Dx(); x++ {
			c := img.NRGBAAt(x, y)
			if c.A == 0 {
				c = color.NRGBA{}
			}
			n, ok := names[c]
			if !ok {
				n = '?'
			}
			b.WriteByte(n)
		}
		rows = append(rows, b.String())
	}
	return rows
}

var (
	xColour = color.NRGBA{R: 200, A: 255}
	twoPal  = map[byte]color.NRGBA{'X': xColour, '.': {G: 200, A: 255}}
	twoName = map[color.NRGBA]byte{xColour: 'X', {G: 200, A: 255}: '.'}
)

func TestScale2xPatterns(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   []string
		want []string
	}{
		{"one pixel", []string{"X"}, []string{"XX", "XX"}},
		// Straight edges and flat areas stay as nearest-neighbour doubling would.
		{"vertical edge", []string{"X..", "X.."}, []string{"XX....", "XX....", "XX....", "XX...."}},
		{"horizontal edge", []string{"XX", ".."}, []string{"XXXX", "XXXX", "....", "...."}},
		// A diagonal checker becomes a thin staircase: each corner joins the two neighbours that match it.
		{"diagonal", []string{"X.", ".X"}, []string{"XX..", "X.X.", ".X.X", "..XX"}},
		// A single-pixel diagonal line keeps its middle pixel square and fills the steps beside it.
		{"line", []string{"X..", ".X.", "..X"}, []string{"XX....", "X.X...", ".XXX..", "..XXX.", "...X.X", "....XX"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := letters(Scale2x(drawRows(tc.in, twoPal), Options{}), twoName)
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("Scale2x(%q) =\n%s\nwant\n%s", tc.in, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

func TestScale2xColours(t *testing.T) {
	near := color.NRGBA{R: 203, G: 2, A: 255}
	pal := map[byte]color.NRGBA{'X': xColour, 'Y': near, '.': {G: 200, A: 255}}
	names := map[color.NRGBA]byte{xColour: 'X', near: 'Y', {G: 200, A: 255}: '.'}
	in := drawRows([]string{"X.", ".Y"}, pal)
	// Exactly compared, X and Y differ, so no corner of the background joins them.
	if got := strings.Join(letters(Scale2x(in, Options{}), names), "|"); got != "XX..|X...|...Y|..YY" {
		t.Errorf("exact: %s", got)
	}
	// Within the tolerance they match and the diagonal forms, each corner keeping a colour the sprite has.
	if got := strings.Join(letters(Scale2x(in, Options{Tolerance: 3}), names), "|"); got != "XX..|X.X.|.Y.Y|..YY" {
		t.Errorf("tolerance 3: %s", got)
	}

	// Fully transparent pixels are one colour whatever their RGB; half-transparent ones only match themselves, tolerance or not.
	o := Options{Tolerance: 10}
	if !o.same(pack(color.NRGBA{R: 1, A: 0}), pack(color.NRGBA{B: 9, A: 0})) {
		t.Error("two transparent pixels differ")
	}
	if o.same(pack(color.NRGBA{R: 255, A: 128}), pack(color.NRGBA{R: 254, A: 128})) {
		t.Error("half-transparent pixels matched within the tolerance")
	}
	if o.same(pack(color.NRGBA{R: 255, A: 255}), pack(color.NRGBA{R: 255, A: 250})) {
		t.Error("an opaque pixel matched a translucent one")
	}
	if !o.same(pack(color.NRGBA{R: 255, A: 255}), pack(color.NRGBA{R: 250, G: 4, A: 255})) {
		t.Error("opaque pixels within the tolerance differ")
	}
}

// transpose turns img by q quarter turns counter-clockwise, pixel by pixel.
func transpose(img *image.NRGBA, q int) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	ow, oh := w, h
	if q%2 == 1 {
		ow, oh = h, w
	}
	out := image.NewNRGBA(image.Rect(0, 0, ow, oh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var u, v int
			switch q {
			case 0:
				u, v = x, y
			case 1:
				u, v = y, w-1-x
			case 2:
				u, v = w-1-x, h-1-y
			case 3:
				u, v = h-1-y, x
			}
			c := img.NRGBAAt(x, y)
			if c.A == 0 {
				c = color.NRGBA{}
			}
			out.SetNRGBA(u, v, c)
		}
	}
	return out
}

func TestQuarterTurnsAreTransposes(t *testing.T) {
	src := drawRows([]string{"oobw", "rgyd", ".bbo"}, shipPalette)
	for _, tc := range []struct {
		deg float64
		q   int
	}{{0, 0}, {90, 1}, {180, 2}, {270, 3}, {-90, 3}, {450, 1}, {360, 0}, {-180, 2}} {
		for _, p := range []Pivot{Center(4, 3), {X: 0, Y: 0}, {X: 1.5, Y: 7}} {
			got := turned(t, src, p, tc.deg)
			if want := transpose(src, tc.q); !bytes.Equal(got.Pix, want.Pix) || got.Rect != want.Rect {
				t.Errorf("%g degrees about %v: got\n%v\nwant\n%v", tc.deg, p, got.Pix, want.Pix)
			}
		}
	}
	// The turned sprite lies where the turn puts it: a quarter turn counter-clockwise about the top left corner lifts the sprite above it.
	r := newRotator(t, src, Options{})
	if b := r.Bounds(Pivot{}, 90); b != image.Rect(0, -4, 3, 0) {
		t.Errorf("bounds of 90 degrees about 0,0 = %v", b)
	}
	if b := r.Bounds(Pivot{}, 180); b != image.Rect(-4, -3, 0, 0) {
		t.Errorf("bounds of 180 degrees about 0,0 = %v", b)
	}
}

func TestFullTurnReturnsTheOriginal(t *testing.T) {
	src := ship()
	want := transpose(src, 0)
	for _, deg := range []float64{360, -360, 720} {
		r := newRotator(t, src, Options{})
		p := Center(16, 16)
		if b := r.Bounds(p, deg); b != src.Rect {
			t.Errorf("%g degrees: bounds %v", deg, b)
		}
		if got := r.Rotate(p, deg, src.Rect); !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("%g degrees changed the sprite", deg)
		}
	}
	// Turning by 4 x 90 degrees, one step at a time, also comes back.
	img := src
	for range 4 {
		img = turned(t, img, Center(img.Rect.Dx(), img.Rect.Dy()), 90)
	}
	if !bytes.Equal(img.Pix, want.Pix) {
		t.Error("four quarter turns changed the sprite")
	}
}

func TestPaletteIsKept(t *testing.T) {
	src := ship()
	in := colours(src)
	in[color.NRGBA{}] = true // the background beyond the turned sprite
	r := newRotator(t, src, Options{})
	for deg := -180.0; deg <= 180; deg += 7.5 {
		for _, p := range []Pivot{Center(16, 16), {X: 3, Y: 12.25}} {
			got := r.Rotate(p, deg, r.Bounds(p, deg))
			for c := range colours(got) {
				if !in[c] {
					t.Fatalf("%g degrees about %v made colour %v", deg, p, c)
				}
			}
			for i := 3; i < len(got.Pix); i += 4 {
				if got.Pix[i] == 0 && (got.Pix[i-3]|got.Pix[i-2]|got.Pix[i-1]) != 0 {
					t.Fatalf("%g degrees: a transparent pixel kept RGB", deg)
				}
			}
		}
	}
	// With a tolerance the colours still all come from the sprite.
	rt := newRotator(t, src, Options{Tolerance: 40})
	got := rt.Rotate(Center(16, 16), 33.3, rt.Bounds(Center(16, 16), 33.3))
	for c := range colours(got) {
		if !in[c] {
			t.Fatalf("tolerance 40 made colour %v", c)
		}
	}
}

func TestAlphaIsKept(t *testing.T) {
	// The half-transparent glow is a colour of its own: it survives the turn unblended, and the opaque body is never made translucent.
	src := ship()
	glow := shipPalette['g']
	for _, deg := range []float64{15, 30, 45, 60} {
		got := turned(t, src, Center(16, 16), deg)
		seen := false
		for i := 0; i < len(got.Pix); i += 4 {
			a := got.Pix[i+3]
			switch {
			case a == glow.A:
				seen = seen || color.NRGBA{R: got.Pix[i], G: got.Pix[i+1], B: got.Pix[i+2], A: a} == glow
			case a != 0 && a != 255:
				t.Fatalf("%g degrees: alpha %d", deg, a)
			}
		}
		if !seen {
			t.Errorf("%g degrees lost the half-transparent glow", deg)
		}
	}
}

func TestPivotStaysPut(t *testing.T) {
	// A marker pixel at the pivot stays on its canvas pixel through any turn, and the body turns around it.
	body := color.NRGBA{R: 50, G: 160, B: 70, A: 255}
	mark := color.NRGBA{R: 250, G: 240, B: 20, A: 255}
	rows := []string{
		".......",
		".bbbbb.",
		".bbbbb.",
		".bbbbb.",
		".bmbbb.",
		".bbbbb.",
		".......",
	}
	src := drawRows(rows, map[byte]color.NRGBA{'b': body, 'm': mark})
	p := Pivot{X: 2.5, Y: 4.5}
	r := newRotator(t, src, Options{})
	for deg := 0.0; deg < 360; deg += 15 {
		cell := r.Bounds(p, deg)
		got := r.Rotate(p, deg, cell)
		if c := got.NRGBAAt(2-cell.Min.X, 4-cell.Min.Y); c != mark {
			t.Errorf("%g degrees: the pivot pixel is %v", deg, c)
		}
		n := 0
		for i := 0; i < len(got.Pix); i += 4 {
			if got.Pix[i] == mark.R && got.Pix[i+3] == 255 {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%g degrees: %d marker pixels", deg, n)
		}
	}
	// The canvas grows to hold the whole turn, which about an off-centre pivot is not centred on the sprite.
	if b := r.Bounds(p, 45); b.Min.X >= 0 || b.Min.Y >= 0 || b.Max.X <= 7 || b.Max.Y <= 7 {
		t.Errorf("bounds of 45 degrees = %v", b)
	}
	// A fixed cell crops the turn to it, pixel for pixel the same as the grown canvas.
	full, cell := r.Rotate(p, 30, r.Bounds(p, 30)), r.Bounds(p, 30)
	crop := r.Rotate(p, 30, src.Rect)
	for y := 0; y < 7; y++ {
		for x := 0; x < 7; x++ {
			if crop.NRGBAAt(x, y) != full.NRGBAAt(x-cell.Min.X, y-cell.Min.Y) {
				t.Fatalf("cropped pixel %d,%d differs", x, y)
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	a := turned(t, ship(), Center(16, 16), 22.5)
	b := turned(t, ship(), Center(16, 16), 22.5)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Error("two runs differ")
	}
}

func TestLimits(t *testing.T) {
	if _, err := New(image.NewNRGBA(image.Rect(0, 0, MaxSide+1, 1)), Options{}); err == nil {
		t.Error("an image over MaxSide was accepted")
	}
	if _, err := New(image.NewNRGBA(image.Rect(0, 0, 0, 0)), Options{}); err == nil {
		t.Error("an empty image was accepted")
	}
	if _, err := New(ship(), Options{Tolerance: 256}); err == nil {
		t.Error("tolerance 256 was accepted")
	}
}

func TestGolden(t *testing.T) {
	src := ship()
	r := newRotator(t, src, Options{})
	p := Center(16, 16)
	cell := r.Bounds(p, 30).Union(r.Bounds(p, 45))
	strip := image.NewNRGBA(image.Rect(0, 0, cell.Dx()*2, cell.Dy()))
	for i, deg := range []float64{30, 45} {
		frame := r.Rotate(p, deg, cell)
		draw.Draw(strip, image.Rect(i*cell.Dx(), 0, (i+1)*cell.Dx(), cell.Dy()), frame, image.Point{}, draw.Src)
	}
	if w, h := strip.Rect.Dx(), strip.Rect.Dy(); w > 64 || h > 36 {
		t.Fatalf("golden is %dx%d, over 64x36", w, h)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "ship-30-45.png"), strip, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
