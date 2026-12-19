package authormeshcolorbake

import (
	"bytes"
	"image"
	"math"
	"strings"
	"testing"
)

func dpntWaveOpts() DynPaintOptions {
	return DynPaintOptions{
		Surface: DynPaintWaves, Radius: 0.15, Strength: 1, MaxDepth: 0.05, Frames: 21, FPS: 30, Substeps: -1, Size: 64,
		WaveSpeed: 1, WaveDamping: 0.04, WaveSpring: 0.2, WaveSmoothness: 0, WaveTimescale: 1, WaveFactor: 1,
	}
}

// dpntWaveBake runs an image waves bake and returns every height and normal frame in frame order.
func dpntWaveBake(t *testing.T, brush DynPaintBrush, opts DynPaintOptions) (heights, normals []*image.NRGBA, rep DynPaintReport) {
	t.Helper()
	opts.Format = DynPaintImage
	n := opts.Frames
	if opts.Final {
		n = 1
	}
	heights, normals = make([]*image.NRGBA, n), make([]*image.NRGBA, n)
	slot := func(f int) int {
		if opts.Final {
			return 0
		}
		return f - 1
	}
	opts.OnFrame = func(f int, img *image.NRGBA) error { heights[slot(f)] = img; return nil }
	opts.OnNormal = func(f int, img *image.NRGBA) error { normals[slot(f)] = img; return nil }
	rep, err := DynPaint(dpntTestCanvas(32, opts.Size), nil, brush, opts)
	if err != nil {
		t.Fatalf("DynPaint: %v", err)
	}
	for i := range heights {
		if heights[i] == nil || normals[i] == nil {
			t.Fatalf("frame %d not written", i+1)
		}
	}
	return heights, normals, rep
}

// dpntRingRadius is the mean distance in metres from the plane's centre of the height map's departure from rest, weighted by its size.
func dpntRingRadius(img *image.NRGBA, size int) float64 {
	var sum, wsum float64
	for y := range size {
		for x := range size {
			d := math.Abs(float64(img.Pix[img.PixOffset(x, y)]) - 128)
			fx, fz := 2*float64(x)/float64(size-1)-1, 2*float64(y)/float64(size-1)-1
			sum += d * math.Hypot(fx, fz)
			wsum += d
		}
	}
	if wsum == 0 {
		return 0
	}
	return sum / wsum
}

func TestDynPaintWavesUntouchedCanvasStaysFlat(t *testing.T) {
	opts := dpntWaveOpts()
	opts.Frames = 5
	// The brush passes a metre above the canvas, beyond its radius.
	heights, normals, rep := dpntWaveBake(t, DynPaintBrush{Path: [][3]float64{{-0.5, 1, 0}, {0.5, 1, 0}}}, opts)
	if rep.Painted != 0 || rep.MaxValue != 0 {
		t.Fatalf("untouched canvas reports painted=%d max=%v", rep.Painted, rep.MaxValue)
	}
	for f := range heights {
		for i := 0; i < len(heights[f].Pix); i += 4 {
			if !bytes.Equal(heights[f].Pix[i:i+4], []byte{128, 128, 128, 255}) || !bytes.Equal(normals[f].Pix[i:i+4], []byte{128, 128, 255, 255}) {
				t.Fatalf("frame %d texel %d is not at rest: height %v normal %v", f+1, i/4, heights[f].Pix[i:i+4], normals[f].Pix[i:i+4])
			}
		}
	}
}

func TestDynPaintWavesImpulseRingGrowsWithSpeed(t *testing.T) {
	impulse := DynPaintBrush{Path: [][3]float64{{0, 0, 0}}}
	radius := func(speed float64, frames int) float64 {
		opts := dpntWaveOpts()
		opts.WaveSpeed, opts.Frames, opts.Final = speed, frames, true
		heights, normals, rep := dpntWaveBake(t, impulse, opts)
		if rep.Painted == 0 || rep.WaveSteps == 0 {
			t.Fatalf("impulse did not disturb the canvas: %+v", rep)
		}
		if !bytes.Contains(normals[0].Pix, []byte{255}) && bytes.Count(normals[0].Pix, []byte{128, 128, 255, 255}) == opts.Size*opts.Size {
			t.Fatal("normal map is flat")
		}
		return dpntRingRadius(heights[0], opts.Size)
	}
	early, late := radius(1, 8), radius(1, 16)
	slow, fast := radius(0.5, 16), radius(2, 16)
	if !(late > early*1.2) {
		t.Fatalf("ring does not spread over time: %.3f m then %.3f m", early, late)
	}
	if !(slow < late && late < fast) || fast < slow*1.5 {
		t.Fatalf("ring radius does not grow with wave speed: 0.5 -> %.3f m, 1 -> %.3f m, 2 -> %.3f m", slow, late, fast)
	}
}

