package mediacore

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"math"
	"testing"
)

// dusk is a soft gradient a GIF palette cuts into bands, with a square that has moved to at.
func dusk(w, h, at int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			t := float64(x+y) / float64(w+h-2)
			img.SetRGBA(x, y, color.RGBA{uint8(190 + 30*t), uint8(178 + 31*t), uint8(160 + 29*t), 0xff})
		}
	}
	for y := 4; y < 14; y++ {
		for x := at; x < at+10; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(20 * (x - at)), uint8(15 * y), 180, 0xff})
		}
	}
	return img
}

func TestBlueNoiseIsEven(t *testing.T) {
	rank := blueNoise()
	seen := make([]bool, ditherArea)
	for _, r := range rank {
		if seen[r] {
			t.Fatalf("the pattern holds %d twice", r)
		}
		seen[r] = true
	}
	// An eighth of the pixels lie farther apart than chance puts them, across the borders too.
	const n = ditherSide
	for i, r := range rank {
		if r >= ditherArea/8 {
			continue
		}
		for _, d := range [][2]int{{1, 0}, {0, 1}} {
			if rank[(i/n+d[1])%n*n+(i%n+d[0])%n] < ditherArea/8 {
				t.Fatalf("two of the first eighth of the pattern touch at %d,%d", i%n, i/n)
			}
		}
	}
}

// TestDitheredGIFKeepsStillPixelsStill plays a dithered animation back: the gradient behind the moving square reads as smooth as it is, and no pixel of it changes from frame to frame.
func TestDitheredGIFKeepsStillPixelsStill(t *testing.T) {
	const w, h = 160, 96
	frames := []*image.RGBA{dusk(w, h, 10), dusk(w, h, 24), dusk(w, h, 38)}
	encode := func(f func() error, buf *bytes.Buffer) []*image.RGBA {
		if err := f(); err != nil {
			t.Fatal(err)
		}
		g, err := gif.DecodeAll(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		return composite(g)
	}
	var plain, soft, again bytes.Buffer
	delays := GIFDelays(len(frames), 12)
	flat := encode(func() error { return EncodeGIFDelays(&plain, frames, delays, true, clearColor) }, &plain)
	got := encode(func() error { return EncodeDitheredGIF(&soft, frames, delays, true, clearColor) }, &soft)
	encode(func() error { return EncodeDitheredGIF(&again, frames, delays, true, clearColor) }, &again)
	if !bytes.Equal(soft.Bytes(), again.Bytes()) {
		t.Error("two dithered encodings of the same frames differ")
	}
	for y := 20; y < h; y++ {
		for x := range w {
			if a, b := got[0].RGBAAt(x, y), got[2].RGBAAt(x, y); a != b {
				t.Fatalf("the still pixel %d,%d goes from %v to %v", x, y, a, b)
			}
		}
	}
	// Averaged over 8x8 pixels, as an eye does from afar, the dithered gradient follows the frame more closely than flat colours do.
	miss := func(img *image.RGBA) float64 {
		sum := 0.0
		for y := 24; y+8 <= h; y += 8 {
			for x := 0; x+8 <= w; x += 8 {
				d := 0
				for i := range 64 {
					d += int(img.RGBAAt(x+i%8, y+i/8).G) - int(frames[0].RGBAAt(x+i%8, y+i/8).G)
				}
				sum += math.Abs(float64(d)) / 64
			}
		}
		return sum
	}
	if a, b := miss(got[0]), miss(flat[0]); a > 0.6*b {
		t.Errorf("the dithered gradient misses by %.2f, the flat one by %.2f", a, b)
	}
}

// TestDitheredGIFKeepsExactColours checks that a colour the palette holds stays flat.
func TestDitheredGIFKeepsExactColours(t *testing.T) {
	var buf bytes.Buffer
	frames := []*image.RGBA{movingSquare(0), movingSquare(1)}
	if err := EncodeDitheredGIF(&buf, frames, GIFDelays(2, 10), true, clearColor); err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(&buf)
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range composite(g) {
		if !bytes.Equal(got.Pix, frames[i].Pix) {
			t.Errorf("frame %d does not play back exactly", i+1)
		}
	}
}

// TestDitherLeavesNoSpecks checks that a colour between two close palette colours is mixed from them, and one between two that lie far apart is not, for a few bright pixels among dark ones read as specks.
func TestDitherLeavesNoSpecks(t *testing.T) {
	d := newDitherer(color.Palette{color.RGBA{40, 44, 90, 255}, color.RGBA{56, 62, 110, 255}, color.RGBA{230, 235, 250, 255}})
	if m := d.mix(48, 53, 100); m.a != 0 || m.b != 1 || m.part < ditherArea/3 || m.part > ditherArea*2/3 {
		t.Errorf("the middle of two close colours is mixed as %+v, want half of each", m)
	}
	for _, c := range [][3]int{{80, 88, 135}, {100, 105, 145}, {200, 205, 228}} {
		if m := d.mix(c[0], c[1], c[2]); m.part > 0 && m.b == 2 {
			t.Errorf("%v is %d of %d parts of the far brighter colour", c, m.part, ditherArea)
		}
	}
}
