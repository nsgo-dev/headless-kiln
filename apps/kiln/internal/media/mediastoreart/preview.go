package mediastoreart

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// Preview sheet layout, in pixels.
const (
	sheetWidth = 1800
	sheetRow   = 280
	sheetGap   = 16
	labelScale = 2
	labelLine  = 5*labelScale + 4*labelScale + 2
	labelH     = 2*labelLine + 4
)

var (
	sheetBack = color.RGBA{R: 30, G: 33, B: 40, A: 255}
	safeColor = color.RGBA{R: 255, G: 64, B: 160, A: 255}
	labelFG   = color.RGBA{R: 235, G: 238, B: 245, A: 255}
	labelBG   = color.RGBA{R: 18, G: 20, B: 25, A: 255}
)

// PreviewSheet draws every asset, scaled to the row height and labelled with its store and field over its size and format, with its safe area outlined; a transparent asset shows over a checkerboard, and one at least twice enlarged is enlarged by a whole factor with its pixels kept square, so a small icon's legibility shows. Assets fill rows in order, each tile as wide as its image or its label, and one wider than the sheet gets a row of its own.
func PreviewSheet(assets []Asset) *image.RGBA {
	type tile struct {
		img  *image.RGBA
		x, y int
	}
	var tiles []tile
	x, y, rowH := sheetGap, sheetGap, 0
	for _, as := range assets {
		w, h := as.Img.Rect.Dx(), as.Img.Rect.Dy()
		s := math.Min(float64(sheetRow)/float64(h), float64(sheetWidth-2*sheetGap)/float64(w))
		if s >= 2 {
			s = math.Floor(s)
		}
		img := thumb(as, max(1, int(math.Round(float64(w)*s))), max(1, int(math.Round(float64(h)*s))))
		l1, l2 := labels(as.Spec)
		tw := min(max(img.Rect.Dx(), mediacore.LabelWidth(l1, labelScale), mediacore.LabelWidth(l2, labelScale)), sheetWidth-2*sheetGap)
		th := img.Rect.Dy() + labelH
		if x > sheetGap && x+tw > sheetWidth-sheetGap {
			x, y, rowH = sheetGap, y+rowH+sheetGap, 0
		}
		tiles = append(tiles, tile{img, x, y})
		x += tw + sheetGap
		rowH = max(rowH, th)
	}
	out := image.NewRGBA(image.Rect(0, 0, sheetWidth, y+rowH+sheetGap))
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = sheetBack.R, sheetBack.G, sheetBack.B, 255
	}
	for i, t := range tiles {
		l1, l2 := labels(assets[i].Spec)
		mediacore.DrawLabel(out, image.Pt(t.x, t.y), l1, labelScale, labelFG, labelBG)
		mediacore.DrawLabel(out, image.Pt(t.x, t.y+labelLine), l2, labelScale, labelFG, labelBG)
		r := t.img.Rect.Add(image.Pt(t.x, t.y+labelH))
		for yy := range t.img.Rect.Dy() {
			copy(out.Pix[out.PixOffset(r.Min.X, r.Min.Y+yy):out.PixOffset(r.Max.X, r.Min.Y+yy)], t.img.Pix[t.img.PixOffset(0, yy):t.img.PixOffset(t.img.Rect.Dx(), yy)])
		}
	}
	return out
}

// labels are an asset's two label lines: its store and field, and its size and format.
func labels(sp Spec) (string, string) {
	return strings.ToUpper(storeTitle(sp.Store) + " " + sp.Field), strings.ToUpper(fmt.Sprintf("%dx%d %s", sp.W, sp.H, sp.format()))
}

// thumb is as scaled to w×h over a checkerboard, with its safe area outlined; a whole-factor enlargement keeps pixels square.
func thumb(as Asset, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for yy := range h {
		for xx := range w {
			v := uint8(150)
			if (xx/8+yy/8)%2 == 0 {
				v = 110
			}
			o := out.PixOffset(xx, yy)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = v, v, v, 255
		}
	}
	layer := image.NewRGBA(out.Rect)
	if sw := as.Img.Rect.Dx(); w%sw == 0 && w/sw >= 2 && h == as.Img.Rect.Dy()*(w/sw) {
		k := w / sw
		for yy := range h {
			for xx := range w {
				copy(layer.Pix[layer.PixOffset(xx, yy):layer.PixOffset(xx, yy)+4], as.Img.Pix[as.Img.PixOffset(xx/k, yy/k):as.Img.PixOffset(xx/k, yy/k)+4])
			}
		}
	} else {
		mediatexdelight.ResampleRGBA(layer, layer.Rect, as.Img, as.Img.Rect)
	}
	mediatexdelight.CompositeOver(out, layer)
	sp := as.Spec
	if sp.Safe != (Rect{0, 0, 1, 1}) {
		strokeRect(out, sp.Safe.Px(w, h), safeColor)
	}
	return out
}

// strokeRect outlines r inside img with a 2 px line.
func strokeRect(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Rect)
	for x := r.Min.X; x < r.Max.X; x++ {
		for t := range 2 {
			img.SetRGBA(x, r.Min.Y+t, c)
			img.SetRGBA(x, r.Max.Y-1-t, c)
		}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for t := range 2 {
			img.SetRGBA(r.Min.X+t, y, c)
			img.SetRGBA(r.Max.X-1-t, y, c)
		}
	}
}