// dpntWaveEnergy is the simulation's kinetic plus link potential energy.
func dpntWaveEnergy(w *dpntWaveSim, speed float64) float64 {
	var e float64
	for i := range w.h {
		e += w.v[i] * w.v[i] / 2
		for k := w.nStart[i]; k < w.nStart[i+1]; k++ {
			s := (w.h[w.nIdx[k]] - w.h[i]) / w.nDist[k]
			e += speed * speed * s * s / 4
		}
	}
	return e
}

func TestDynPaintWavesDampingDrainsEnergyEveryFrame(t *testing.T) {
	const size = 48
	var samples []dpntSample
	var texIndex []int
	for y := range size {
		for x := range size {
			samples = append(samples, dpntSample{pos: [3]float64{float64(x) / (size - 1), 0, float64(y) / (size - 1)}, normal: [3]float64{0, 1, 0}})
			texIndex = append(texIndex, y*size+x)
		}
	}
	run := func(damping float64) []float64 {
		opts := dpntWaveOpts()
		opts.WaveDamping, opts.WaveSpring = damping, 0
		w := dpntNewGridWaveSim(samples, texIndex, size, false)
		c := size/2*size + size/2
		w.mix(c, 0.05, &opts)
		w.Reset()
		var es []float64
		for range 30 {
			w.advance(1.0/30, &opts)
			es = append(es, dpntWaveEnergy(w, opts.WaveSpeed))
		}
		return es
	}
	damped, free := run(0.3), run(0)
	for f := 1; f < len(damped); f++ {
		if !(damped[f] < damped[f-1]) {
			t.Fatalf("damped energy rose from %.6g to %.6g at frame %d", damped[f-1], damped[f], f+1)
		}
	}
	if last := len(free) - 1; !(damped[last] < free[last]*0.1) {
		t.Fatalf("damping 0.3 kept %.6g of energy against %.6g undamped", damped[last], free[last])
	}
}

func TestDynPaintWavesLoopCrossFadesIntoFirstFrame(t *testing.T) {
	// A still brush, so the longer bake moves it the same way.
	brush := DynPaintBrush{Path: [][3]float64{{0.3, 0, -0.2}}}
	opts := dpntWaveOpts()
	opts.Frames = 12
	plain, _, _ := dpntWaveBake(t, brush, opts)
	opts.Frames = 13
	longer, _, _ := dpntWaveBake(t, brush, opts)
	opts.Frames, opts.Loop = 12, 4
	looped, _, rep := dpntWaveBake(t, brush, opts)
	if rep.Loop != 4 || len(looped) != 12 {
		t.Fatalf("loop report %d with %d frames", rep.Loop, len(looped))
	}
	// The first frame continues the simulation past the last one, and the frames past the fade are untouched.
	if !bytes.Equal(looped[0].Pix, longer[12].Pix) {
		t.Fatal("first looped frame is not the frame after the last")
	}
	for f := 4; f < 12; f++ {
		if !bytes.Equal(looped[f].Pix, plain[f].Pix) {
			t.Fatalf("frame %d past the fade differs from the plain bake", f+1)
		}
	}
	if bytes.Equal(looped[2].Pix, plain[2].Pix) {
		t.Fatal("fade frame equals the plain bake")
	}
}

