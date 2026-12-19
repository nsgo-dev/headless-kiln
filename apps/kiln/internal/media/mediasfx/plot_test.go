package mediasfx

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

var (
	plotBG    = color.RGBA{18, 20, 26, 255}
	plotGrid  = color.RGBA{52, 56, 66, 255}
	plotWave  = color.RGBA{96, 186, 255, 255}
	plotModel = color.RGBA{120, 226, 140, 255}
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

// TestPlotPresets renders each preset's waveform and spectrogram, with the pitch its parameters promise drawn over the spectrogram, to $KILN_SFX_PLOTS for reviewing the synthesizer by eye.
func TestPlotPresets(t *testing.T) {
	dir := os.Getenv("KILN_SFX_PLOTS")
	if dir == "" {
		t.Skip("set KILN_SFX_PLOTS to a directory to render the plots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const (
		w      = 1200
		waveH  = 160
		specH  = 340
		gap    = 28
		fftN   = 1024
		maxHz  = 11025.0
		dbSpan = 90.0
	)
	for _, pr := range Presets {
		p := Generate(pr, 1)
		wav, _ := renderWAV(t, sound(p))
		x := wav.Samples
		frames := len(x)
		img := image.NewRGBA(image.Rect(0, 0, w, waveH+gap+specH))
		fill(img, img.Bounds(), plotBG)

		// Waveform: min..max per column over amplitude -1..1.
		mid := waveH / 2
		for px := range w {
			fill(img, image.Rect(px, mid, px+1, mid+1), plotGrid)
		}
		fpp := float64(frames) / w
		for px := range w {
			lo, hi := int(float64(px)*fpp), int(float64(px+1)*fpp)
			if lo >= frames {
				break
			}
			mn, mx := 1.0, -1.0
			for _, v := range x[lo:min(max(hi, lo+1), frames)] {
				mn, mx = min(mn, v), max(mx, v)
			}
			y0, y1 := mid-int(mx*float64(mid-4)), mid-int(mn*float64(mid-4))
			fill(img, image.Rect(px, y0, px+1, y1+1), plotWave)
		}

		// Spectrogram: Hann-windowed 1024-point FFT magnitudes, 0..11 kHz, over the top 90 dB.
		top := waveH + gap
		cols := make([][]float64, w)
		peak := 1e-30
		bins := int(maxHz / SynthRate * fftN)
		for px := range w {
			c := int((float64(px) + 0.5) * fpp)
			seg := make([]float64, fftN)
			for i := range seg {
				if j := c - fftN/2 + i; j >= 0 && j < frames {
					seg[i] = x[j]
				}
			}
			cols[px] = powerSpectrum(seg, fftN)[:bins]
			for _, v := range cols[px] {
				peak = max(peak, v)
			}
		}
		for px, col := range cols {
			for py := range specH {
				b := min(bins-1, int(float64(specH-1-py)/float64(specH)*float64(bins)))
				db := 10 * math.Log10(max(col[b], 1e-30)/peak)
				img.SetRGBA(px, top+py, heat(1+db/dbSpan))
			}
		}
		for hz := 2000.0; hz < maxHz; hz += 2000 {
			y := top + specH - 1 - int(hz/maxHz*float64(specH))
			for px := 0; px < w; px += 8 {
				fill(img, image.Rect(px, y, px+3, y+1), plotGrid)
			}
			mediacore.DrawLabel(img, image.Pt(w-74, y-16), fmt.Sprintf("%dK", int(hz/1000)), 2, plotLabel, plotPill)
		}
		// The pitch the parameters promise, from the start frequency, slide, arpeggio, repeat and vibrato.
		m := modelOf(p)
		if p.Wave != Noise {
			for i := 0; i < m.frames; i += max(1, m.frames/(4*w)) {
				hz := Supersample * SynthRate / m.period[i]
				if hz >= maxHz || m.env[i] < 0.02 {
					continue
				}
				px, py := int(float64(i)/fpp), top+specH-1-int(hz/maxHz*float64(specH))
				fill(img, image.Rect(px, py-1, px+2, py+1), plotModel)
			}
		}

		l := mediaaudioprep.IntegratedLoudness(wav)
		mediacore.DrawLabel(img, image.Pt(10, 8), strings.ToUpper(fmt.Sprintf("%s  %s  %.2f S  START %.0f HZ  SLIDE %+.2f  PEAK %.1f DBFS  %.1f LUFS", pr.Name, p.Wave, float64(frames)/SynthRate, Hz(p.Frequency), p.Slide, wav.PeakDBFS(), l)), 2, plotLabel, plotPill)
		if p.Wave != Noise {
			mediacore.DrawLabel(img, image.Pt(10, top+8), "GREEN: PITCH FROM THE PARAMETERS", 2, plotLabel, plotPill)
		}
		f, err := os.Create(filepath.Join(dir, pr.Name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
