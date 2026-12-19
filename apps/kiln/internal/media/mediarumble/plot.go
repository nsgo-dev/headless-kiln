package mediarumble

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// Preview colours.
var (
	plotBG        = color.RGBA{18, 20, 26, 255}
	plotGrid      = color.RGBA{44, 48, 58, 255}
	plotWave      = color.RGBA{96, 186, 255, 255}
	plotLow       = color.RGBA{255, 150, 60, 255}
	plotHigh      = color.RGBA{110, 226, 140, 255}
	plotTransient = color.RGBA{250, 214, 70, 255}
	plotLabel     = color.RGBA{230, 232, 238, 255}
	plotPill      = color.RGBA{0, 0, 0, 170}
)

// Preview layout, in pixels.
const (
	previewW     = 1200
	previewPad   = 12
	previewHead  = 34
	previewWaveH = 150
	previewGap   = 26
	previewBandH = 130
	previewAxisH = 24
)

// Preview plots a: the waveform with the transients marked, then the heavy and light motors, each as its quantized steps filled under its continuous curve, over a shared time axis.
func Preview(a Analysis, title string) *image.RGBA {
	h := previewHead + previewWaveH + 2*(previewGap+previewBandH) + previewAxisH
	img := image.NewRGBA(image.Rect(0, 0, previewW, h))
	fill(img, img.Bounds(), plotBG)
	x0, x1 := previewPad, previewW-previewPad
	plotW := x1 - x0
	dur := max(1, a.DurationMs)
	xAt := func(ms float64) int { return x0 + int(math.Round(ms/float64(dur)*float64(plotW-1))) }

	wave := image.Rect(x0, previewHead, x1, previewHead+previewWaveH)
	low := image.Rect(x0, wave.Max.Y+previewGap, x1, wave.Max.Y+previewGap+previewBandH)
	high := image.Rect(x0, low.Max.Y+previewGap, x1, low.Max.Y+previewGap+previewBandH)

	// Time grid on a 1-2-5 sequence, at most 12 ticks.
	tick := 10
	for i := 0; float64(dur)/float64(tick) > 12; i++ {
		tick = []int{2, 5, 10}[i%3] * pow10(i/3+1)
	}
	for ms := 0; ms <= dur; ms += tick {
		x := xAt(float64(ms))
		for _, r := range []image.Rectangle{wave, low, high} {
			vline(img, x, r.Min.Y, r.Max.Y, plotGrid, 1)
		}
		if ms+tick/2 <= dur || ms == 0 {
			mediacore.DrawLabel(img, image.Pt(x-2, high.Max.Y+4), fmt.Sprintf("%dMS", ms), 2, plotLabel, plotPill)
		}
	}
	for _, r := range []image.Rectangle{low, high} {
		for _, v := range []float64{0.25, 0.5, 0.75, 1} {
			hline(img, r, bandY(r, v), plotGrid)
		}
		hline(img, r, bandY(r, 0), plotGrid)
	}
	hline(img, wave, wave.Min.Y+wave.Dy()/2, plotGrid)

	// Waveform: min..max of the samples over each column.
	if n := len(a.Wave); n > 0 {
		for px := range plotW {
			lo := int(float64(px) / float64(plotW) * float64(n))
			hi := max(lo+1, int(float64(px+1)/float64(plotW)*float64(n)))
			mn, mx := 1.0, -1.0
			for _, v := range a.Wave[lo:min(hi, n)] {
				mn, mx = min(mn, v), max(mx, v)
			}
			yTop := wave.Min.Y + int(math.Round((1-max(-1, min(1, mx)))/2*float64(wave.Dy()-1)))
			yBot := wave.Min.Y + int(math.Round((1-max(-1, min(1, mn)))/2*float64(wave.Dy()-1)))
			vline(img, x0+px, yTop, yBot+1, plotWave, 1)
		}
	}

	// Motors: quantized steps filled, the continuous curve drawn over them.
	for _, m := range []struct {
		r     image.Rectangle
		curve []float64
		c     color.RGBA
		low   bool
	}{{low, a.Low, plotLow, true}, {high, a.High, plotHigh, false}} {
		ms := 0
		for _, s := range a.Steps {
			v := s.High
			if m.low {
				v = s.Low
			}
			if v > 0 {
				dim := color.RGBA{m.c.R / 3, m.c.G / 3, m.c.B / 3, 255}
				fill(img, image.Rect(xAt(float64(ms)), bandY(m.r, v), xAt(float64(ms+s.Ms)), m.r.Max.Y), dim)
				hline(img, image.Rect(xAt(float64(ms)), 0, xAt(float64(ms+s.Ms)), 0), bandY(m.r, v), m.c)
			}
			ms += s.Ms
		}
		prev := -1
		for px := range plotW {
			i := min(len(m.curve)-1, int(float64(px)/float64(plotW)*float64(len(m.curve))))
			if i < 0 {
				break
			}
			y := bandY(m.r, m.curve[i])
			if prev < 0 {
				prev = y
			}
			vline(img, x0+px, min(prev, y), max(prev, y)+1, m.c, 1)
			prev = y
		}
	}

	// Transients: a marker through every panel, its height in the waveform panel the pulse's strength.
	for _, t := range a.Transients {
		x := xAt(float64(t.Ms))
		for _, r := range []image.Rectangle{wave, low, high} {
			dashed(img, x, r.Min.Y, r.Max.Y, plotTransient)
		}
		top := wave.Max.Y - int(math.Round(t.Strength*float64(wave.Dy()-1)))
		fill(img, image.Rect(x-4, top, x+5, top+3), plotTransient)
	}

	state := ""
	if a.Truncated {
		state = fmt.Sprintf("  CUT AT %dMS OF %dMS", a.DurationMs, a.SourceMs)
	}
	mediacore.DrawLabel(img, image.Pt(previewPad, 8), fmt.Sprintf("%s  %dMS  %d STEPS  %d TRANSIENTS%s", title, a.DurationMs, len(a.Steps), len(a.Transients), state), 2, plotLabel, plotPill)
	mediacore.DrawLabel(img, image.Pt(x0+6, wave.Min.Y+6), "WAVEFORM", 2, plotWave, plotPill)
	mediacore.DrawLabel(img, image.Pt(x0+6, low.Min.Y+6), "LOW MOTOR", 2, plotLow, plotPill)
	mediacore.DrawLabel(img, image.Pt(x0+6, high.Min.Y+6), "HIGH MOTOR", 2, plotHigh, plotPill)
	if len(a.Transients) > 0 {
		mediacore.DrawLabel(img, image.Pt(x0+130, wave.Min.Y+6), "| TRANSIENT", 2, plotTransient, plotPill)
	}
	return img
}

func bandY(r image.Rectangle, v float64) int {
	return r.Max.Y - 1 - int(math.Round(max(0, min(1, v))*float64(r.Dy()-1)))
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func hline(img *image.RGBA, r image.Rectangle, y int, c color.RGBA) {
	fill(img, image.Rect(r.Min.X, y, r.Max.X, y+1), c)
}

func vline(img *image.RGBA, x, y0, y1 int, c color.RGBA, w int) {
	fill(img, image.Rect(x, y0, x+w, y1), c)
}

func dashed(img *image.RGBA, x, y0, y1 int, c color.RGBA) {
	for y := y0; y < y1; y++ {
		if (y/4)%2 == 0 {
			fill(img, image.Rect(x, y, x+1, y+1), c)
		}
	}
}

func pow10(n int) int {
	p := 1
	for range n {
		p *= 10
	}
	return p
}