func TestDynPaintWavesWrapCarriesWavesAcrossEdges(t *testing.T) {
	brush := DynPaintBrush{Path: [][3]float64{{-0.95, 0, 0}}}
	opts := dpntWaveOpts()
	opts.WaveSpeed, opts.Frames, opts.Final = 2, 16, true
	edge := func(img *image.NRGBA) (d int) {
		for y := range opts.Size {
			d = max(d, int(math.Abs(float64(img.Pix[img.PixOffset(opts.Size-1, y)])-128)))
		}
		return d
	}
	open, _, _ := dpntWaveBake(t, brush, opts)
	opts.Wrap = true
	wrapped, _, _ := dpntWaveBake(t, brush, opts)
	if edge(open[0]) != 0 || edge(wrapped[0]) == 0 {
		t.Fatalf("far edge disturbance: open %d, wrapped %d", edge(open[0]), edge(wrapped[0]))
	}
}

func TestDynPaintWavesDeterministicAndVertexMorphs(t *testing.T) {
	brush := DynPaintBrush{Path: [][3]float64{{-0.6, 0, 0}, {0.6, 0, 0}}, Spline: true}
	opts := dpntWaveOpts()
	opts.Frames, opts.Wrap = 8, true
	a, an, _ := dpntWaveBake(t, brush, opts)
	b, bn, _ := dpntWaveBake(t, brush, opts)
	for f := range a {
		if !bytes.Equal(a[f].Pix, b[f].Pix) || !bytes.Equal(an[f].Pix, bn[f].Pix) {
			t.Fatalf("frame %d differs between runs", f+1)
		}
	}

	opts.Wrap, opts.Format = false, DynPaintVertex
	canvas := dpntTestCanvas(16, 64)
	rep, err := DynPaint(canvas, nil, brush, opts)
	if err != nil {
		t.Fatalf("vertex: %v", err)
	}
	d := canvas.Drawables[0]
	if rep.Morphs != 8 || rep.Animation == nil || len(rep.Animation.Times) != 8 || len(rep.Animation.Channels) != 1 || len(d.MorphTargetNames()) != 8 {
		t.Fatalf("vertex waves: morphs=%d anim=%+v names=%v", rep.Morphs, rep.Animation, d.MorphTargetNames())
	}
	var moved float32
	for _, p := range d.MorphTargets(0)[7].Positions {
		if p.X != 0 || p.Z != 0 {
			t.Fatalf("plane morph moves off its normal: %+v", p)
		}
		moved = max(moved, float32(math.Abs(float64(p.Y))))
	}
	if moved == 0 || float64(moved) > rep.MaxValue+1e-6 {
		t.Fatalf("last morph moves %v, report max %v", moved, rep.MaxValue)
	}
}

func TestDynPaintWavesRejectsBadOptions(t *testing.T) {
	brush := DynPaintBrush{Path: [][3]float64{{0, 0, 0}}}
	cases := map[string]func(o *DynPaintOptions){
		"wave speed":      func(o *DynPaintOptions) { o.WaveSpeed = -1 },
		"wave damping":    func(o *DynPaintOptions) { o.WaveDamping = 1.5 },
		"wave spring":     func(o *DynPaintOptions) { o.WaveSpring = -0.1 },
		"wave smoothness": func(o *DynPaintOptions) { o.WaveSmoothness = 11 },
		"wave timescale":  func(o *DynPaintOptions) { o.WaveTimescale = 4 },
		"wave factor":     func(o *DynPaintOptions) { o.WaveFactor = 3 },
		"wave clamp":      func(o *DynPaintOptions) { o.WaveClamp = -1 },
		"wave type":       func(o *DynPaintOptions) { o.WaveType = "splash" },
		"dissolve":        func(o *DynPaintOptions) { o.Dissolve = 1 },
		"below the":       func(o *DynPaintOptions) { o.Loop = 21 },
		"final and loop":  func(o *DynPaintOptions) { o.Loop, o.Final = 2, true },
		"image format":    func(o *DynPaintOptions) { o.Wrap, o.Format = true, DynPaintVertex },
		"at most":         func(o *DynPaintOptions) { o.Frames, o.Format = MaxDynPaintWaveMorphs+1, DynPaintVertex },
		"waves surface":   func(o *DynPaintOptions) { o.Surface, o.Loop = DynPaintPaint, 2 },
	}
	for want, mod := range cases {
		opts := dpntWaveOpts()
		mod(&opts)
		if _, err := DynPaint(dpntTestCanvas(4, 16), nil, brush, opts); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v", want, err)
		}
	}
}
