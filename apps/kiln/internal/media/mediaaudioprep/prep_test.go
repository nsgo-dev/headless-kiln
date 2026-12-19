package mediaaudioprep

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// framed returns a clip of lead seconds of -80 dBFS noise, a sine burst, and tail seconds of the same noise: something to trim, whose zero crossings are not trivial.
func framed(rate int, lead, body, tail float64) (*audioconv.Buffer, int, int) {
	nl, nb, nt := int(lead*float64(rate)), int(body*float64(rate)), int(tail*float64(rate))
	buf := &audioconv.Buffer{SampleRate: rate, Channels: 2, Samples: make([]float64, 2*(nl+nb+nt))}
	state := uint32(7)
	for i := range nl + nb + nt {
		state = state*1664525 + 1013904223
		v := FromDB(-80) * (float64(state)/float64(math.MaxUint32)*2 - 1)
		if i >= nl && i < nl+nb {
			v += 0.5 * math.Sin(2*math.Pi*440*float64(i-nl)/float64(rate)+1)
		}
		buf.Samples[2*i], buf.Samples[2*i+1] = v, v
	}
	return buf, nl, nl + nb
}

// atZeroCrossing reports whether frame i of m sits on a zero crossing and is the frame of the pair nearer zero.
func atZeroCrossing(m []float64, i int) bool {
	for _, j := range []int{i, i + 1} {
		if f, ok := crossing(m, j); ok && f == i {
			return true
		}
	}
	return false
}

func TestTrimKeepsSignalAndCutsAtZeroCrossings(t *testing.T) {
	const rate = 48000
	in, first, end := framed(rate, 0.3, 0.5, 0.4)
	thr := FromDB(-60)
	m := mono(in)
	// The first and last frames above the threshold.
	loudFirst, loudLast := -1, -1
	for i, v := range in.Samples {
		if math.Abs(v) > thr {
			if loudFirst < 0 {
				loudFirst = i / 2
			}
			loudLast = i / 2
		}
	}
	if loudFirst < first || loudLast >= end {
		t.Fatalf("loud frames %d..%d leak out of the burst %d..%d", loudFirst, loudLast, first, end)
	}
	preroll := rate / 100
	out, tr := Trim(in, thr, preroll)
	if tr.Silent {
		t.Fatal("trim found nothing above -60 dBFS")
	}
	if tr.Start > loudFirst || tr.End <= loudLast {
		t.Fatalf("trim kept %d..%d, losing loud frames %d..%d", tr.Start, tr.End, loudFirst, loudLast)
	}
	win := rate / 100
	if tr.Start < loudFirst-preroll-win-1 || tr.End > loudLast+1+win+1 {
		t.Errorf("trim kept %d..%d, more than the pre-roll and the zero-crossing search around %d..%d", tr.Start, tr.End, loudFirst, loudLast)
	}
	if got := out.Frames(); got != tr.End-tr.Start {
		t.Fatalf("trimmed clip has %d frames, want %d", got, tr.End-tr.Start)
	}
	if !atZeroCrossing(m, tr.Start) {
		t.Errorf("start cut %d is not at a zero crossing: %g %g %g", tr.Start, m[tr.Start-1], m[tr.Start], m[tr.Start+1])
	}
	if !atZeroCrossing(m, tr.End-1) {
		t.Errorf("end cut %d is not at a zero crossing: %g %g %g", tr.End-1, m[tr.End-2], m[tr.End-1], m[tr.End])
	}
	if out.Samples[0] != in.Samples[2*tr.Start] {
		t.Error("trimmed clip does not start with the source frame at the cut")
	}

	// A silent clip is left whole.
	silent := tone(rate, 1, 440, segment{-90, 0.5})
	if _, tr := Trim(silent, thr, preroll); !tr.Silent || tr.Start != 0 || tr.End != silent.Frames() {
		t.Errorf("silent clip trim = %+v, want it whole and Silent", tr)
	}
}

// loopSource is a 440 Hz tone plus a quieter fifth, cut so neither has a whole number of periods: looped as it is, it clicks.
func loopSource(rate int) *audioconv.Buffer {
	frames := int(1.013 * float64(rate))
	buf := &audioconv.Buffer{SampleRate: rate, Channels: 2, Samples: make([]float64, 2*frames)}
	for i := range frames {
		x := float64(i) / float64(rate)
		l := 0.4*math.Sin(2*math.Pi*440*x) + 0.15*math.Sin(2*math.Pi*660*x+0.3)
		r := 0.4*math.Sin(2*math.Pi*440*x+0.2) + 0.15*math.Sin(2*math.Pi*660*x)
		buf.Samples[2*i], buf.Samples[2*i+1] = l, r
	}
	return buf
}

