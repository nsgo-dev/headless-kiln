package climatops

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// Contact sheet layout, in pixels.
const (
	lineupMargin = 6
	lineupGap    = 6
	lineupFrame  = 2
	lineupCell   = 18
)

var (
	lineupBg       = color.RGBA{R: 16, G: 18, B: 24, A: 255}
	lineupInk      = color.RGBA{R: 236, G: 239, B: 244, A: 255}
	lineupAlike    = color.RGBA{R: 232, G: 70, B: 58, A: 255}
	lineupLow      = color.RGBA{R: 245, G: 160, B: 40, A: 255}
	lineupDiagonal = color.RGBA{R: 58, G: 62, B: 72, A: 255}
	lineupCold     = color.RGBA{R: 34, G: 48, B: 84, A: 255}
)

// lineupSheet draws the aligned silhouettes side by side, numbered, framed red when in a pair too alike and underlined orange when low in value contrast, and below them the matrix of pairwise IoU from cold blue at 0 to red at 1, too-alike cells outlined. With a backdrop, each silhouette is filled with the figure's mean colour over the backdrop behind it.
func lineupSheet(masks []mediacore.Mask, pairs []LineupPair, figures []LineupFigure, fill []color.NRGBA, behind []image.Image) *image.RGBA {
	n := len(masks)
	tw, th := masks[0].W+2*lineupFrame, masks[0].H+2*lineupFrame
	rowW := n*tw + (n-1)*lineupGap
	heatW := (n + 1) * lineupCell
	w := 2*lineupMargin + max(rowW, heatW)
	h := 2*lineupMargin + th + lineupFrame + lineupGap + (n+1)*lineupCell
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Rect, &image.Uniform{C: lineupBg}, image.Point{}, draw.Src)

	alike := make([]bool, n)
	iou := make([][]float64, n)
	flagged := make([][]bool, n)
	for i := range n {
		iou[i] = make([]float64, n)
		flagged[i] = make([]bool, n)
	}
	for _, p := range pairs {
		a, b := p.A-1, p.B-1
		iou[a][b], iou[b][a] = p.IoU, p.IoU
		flagged[a][b], flagged[b][a] = p.TooAlike, p.TooAlike
		if p.TooAlike {
			alike[a], alike[b] = true, true
		}
	}

	for i, m := range masks {
		ox, oy := lineupMargin+i*(tw+lineupGap), lineupMargin
		if alike[i] {
			draw.Draw(dst, image.Rect(ox, oy, ox+tw, oy+th), &image.Uniform{C: lineupAlike}, image.Point{}, draw.Src)
		}
		inner := image.Rect(ox+lineupFrame, oy+lineupFrame, ox+lineupFrame+m.W, oy+lineupFrame+m.H)
		ink := lineupInk
		if behind != nil {
			draw.Draw(dst, inner, behind[i], image.Point{}, draw.Src)
			ink = color.RGBA{R: fill[i].R, G: fill[i].G, B: fill[i].B, A: 255}
		} else {
			draw.Draw(dst, inner, &image.Uniform{C: lineupBg}, image.Point{}, draw.Src)
		}
		for y := range m.H {
			for x := range m.W {
				if m.Bits[y*m.W+x] {
					dst.SetRGBA(inner.Min.X+x, inner.Min.Y+y, ink)
				}
			}
		}
		if figures[i].LowContrast {
			draw.Draw(dst, image.Rect(ox, oy+th, ox+tw, oy+th+lineupFrame), &image.Uniform{C: lineupLow}, image.Point{}, draw.Src)
		}
		mediacore.DrawLabel(dst, image.Pt(inner.Min.X+1, inner.Min.Y+1), strconv.Itoa(i+1), 1, lineupInk, color.RGBA{R: 16, G: 18, B: 24, A: 220})
	}

	hx, hy := lineupMargin, lineupMargin+th+lineupFrame+lineupGap
	label := func(x, y int, s string, bg color.RGBA) {
		lw := mediacore.LabelWidth(s, 1)
		mediacore.DrawLabel(dst, image.Pt(x+(lineupCell-lw)/2, y+(lineupCell-9)/2), s, 1, lineupInk, bg)
	}
	for i := range n {
		label(hx+(i+1)*lineupCell, hy, strconv.Itoa(i+1), lineupBg)
		label(hx, hy+(i+1)*lineupCell, strconv.Itoa(i+1), lineupBg)
	}
	for r := range n {
		for c := range n {
			x, y := hx+(c+1)*lineupCell, hy+(r+1)*lineupCell
			cell := image.Rect(x, y, x+lineupCell-1, y+lineupCell-1)
			if r == c {
				draw.Draw(dst, cell, &image.Uniform{C: lineupDiagonal}, image.Point{}, draw.Src)
				continue
			}
			col := lerpRGBA(lineupCold, lineupAlike, iou[r][c])
			draw.Draw(dst, cell, &image.Uniform{C: col}, image.Point{}, draw.Src)
			if flagged[r][c] {
				outline(dst, cell, lineupInk)
			}
			label(x, y, strconv.Itoa(int(math.Round(iou[r][c]*100))), col)
		}
	}
	return dst
}

func lerpRGBA(a, b color.RGBA, t float64) color.RGBA {
	t = min(max(t, 0), 1)
	mix := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.RGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}

func outline(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	for x := r.Min.X; x < r.Max.X; x++ {
		dst.SetRGBA(x, r.Min.Y, c)
		dst.SetRGBA(x, r.Max.Y-1, c)
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		dst.SetRGBA(r.Min.X, y, c)
		dst.SetRGBA(r.Max.X-1, y, c)
	}
}
