package mediastoreart

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/fontatlas"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TitlePxPerEm is the size a -title logo is drawn at before it is fitted to each asset; the library logo, the largest, is 1280 wide.
const TitlePxPerEm = 320

// PrepareLogo trims a logo image's transparent margin, as kiln texcrop does, and returns it premultiplied; an image without transparency comes back whole.
func PrepareLogo(src image.Image) (*image.RGBA, error) {
	b := src.Bounds()
	if b.Empty() {
		return nil, errors.New("the logo image is empty")
	}
	trimmed := src
	if !opaque(src) {
		opts := mediatexpack.DefaultTexCropOptions()
		opts.Threshold = 0
		img, _, err := mediatexpack.CropTex(src, opts)
		if err != nil {
			return nil, fmt.Errorf("the logo image has no visible pixel: %w", err)
		}
		trimmed = img
	}
	tb := trimmed.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, tb.Dx(), tb.Dy()))
	draw.Draw(out, out.Rect, trimmed, tb.Min, draw.Src)
	return out, nil
}

func opaque(img image.Image) bool {
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0xffff {
				return false
			}
		}
	}
	return true
}

// TitleLogo draws title as a one-line logo with the font in fontData: fill-coloured letters with an outline-coloured edge, on transparency, trimmed.
func TitleLogo(title string, fontData []byte, fill, outline color.RGBA) (*image.RGBA, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("the title is empty")
	}
	atlas, err := fontatlas.Build(fontData, fontatlas.CharsetFromText(title), fontatlas.Options{Mode: fontatlas.ModeAlpha, EmSize: TitlePxPerEm, Padding: 2, MaxSize: 8192})
	if err != nil {
		return nil, fmt.Errorf("title font: %w", err)
	}
	edge := int(math.Round(TitlePxPerEm * 0.04))
	cover, w, h := atlas.TextCoverage(title, TitlePxPerEm, 2*edge)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, c := range cover {
		a := uint8(math.Round(255 * c))
		o := 4 * i
		img.Pix[o] = uint8((uint32(fill.R)*uint32(a) + 127) / 255)
		img.Pix[o+1] = uint8((uint32(fill.G)*uint32(a) + 127) / 255)
		img.Pix[o+2] = uint8((uint32(fill.B)*uint32(a) + 127) / 255)
		img.Pix[o+3] = a
	}
	if mediatexdelight.AlphaBounds(img, 0).Empty() {
		return nil, fmt.Errorf("the font has none of the glyphs of %q", title)
	}
	img = mediatexdelight.IconOutline(img, edge, outline)
	return PrepareLogo(img)
}