func TestLoopSeamDiscontinuityDrops(t *testing.T) {
	const rate = 48000
	in := loopSource(rate)
	before := Seam(in, 0, in.Frames())
	if before.Seam < 20*before.Typical {
		t.Fatalf("source seam %.5f is not a click against its typical %.5f; the test signal is wrong", before.Seam, before.Typical)
	}
	for _, o := range []LoopOptions{{Crossfade: rate / 20}, {Auto: true}} {
		out, lr, err := Loop(in, o)
		if err != nil {
			t.Fatal(err)
		}
		after := Seam(out, lr.Start, lr.End)
		if after.Seam > 2*after.Typical || after.Seam > before.Seam/20 {
			t.Errorf("%+v: seam %.6f (typical %.6f), from %.5f before; want under twice the typical and a twentieth of before", o, after.Seam, after.Typical, before.Seam)
		}
		if !lr.ZeroCrossing {
			t.Errorf("%+v: no zero crossing found", o)
		}
		m := mono(in)
		e := lr.End
		crosses := (m[e-1] < 0) != (m[e] < 0) || m[e] == 0
		if !crosses || (m[e] >= m[e-1]) != (m[1] >= m[0]) {
			t.Errorf("%+v: loop end %d (%g, %g) does not cross zero with the head's slope", o, lr.End, m[lr.End-1], m[lr.End])
		}
		if lr.Start != 0 || out.Loop == nil || out.Loop.End != out.Frames() {
			t.Errorf("%+v: loop %d..%d over %d frames, want the whole clip", o, lr.Start, lr.End, out.Frames())
		}
		if o.Crossfade > 0 && (lr.End > in.Frames()-o.Crossfade || lr.End < in.Frames()-o.Crossfade-rate/100) {
			t.Errorf("crossfade loop end %d, want within 10 ms before %d", lr.End, in.Frames()-o.Crossfade)
		}
	}
	if _, _, err := Loop(tone(rate, 1, 440, segment{-6, 0.1}), LoopOptions{Crossfade: rate / 20}); err == nil {
		t.Error("a 100 ms clip took a 50 ms crossfade")
	}
}

func TestPrepareLoopWritesSmplRoundTrip(t *testing.T) {
	const rate = 44100
	out, rep, err := Prepare(loopSource(48000), Options{Rate: rate, Mono: true, Loop: &LoopSpec{CrossfadeSeconds: 0.05}, Normalize: true, TargetLUFS: -18, Ceiling: true, CeilingDBTP: -1, Name: "hum"})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Loop == nil || out.Loop == nil || rep.Rate != rate || rep.Channels != 1 {
		t.Fatalf("report %+v, loop %v", rep, out.Loop)
	}
	if rep.Loop.SeamAfterDB > rep.Loop.TypicalDB+10 || rep.Loop.SeamAfterDB > rep.Loop.SeamBeforeDB-30 {
		t.Errorf("seam after %.1f dB (typical %.1f, before %.1f)", rep.Loop.SeamAfterDB, rep.Loop.TypicalDB, rep.Loop.SeamBeforeDB)
	}
	var wav bytes.Buffer
	if err := audioconv.EncodeWAV(&wav, out); err != nil {
		t.Fatal(err)
	}
	back, err := audioconv.DecodeWAV(bytes.NewReader(wav.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if back.Loop == nil || *back.Loop != *out.Loop {
		t.Fatalf("smpl loop read back %v, wrote %v", back.Loop, out.Loop)
	}
	for i, s := range out.Samples {
		if got, want := back.Samples[i]*32768, math.Round(s*pcm16Scale); got != want {
			t.Fatalf("sample %d read back as %v, wrote %v", i, got, want)
		}
	}
	// A 16-bit clip nothing changes is written back as it was, without dither.
	again, rep2, err := Prepare(back, Options{Name: "hum"})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Dithered {
		t.Error("an unchanged 16-bit clip was dithered")
	}
	var wav2 bytes.Buffer
	if err := audioconv.EncodeWAV(&wav2, again); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wav.Bytes(), wav2.Bytes()) {
		t.Error("an unchanged 16-bit clip with its smpl loop did not round-trip byte for byte")
	}
}

func TestPrepareDeterministic(t *testing.T) {
	in, _, _ := framed(48000, 0.2, 0.6, 0.3)
	o := Options{Mono: true, Rate: 22050, Trim: true, TrimDB: -60, Preroll: 0.005, Loop: &LoopSpec{Auto: true}, Normalize: true, TargetLUFS: -16, Ceiling: true, CeilingDBTP: -1, Name: "burst"}
	encode := func() ([]byte, []byte) {
		out, rep, err := Prepare(in, o)
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if err := audioconv.EncodeWAV(&b, out); err != nil {
			t.Fatal(err)
		}
		r, err := json.Marshal(rep.Loop)
		if err != nil {
			t.Fatal(err)
		}
		return b.Bytes(), r
	}
	a, ra := encode()
	// Another clip processed between the two runs must not change the second.
	if _, _, err := Prepare(loopSource(48000), Options{Normalize: true, TargetLUFS: -20, Name: "other"}); err != nil {
		t.Fatal(err)
	}
	b, rb := encode()
	if !bytes.Equal(a, b) || !bytes.Equal(ra, rb) {
		t.Error("two runs of the same clip differ")
	}
	o.Name = "renamed"
	out, _, err := Prepare(in, o)
	if err != nil {
		t.Fatal(err)
	}
	var c bytes.Buffer
	if err := audioconv.EncodeWAV(&c, out); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a, c.Bytes()) {
		t.Error("the dither does not depend on the clip name")
	}
}

func TestQuantizeTPDF(t *testing.T) {
	// A constant a quarter of a step above zero averages to that quarter with TPDF dither, where rounding alone gives 0.
	const n = 200000
	buf := &audioconv.Buffer{SampleRate: 48000, Channels: 1, Samples: make([]float64, n)}
	for i := range buf.Samples {
		buf.Samples[i] = 0.25 / pcm16Scale
	}
	out, dithered := quantize(buf, 1, true)
	if !dithered {
		t.Fatal("not dithered")
	}
	var sum float64
	var hist [5]int
	for _, s := range out.Samples {
		k := math.Round(s * pcm16Scale)
		sum += k
		if k < -2 || k > 2 {
			t.Fatalf("dither moved a sample by %v steps, more than TPDF's two", k)
		}
		hist[int(k)+2]++
	}
	if mean := sum / n; math.Abs(mean-0.25) > 0.01 {
		t.Errorf("dithered mean = %.4f steps, want 0.25", mean)
	}
	if hist[0] != 0 || hist[1] == 0 || hist[3] == 0 {
		t.Errorf("histogram %v is not a triangular spread around 0", hist)
	}
}
