package mediaaudioprep

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

var (
	plotBG      = color.RGBA{18, 20, 26, 255}
	plotGrid    = color.RGBA{52, 56, 66, 255}
	plotWave    = color.RGBA{96, 186, 255, 255}
	plotOut     = color.RGBA{120, 226, 140, 255}
	plotCeiling = color.RGBA{240, 96, 80, 255}
	plotCut     = color.RGBA{250, 200, 70, 255}
	plotLabel   = color.RGBA{230, 232, 238, 255}
	plotPill    = color.RGBA{0, 0, 0, 170}
)

func fillRect(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

// panel is one waveform strip of a plot: amplitude -1..1 over its height.
type panel struct {
	img  *image.RGBA
	rect image.Rectangle
}

func (p panel) y(v float64) int {
	h := float64(p.rect.Dy())
	return p.rect.Min.Y + int(math.Round((1-v)/2*(h-1)))
}

func (p panel) hline(v float64, c color.RGBA, dashed bool) {
	y := p.y(v)
	for x := p.rect.Min.X; x < p.rect.Max.X; x++ {
		if !dashed || (x/6)%2 == 0 {
			p.img.SetRGBA(x, y, c)
		}
	}
}

func (p panel) vline(x int, c color.RGBA) {
	for y := p.rect.Min.Y; y < p.rect.Max.Y; y++ {
		if (y/4)%2 == 0 {
			p.img.SetRGBA(x, y, c)
		}
	}
}

// envelope draws the min..max of m over each pixel column from x0, with framesPerPx frames a column.
func (p panel) envelope(m []float64, x0 int, framesPerPx float64, c color.RGBA) {
	for px := 0; ; px++ {
		lo, hi := int(float64(px)*framesPerPx), int(float64(px+1)*framesPerPx)
		if lo >= len(m) || x0+px >= p.rect.Max.X {
			return
		}
		mn, mx := 1.0, -1.0
		for _, v := range m[lo:min(max(hi, lo+1), len(m))] {
			mn, mx = min(mn, v), max(mx, v)
		}
		for y := p.y(mx); y <= p.y(mn); y++ {
			p.img.SetRGBA(x0+px, y, c)
		}
	}
}

// samples draws m as a polyline with a dot per frame, pxPerFrame apart.
func (p panel) samples(m []float64, pxPerFrame float64, c color.RGBA) {
	for i := range m {
		x := p.rect.Min.X + int(math.Round(float64(i)*pxPerFrame))
		y := p.y(m[i])
		fillRect(p.img, image.Rect(x-1, y-1, x+2, y+2), c)
		if i+1 < len(m) {
			y2 := p.y(m[i+1])
			steps := max(1, int(pxPerFrame), abs(y2-y))
			for s := range steps {
				f := float64(s) / float64(steps)
				p.img.SetRGBA(x+int(f*pxPerFrame), y+int(math.Round(f*float64(y2-y))), c)
			}
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func newPlot(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fillRect(img, img.Bounds(), plotBG)
	return img
}

func label(img *image.RGBA, x, y int, s string) {
	mediacore.DrawLabel(img, image.Pt(x, y), s, 2, plotLabel, plotPill)
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func channel0(buf *audioconv.Buffer) []float64 {
	out := make([]float64, buf.Frames())
	for i := range out {
		out[i] = buf.Samples[i*buf.Channels]
	}
	return out
}

func lufsText(v float64) string {
	if math.IsInf(v, -1) {
		return "-INF"
	}
	return fmt.Sprintf("%.1f", v)
}

// TestPlotWaveforms renders the before and after waveforms of a normalize and trim and of a loop seam to $KILN_AUDIOPREP_PLOTS, for reviewing the processing by eye.
func TestPlotWaveforms(t *testing.T) {
	dir := os.Getenv("KILN_AUDIOPREP_PLOTS")
	if dir == "" {
		t.Skip("set KILN_AUDIOPREP_PLOTS to a directory to render the plots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const rate = 48000

	// A quiet impact with silence around it, normalized to -16 LUFS under -1 dBTP and trimmed at -60 dBFS.
	frames := int(1.2 * rate)
	in := &audioconv.Buffer{SampleRate: rate, Channels: 1, Samples: make([]float64, frames)}
	state := uint32(99)
	for i := range frames {
		state = state*1664525 + 1013904223
		v := FromDB(-75) * (float64(state)/float64(math.MaxUint32)*2 - 1)
		if x := float64(i)/rate - 0.32; x >= 0 && x < 0.55 {
			v += 0.11 * math.Exp(-7*x) * (math.Sin(2*math.Pi*180*x) + 0.6*math.Sin(2*math.Pi*1270*x+0.4)*math.Exp(-20*x))
		}
		in.Samples[i] = v
	}
	out, rep, err := Prepare(in, Options{Trim: true, TrimDB: -60, Preroll: 0.01, Normalize: true, TargetLUFS: -16, Ceiling: true, CeilingDBTP: -1, Name: "impact"})
	if err != nil {
		t.Fatal(err)
	}
	const w, ph = 1200, 300
	img := newPlot(w, 2*ph+30)
	top := panel{img, image.Rect(0, 0, w, ph)}
	bottom := panel{img, image.Rect(0, ph+30, w, 2*ph+30)}
	fpp := float64(frames) / w
	startPx := int(math.Round(rep.Trim.StartMs / 1000 * rate / fpp))
	endPx := int(math.Round((float64(frames) - rep.Trim.EndMs/1000*rate) / fpp))
	for _, p := range []panel{top, bottom} {
		p.hline(0, plotGrid, false)
		p.hline(FromDB(-1), plotCeiling, true)
		p.hline(-FromDB(-1), plotCeiling, true)
		p.vline(startPx, plotCut)
		p.vline(endPx, plotCut)
	}
	top.envelope(in.Samples, 0, fpp, plotWave)
	bottom.envelope(channel0(out), startPx, fpp, plotOut)
	label(img, 10, 10, fmt.Sprintf("BEFORE  %s LUFS  %.1f DBTP", lufsText(rep.LUFSBefore), rep.TruePeakBefore))
	after := fmt.Sprintf("AFTER  %s LUFS  %.1f DBTP  GAIN %+.1f DB", lufsText(rep.LUFSAfter), rep.TruePeakAfter, rep.GainDB)
	if rep.Limited {
		after += fmt.Sprintf("  LIMITER -%.1f DB", rep.LimiterReductionDB)
	}
	label(img, 10, ph+40, after+fmt.Sprintf("  TRIM %.0f + %.0f MS", rep.Trim.StartMs, rep.Trim.EndMs))
	writePNG(t, filepath.Join(dir, "normalize-trim.png"), img)

	// A loop seam: the last and first 3 ms of the loop played back to back, as the source would loop and after the crossfade.
	src := loopSource(rate)
	looped, lrep, err := Prepare(src, Options{Loop: &LoopSpec{CrossfadeSeconds: 0.05}, Name: "hum"})
	if err != nil {
		t.Fatal(err)
	}
	span := rate * 3 / 1000
	seamWindow := func(m []float64, end int) []float64 {
		return append(append([]float64(nil), m[end-span:end]...), m[:span]...)
	}
	mBefore := seamWindow(mono(src), src.Frames())
	mAfter := seamWindow(mono(looped), looped.Loop.End)
	for i := range mBefore {
		mBefore[i] /= 2
		mAfter[i] /= 2
	}
	img = newPlot(w, 2*ph+30)
	top = panel{img, image.Rect(0, 0, w, ph)}
	bottom = panel{img, image.Rect(0, ph+30, w, 2*ph+30)}
	pxf := float64(w-1) / float64(2*span-1)
	seamPx := int(math.Round((float64(span) - 0.5) * pxf))
	for _, p := range []panel{top, bottom} {
		p.hline(0, plotGrid, false)
		p.vline(seamPx, plotCut)
	}
	top.samples(mBefore, pxf, plotWave)
	bottom.samples(mAfter, pxf, plotOut)
	label(img, 10, 10, fmt.Sprintf("BEFORE  SEAM %.1f DB", lrep.Loop.SeamBeforeDB))
	label(img, 10, ph+40, fmt.Sprintf("AFTER CROSSFADE 50 MS  SEAM %.1f DB  TYPICAL %.1f DB", lrep.Loop.SeamAfterDB, lrep.Loop.TypicalDB))
	writePNG(t, filepath.Join(dir, "loop-seam.png"), img)
}
