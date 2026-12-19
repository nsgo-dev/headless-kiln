package mediaappicon

import (
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // -bg images may be JPEG
	_ "image/png"
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// BackgroundKind is what a Background fills with.
type BackgroundKind string

// Background kinds.
const (
	None     BackgroundKind = "none"
	Solid    BackgroundKind = "solid"
	Gradient BackgroundKind = "gradient"
	Picture  BackgroundKind = "image"
)

// Background is what the opaque layers are filled with: nothing, a colour, a top-to-bottom gradient or an image cropped to cover.
type Background struct {
	Kind        BackgroundKind
	Top, Bottom color.RGBA
	img         *image.RGBA
}

// ParseBackground reads -bg: none, a #rrggbb colour, two colours #top,#bottom for a vertical gradient, or the path of a PNG or JPEG image.
func ParseBackground(spec string) (Background, error) {
	s := strings.TrimSpace(spec)
	switch strings.ToLower(s) {
	case "", "none", "transparent":
		return Background{Kind: None}, nil
	}
	if top, bottom, ok := strings.Cut(s, ","); ok {
		t, err := parseHex(top)
		if err != nil {
			return Background{}, err
		}
		b, err := parseHex(bottom)
		if err != nil {
			return Background{}, err
		}
		return Background{Kind: Gradient, Top: t, Bottom: b}, nil
	}
	if strings.HasPrefix(s, "#") {
		c, err := parseHex(s)
		if err != nil {
			return Background{}, err
		}
		return Background{Kind: Solid, Top: c, Bottom: c}, nil
	}
	f, err := os.Open(s)
	if err != nil {
		return Background{}, fmt.Errorf("none, #rrggbb, #top,#bottom or an image file: %w", err)
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return Background{}, fmt.Errorf("%s: %w", s, err)
	}
	b := src.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Rect, src, b.Min, draw.Src)
	return Background{Kind: Picture, img: rgba}, nil
}

func parseHex(s string) (color.RGBA, error) {
	s = strings.TrimSpace(s)
	v, err := hex.DecodeString(strings.TrimPrefix(s, "#"))
	if !strings.HasPrefix(s, "#") || err != nil || len(v) != 3 {
		return color.RGBA{}, fmt.Errorf("%q is not a #rrggbb colour", s)
	}
	return color.RGBA{R: v[0], G: v[1], B: v[2], A: 255}, nil
}

// Fill is the background on a w×h canvas, transparent when there is none.
func (bg Background) Fill(w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	switch bg.Kind {
	case Solid, Gradient:
		for y := range h {
			t := (float64(y) + 0.5) / float64(h)
			c := [4]uint8{lerp8(bg.Top.R, bg.Bottom.R, t), lerp8(bg.Top.G, bg.Bottom.G, t), lerp8(bg.Top.B, bg.Bottom.B, t), 255}
			row := out.Pix[out.PixOffset(0, y):out.PixOffset(0, y+1)]
			for x := 0; x < len(row); x += 4 {
				copy(row[x:x+4], c[:])
			}
		}
	case Picture:
		// Crop the image's centre to the canvas's aspect, then scale it to cover.
		sw, sh := bg.img.Rect.Dx(), bg.img.Rect.Dy()
		cw, ch := sw, sw*h/w
		if ch > sh {
			cw, ch = sh*w/h, sh
		}
		cw, ch = max(cw, 1), max(ch, 1)
		x0, y0 := (sw-cw)/2, (sh-ch)/2
		mediatexdelight.ResampleRGBA(out, out.Rect, bg.img, image.Rect(x0, y0, x0+cw, y0+ch))
	}
	return out
}

// Opaque is Fill for layers a platform needs opaque: white under a missing or translucent background.
func (bg Background) Opaque(w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Rect, image.NewUniform(white), image.Point{}, draw.Src)
	if bg.Kind != None {
		over(out, bg.Fill(w, h))
	}
	return out
}

func lerp8(a, b uint8, t float64) uint8 {
	return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5)
}
