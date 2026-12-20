package mediaengine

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var (
	plotBG    = color.RGBA{18, 20, 26, 255}
	plotGrid  = color.RGBA{52, 56, 66, 255}
	plotWave  = color.RGBA{96, 186, 255, 255}
	plotSeam  = color.RGBA{250, 214, 70, 255}
	plotFire  = color.RGBA{120, 226, 140, 255}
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

// TestPlotLoopSets renders each preset's on- and off-load loop set to $KILN_ENGINE_PLOTS for reviewing by eye: per loop, the 12 ms around the seam with the loop's end on the left of the yellow line and its start on the right, and the spectrogram of the loop played twice, seam in the middle, with the expected firing frequency and its first harmonics in green.
func TestPlotLoopSets(t *testing.T) {
	dir := os.Getenv("KILN_ENGINE_PLOTS")
	if dir == "" {
		t.Skip("set KILN_ENGINE_PLOTS to a directory to render the plots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const (
		head   = 34
		rowH   = 120
		gap    = 8
		seamW  = 300
		specW  = 900
		pad    = 12
		fftN   = 4096
		maxHz  = 2400.0
		dbSpan = 70.0
	)
	for _, name := range PresetNames() {
		e, _ := LookupPreset(name)
		o := DefaultOptions(e)
		o.Steps, o.OffLoad = 6, true
		loops := Synthesize(o)
		w := pad + seamW + pad + specW + pad
		img := image.NewRGBA(image.Rect(0, 0, w, head+len(loops)*(rowH+gap)))
		fill(img, img.Bounds(), plotBG)
		mediacore.DrawLabel(img, image.Pt(pad, 8), strings.ToUpper(fmt.Sprintf("%s  %d CYL  %d STROKE  %g-%g RPM  SEAM +-6MS | SPECTROGRAM 0-%.1fK HZ OF TWO PLAYS, GREEN FIRING HARMONICS", name, e.Cylinders, e.Strokes, e.IdleRPM, e.MaxRPM, maxHz/1000)), 2, plotLabel, plotPill)
		for row, l := range loops {
			x, n, rate := l.Buf.Samples, l.Frames(), float64(o.Rate)
			top := head + row*(rowH+gap)
			seam := image.Rect(pad, top, pad+seamW, top+rowH)
			spec := image.Rect(seam.Max.X+pad, top, seam.Max.X+pad+specW, top+rowH)

			// Seam: the loop's last 6 ms, then its first 6 ms, as one continuous trace.
			half := int(0.006 * rate)
			fill(img, image.Rect(seam.Min.X, seam.Min.Y+rowH/2, seam.Max.X, seam.Min.Y+rowH/2+1), plotGrid)
			prev := -1
			for px := range seamW {
				i := (n - half + int(float64(px)/float64(seamW)*float64(2*half))) % n
				y := seam.Min.Y + int(math.Round((1-x[i])/2*float64(rowH-1)))
				if prev < 0 {
					prev = y
				}
				fill(img, image.Rect(seam.Min.X+px, min(prev, y), seam.Min.X+px+1, max(prev, y)+1), plotWave)
				prev = y
			}
			fill(img, image.Rect(seam.Min.X+seamW/2, seam.Min.Y, seam.Min.X+seamW/2+1, seam.Max.Y), plotSeam)

			// Spectrogram of two plays of the loop.
			bins := int(maxHz / rate * fftN)
			cols := make([][]float64, specW)
			peak := 1e-30
			for px := range specW {
				c := int((float64(px) + 0.5) / specW * float64(2*n))
				seg := make([]complex128, fftN)
				for i := range seg {
					hann := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/fftN)
					seg[i] = complex(hann*x[((c-fftN/2+i)%n+n)%n], 0)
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
				for py := range rowH {
					b := min(bins-1, int(float64(rowH-1-py)/float64(rowH)*float64(bins)))
					db := 10 * math.Log10(max(col[b], 1e-30)/peak)
					img.SetRGBA(spec.Min.X+px, top+py, heat(1+db/dbSpan))
				}
			}
			for k := 1.0; k <= 3; k++ {
				if hz := k * l.FiringHz; hz < maxHz {
					y := spec.Max.Y - 1 - int(hz/maxHz*float64(rowH))
					for px := 0; px < specW; px += 10 {
						fill(img, image.Rect(spec.Min.X+px, y, spec.Min.X+px+4, y+1), plotFire)
					}
				}
			}
			fill(img, image.Rect(spec.Min.X+specW/2, spec.Min.Y, spec.Min.X+specW/2+1, spec.Max.Y), plotSeam)
			mediacore.DrawLabel(img, image.Pt(spec.Min.X+6, top+6), strings.ToUpper(fmt.Sprintf("%s LOAD  %.0f RPM  %.1f HZ  %d CYCLES  %.3f S", loadName(l.OnLoad), l.RPM, l.FiringHz, l.Cycles, float64(n)/rate)), 2, plotLabel, plotPill)
		}
		if err := mediaexr.WritePNG(filepath.Join(dir, name+".png"), img); err != nil {
			t.Fatal(err)
		}
	}
}
