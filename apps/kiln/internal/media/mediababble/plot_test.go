package mediababble

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/cmplx"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var (
	plotBG    = color.RGBA{18, 20, 26, 255}
	plotGrid  = color.RGBA{52, 56, 66, 255}
	plotWave  = color.RGBA{96, 186, 255, 255}
	plotBlip  = color.RGBA{250, 214, 70, 255}
	plotPause = color.RGBA{120, 226, 140, 255}
	plotLabel = color.RGBA{230, 232, 238, 255}
	plotPill  = color.RGBA{0, 0, 0, 170}
)

// heat maps 0..1 to a dark-blue, magenta, orange, pale-yellow ramp.
func heat(v float64) color.RGBA {
	stops := []color.RGBA{{8, 10, 24, 255}, {44, 18, 96, 255}, {150, 34, 120, 255}, {232, 96, 52, 255}, {252, 222, 120, 255}}
	v = min(max(v, 0), 1) * float64(len(stops)-1)
	i := min(int(v), len(stops)-2)
	f := v - float64(i)
	a, b := stops[i], stops[i+1]
	mix := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + f*(float64(y)-float64(x)))) }
	return color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), 255}
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

// fft is an in-place radix-2 transform; len(x) is a power of two.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := range size / 2 {
				a, b := x[start+k], x[start+k+size/2]*wk
				x[start+k], x[start+k+size/2] = a+b, a-b
				wk *= w
			}
		}
	}
}

// TestPlotVoices renders one line in two voices to $KILN_BABBLE_PLOTS/babble.png for reviewing by eye: per voice, the waveform with each sound's span in yellow, its spectrogram, and the text's glyphs under the times the typewriter reveals them, with green ticks for punctuation and spaces.
func TestPlotVoices(t *testing.T) {
	dir := os.Getenv("KILN_BABBLE_PLOTS")
	if dir == "" {
		t.Skip("set KILN_BABBLE_PLOTS to a directory to render the plots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const (
		line   = "Hello there! Is this thing on?"
		pxPerS = 1000.0
		pad    = 14
		head   = 30
		waveH  = 110
		barH   = 8
		specH  = 150
		glyphH = 34
		gap    = 18
		fftN   = 1024
		maxHz  = 5000.0
		dbSpan = 70.0
	)
	o := DefaultOptions()
	voices := []string{"squeak", "deep"}
	var results []Result
	maxDur := 0.0
	for _, name := range voices {
		v, _ := LookupPreset(name)
		res, err := Synthesize(line, v, "", o)
		if err != nil {
			t.Fatal(err)
		}
		results = append(results, res)
		maxDur = max(maxDur, float64(res.Buf.Frames())/float64(o.Rate))
	}
	plotW := int(math.Ceil(maxDur * pxPerS))
	panelH := head + waveH + barH + 4 + specH + glyphH
	img := image.NewRGBA(image.Rect(0, 0, 2*pad+plotW, pad+len(voices)*(panelH+gap)))
	fill(img, img.Bounds(), plotBG)
	rate := float64(o.Rate)
	for p, res := range results {
		v, _ := LookupPreset(voices[p])
		top := pad + p*(panelH+gap)
		x0 := pad
		xAt := func(sec float64) int { return x0 + int(math.Round(sec*pxPerS)) }
		mediacore.DrawLabel(img, image.Pt(x0, top+4), strings.ToUpper(fmt.Sprintf("%s  %s  %s WAVE  %.0f HZ  %d SOUNDS  %d CPS  SPECTROGRAM 0-%.0fK HZ", v.Name, v.Mode, v.Wave, v.Pitch, len(res.Events), int(o.Speed), maxHz/1000)), 2, plotLabel, plotPill)

		// Waveform, one min-max column per pixel.
		wave := image.Rect(x0, top+head, x0+plotW, top+head+waveH)
		fill(img, image.Rect(wave.Min.X, wave.Min.Y+waveH/2, wave.Max.X, wave.Min.Y+waveH/2+1), plotGrid)
		x := res.Buf.Samples
		for px := range plotW {
			a, b := int(float64(px)/pxPerS*rate), int(float64(px+1)/pxPerS*rate)
			lo, hi := 0.0, 0.0
			for i := a; i < b && i < len(x); i++ {
				lo, hi = min(lo, x[i]), max(hi, x[i])
			}
			y0 := wave.Min.Y + int(math.Round((1-hi)/2*float64(waveH-1)))
			y1 := wave.Min.Y + int(math.Round((1-lo)/2*float64(waveH-1)))
			fill(img, image.Rect(wave.Min.X+px, y0, wave.Min.X+px+1, y1+1), plotWave)
		}
		// Each sound's span.
		bars := wave.Max.Y + 2
		for _, ev := range res.Events {
			fill(img, image.Rect(xAt(ev.Start), bars, max(xAt(ev.End), xAt(ev.Start)+1), bars+barH), plotBlip)
			fill(img, image.Rect(xAt(ev.Start), wave.Min.Y, xAt(ev.Start)+1, wave.Max.Y), plotGrid)
		}

		// Spectrogram.
		spec := image.Rect(x0, bars+barH+4, x0+plotW, bars+barH+4+specH)
		bins := int(maxHz / rate * fftN)
		cols := make([][]float64, plotW)
		peak := 1e-30
		for px := range plotW {
			c := int((float64(px) + 0.5) / pxPerS * rate)
			seg := make([]complex128, fftN)
			for i := range seg {
				if j := c - fftN/2 + i; j >= 0 && j < len(x) {
					hann := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/fftN)
					seg[i] = complex(hann*x[j], 0)
				}
			}
			fft(seg)
			col := make([]float64, bins)
			for b := range col {
				col[b] = cmplx.Abs(seg[b]) * cmplx.Abs(seg[b])
				peak = max(peak, col[b])
			}
			cols[px] = col
		}
		for px, col := range cols {
			for py := range specH {
				b := min(bins-1, int(float64(specH-1-py)/float64(specH)*float64(bins)))
				db := 10 * math.Log10(max(col[b], 1e-30)/peak)
				img.SetRGBA(spec.Min.X+px, spec.Min.Y+py, heat(1+db/dbSpan))
			}
		}

		// Glyphs under their reveal times.
		gy := spec.Max.Y + 6
		for _, g := range res.Glyphs {
			gx := xAt(g.Reveal)
			if !voiced(g.Rune) {
				fill(img, image.Rect(gx, gy, gx+2, gy+10), plotPause)
				continue
			}
			fill(img, image.Rect(gx, spec.Max.Y, gx+1, gy), plotLabel)
			mediacore.DrawLabel(img, image.Pt(gx-4, gy), string(unicode.ToUpper(g.Rune)), 2, plotLabel, plotPill)
		}
	}
	if err := mediaexr.WritePNG(filepath.Join(dir, "babble.png"), img); err != nil {
		t.Fatal(err)
	}
}
