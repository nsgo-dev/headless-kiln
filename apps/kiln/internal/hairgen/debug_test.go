package hairgen

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func readPNG(t *testing.T, p string) image.Image {
	f, err := os.Open(p)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func writeOverlay(t *testing.T, v *view, mask []bool, path string) {
	out := image.NewRGBA(image.Rect(0, 0, v.w, v.h))
	for i, c := range v.px {
		r, g, b := c[0], c[1], c[2]
		if mask[i] {
			r, g, b = 0.5*r+0.5, 0.5*g, 0.5*b
		}
		out.Set(i%v.w, i/v.w, color.RGBA{uint8(255 * r), uint8(255 * g), uint8(255 * b), 255})
	}
	f, _ := os.Create(path)
	defer f.Close()
	png.Encode(f, out)
}

func TestDebugMasks(t *testing.T) {
	dir := os.Getenv("HAIR_DEBUG")
	if dir == "" {
		t.Skip("HAIR_DEBUG unset")
	}
	src := filepath.Join(os.Getenv("HOME"), "screenshots/design/tide-healer-v2")
	f := newView(readPNG(t, filepath.Join(src, "front2.png")))
	b := newView(readPNG(t, filepath.Join(src, "back.png")))
	H := b.bottom - b.top
	collar := b.collarColor(b.top+0.17*H, b.top+0.26*H)
	t.Logf("collar %v fig front %v %v %v back %v %v %v", collar, f.top, f.bottom, f.cx, b.top, b.bottom, b.cx)
	if err := f.readHair(f.top+0.3*H, collar); err != nil {
		t.Fatal(err)
	}
	if err := b.readHair(b.top+0.3*H, collar); err != nil {
		t.Fatal(err)
	}
	writeOverlay(t, f, f.hair, filepath.Join(dir, "front-hair.png"))
	writeOverlay(t, b, b.hair, filepath.Join(dir, "back-hair.png"))
}
