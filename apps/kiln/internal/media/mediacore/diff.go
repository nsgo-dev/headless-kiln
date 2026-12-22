package mediacore

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// DiffMetrics summarises the pixel-by-pixel difference between two equal-sized images on the 0..255 channel scale.
type DiffMetrics struct {
	Same           bool    `json:"same"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	TotalPixels    int     `json:"totalPixels"`
	DiffPixels     int     `json:"diffPixels"`
	DiffPercent    float64 `json:"diffPercent"`
	MaxChannelDiff int     `json:"maxChannelDiff"`
	MAE            float64 `json:"mae"`
	PSNR           float64 `json:"psnr"`
	DiffBBox       []int   `json:"diffBBox,omitempty"`
}

// CompareImages compares a and b pixel-by-pixel with per-channel tolerance threshold (0..255).
// When makeVisual is true, it also builds a labelled 3-panel A | B | DIFF image highlighting changed pixels and their bounding box.
func CompareImages(a, b image.Image, threshold int, makeVisual bool) (*DiffMetrics, *image.RGBA, error) {
	if a == nil || b == nil {
		return nil, nil, fmt.Errorf("media: nil image")
	}
	ba, bb := a.Bounds(), b.Bounds()
	w, h := ba.Dx(), ba.Dy()
	if w != bb.Dx() || h != bb.Dy() {
		return nil, nil, fmt.Errorf("image sizes differ: %dx%d vs %dx%d", w, h, bb.Dx(), bb.Dy())
	}
	if w <= 0 || h <= 0 {
		return nil, nil, fmt.Errorf("media: empty image %dx%d", w, h)
	}

	var imgA, imgB, diffVis *image.RGBA
	if makeVisual {
		imgA = image.NewRGBA(image.Rect(0, 0, w, h))
		imgB = image.NewRGBA(image.Rect(0, 0, w, h))
		diffVis = image.NewRGBA(image.Rect(0, 0, w, h))
	}

	var (
		diffPixels int
		maxDiff    int
		sumAbs     float64
		sumSq      float64
		minX, minY = w, h
		maxX, maxY = -1, -1
	)
	for y := range h {
		for x := range w {
			ca := toRGBA8(a.At(ba.Min.X+x, ba.Min.Y+y))
			cb := toRGBA8(b.At(bb.Min.X+x, bb.Min.Y+y))
			dr := absDiff8(ca.R, cb.R)
			dg := absDiff8(ca.G, cb.G)
			db := absDiff8(ca.B, cb.B)
			da := absDiff8(ca.A, cb.A)
			pMax := max(max(dr, dg), max(db, da))
			if pMax > maxDiff {
				maxDiff = pMax
			}
			sumAbs += float64(dr + dg + db + da)
			sumSq += float64(dr*dr + dg*dg + db*db + da*da)
			changed := pMax > threshold
			if changed {
				diffPixels++
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
			if makeVisual {
				imgA.SetRGBA(x, y, ca)
				imgB.SetRGBA(x, y, cb)
				diffVis.SetRGBA(x, y, diffPanelPixel(changed, pMax, cb))
			}
		}
	}

	total := w * h
	mae := sumAbs / float64(total*4)
	rmse := math.Sqrt(sumSq / float64(total*4))
	psnr := 999.0
	if rmse > 0 {
		psnr = 20 * math.Log10(255.0/rmse)
	}
	m := &DiffMetrics{
		Same:           diffPixels == 0,
		Width:          w,
		Height:         h,
		TotalPixels:    total,
		DiffPixels:     diffPixels,
		DiffPercent:    math.Round((float64(diffPixels)/float64(total)*100)*1e4) / 1e4,
		MaxChannelDiff: maxDiff,
		MAE:            math.Round(mae*1e4) / 1e4,
		PSNR:           math.Round(psnr*1e2) / 1e2,
	}
	if diffPixels > 0 {
		m.DiffBBox = []int{minX, minY, maxX - minX + 1, maxY - minY + 1}
		if makeVisual {
			drawDiffBBox(diffVis, minX, minY, maxX, maxY)
		}
	}
	var visual *image.RGBA
	if makeVisual {
		visual = LabeledSheet([]*image.RGBA{imgA, imgB, diffVis}, []string{"A", "B", "DIFF"}, 3)
	}
	return m, visual, nil
}

// diffPanelPixel colours one pixel of the DIFF panel: a changed pixel in a 4x amplified magenta-red heat scaled by its largest channel difference pMax, so subtle differences stand out, and an unchanged one in the dimmed grayscale of image B for context.
func diffPanelPixel(changed bool, pMax int, cb color.RGBA) color.RGBA {
	if changed {
		amp := min(255, pMax*4+64)
		return color.RGBA{R: uint8(amp), G: uint8(min(255, pMax)), B: uint8(min(255, amp/2)), A: 255}
	}
	luma := uint8((uint32(cb.R)*77 + uint32(cb.G)*150 + uint32(cb.B)*29) >> 10)
	return color.RGBA{R: luma, G: luma, B: luma, A: 255}
}

// drawDiffBBox draws a 1 px cyan box on the DIFF panel around the changed pixels, which span minX..maxX and minY..maxY inclusive.
func drawDiffBBox(img *image.RGBA, minX, minY, maxX, maxY int) {
	boxCol := color.RGBA{R: 0, G: 229, B: 255, A: 255}
	for x := minX; x <= maxX; x++ {
		img.SetRGBA(x, minY, boxCol)
		img.SetRGBA(x, maxY, boxCol)
	}
	for y := minY; y <= maxY; y++ {
		img.SetRGBA(minX, y, boxCol)
		img.SetRGBA(maxX, y, boxCol)
	}
}

func toRGBA8(c color.Color) color.RGBA {
	if rgba, ok := c.(color.RGBA); ok {
		return rgba
	}
	r, g, b, a := c.RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

func absDiff8(a, b uint8) int {
	if a >= b {
		return int(a - b)
	}
	return int(b - a)
}
