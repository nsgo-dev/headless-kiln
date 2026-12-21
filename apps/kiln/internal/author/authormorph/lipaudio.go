package authormorph

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

// Lip sync from voice-over is rule-based, not a trained phoneme recognizer: transparent rules over energy, zero crossings, a band-pass filter bank and formants from linear prediction give each 10 ms frame a probability per viseme, and a Viterbi search turns those into timed visemes, either in the order -text gives (forced alignment) or freely from a loop of all visemes. On the synthesized reference line in lipref_test.go, whose phone timing is known, aligned boundaries land within 60 ms and half within 25 ms; without text, speech starts and stops within 30 ms and more than half the frames show the right viseme.

// Defaults of kiln lip -audio.
const (
	// LipAudioRate is the rate the voice-over is resampled to before analysis.
	LipAudioRate = 16000
	// LipAudioHop is the analysis frame step in seconds.
	LipAudioHop           = 0.01
	DefaultLipAudioSmooth = 0.05
	lipHopSamples         = 160
	lipWinSamples         = 320
)

// LipAudioOptions configure LipAudioCues.
type LipAudioOptions struct {
	// Text, when set, fixes the viseme order (from TextToVisemesLang) and the audio only times it.
	Text string
	// Lang is the language Text is read in, one of LipLangs; empty means English.
	Lang string
	// Smooth is the co-articulation window in seconds: the shortest a viseme holds and how long each change blends, centred on the boundary.
	Smooth float64
}

// LipAudioReport describes an analysis.
type LipAudioReport struct {
	AudioSeconds  float64 `json:"audioSeconds"`
	SampleRate    int     `json:"sampleRate"`
	AudioChannels int     `json:"audioChannels"`
	Frames        int     `json:"frames"`
	SpeechFrames  int     `json:"speechFrames"`
	// Aligned is true when the visemes came from Text and the audio only timed them.
	Aligned bool `json:"aligned"`
}

// lipBandCenters are the filter bank's centre frequencies: 24 log-spaced bands from 150 Hz to 7.2 kHz.
var lipBandCenters = func() []float64 {
	const n, lo, hi = 24, 150.0, 7200.0
	out := make([]float64, n)
	for i := range out {
		out[i] = lo * math.Pow(hi/lo, float64(i)/float64(n-1))
	}
	return out
}()

// lipVowels are rough adult (F1, F2) formant prototypes in Hz for the five vowel visemes.
var lipVowels = []struct {
	v      Viseme
	f1, f2 float64
}{
	{VisemeAA, 750, 1200},
	{VisemeE, 550, 1800},
	{VisemeIH, 320, 2300},
	{VisemeOH, 520, 900},
	{VisemeOU, 330, 800},
}

// lipFeatures are the per-frame measurements; frame i is centred at i*LipAudioHop seconds.
type lipFeatures struct {
	db, zcr, centroid  []float64
	hf2, hf5, mid, low []float64
	// f1, f2 and f3 are the first three formants in Hz from linear prediction, 0 where the frame is not speech or shows no such formant.
	f1, f2, f3 []float64
	thr, peak  float64
}

var lipIndex = func() map[Viseme]int {
	m := make(map[Viseme]int, len(AllVisemes))
	for i, v := range AllVisemes {
		m[v] = i
	}
	return m
}()

// LipAudioCues analyses voice-over pcm and returns timed viseme cues in lip's cue format, ready for BakeLipSyncGLB.
func LipAudioCues(pcm sound.PCM, o LipAudioOptions) ([]VisemeCue, LipAudioReport, error) {
	rep := LipAudioReport{SampleRate: pcm.SampleRate, AudioChannels: pcm.Channels}
	if pcm.Frames() == 0 || pcm.SampleRate <= 0 {
		return nil, rep, errors.New("the voice-over has no samples")
	}
	if math.IsNaN(o.Smooth) || math.IsInf(o.Smooth, 0) || o.Smooth < 0 {
		return nil, rep, fmt.Errorf("smooth must be finite and >= 0, got %v", o.Smooth)
	}
	mono := lipResample(animconstraints.SoundMono(pcm), pcm.SampleRate)
	rep.AudioSeconds = float64(pcm.Frames()) / float64(pcm.SampleRate)
	f := lipAnalyze(mono)
	probs := lipFrameProbs(f)
	rep.Frames = len(probs)
	for _, d := range f.db {
		if d > f.thr {
			rep.SpeechFrames++
		}
	}
	// Converting a huge float to int is implementation-defined, so the hold is clamped to the clip while it is still a float.
	hold := 1
	if h := math.Round(o.Smooth / LipAudioHop); h > 1 {
		hold = int(min(h, float64(len(probs))))
	}

	var runs []lipRun
	if strings.TrimSpace(o.Text) != "" {
		states, err := lipTextStates(o.Text, o.Lang)
		if err != nil {
			return nil, rep, err
		}
		path, err := lipAlign(probs, states, hold)
		if err != nil {
			return nil, rep, err
		}
		runs = lipPathRuns(path, states)
		rep.Aligned = true
	} else {
		runs = lipDecode(probs, hold)
	}
	return lipRunCues(runs, rep.AudioSeconds, o.Smooth), rep, nil
}

// lipResample low-passes and resamples mono to LipAudioRate.
func lipResample(mono []float64, rate int) []float64 {
	if rate == LipAudioRate {
		return mono
	}
	if rate > LipAudioRate {
		cut := 0.45 * LipAudioRate
		sound.ProcessSamples(mono, rate, 1, sound.LowPass(cut, 0), sound.LowPass(cut, 0))
	}
	return sound.ResamplePitch(sound.PCM{Samples: mono, SampleRate: rate, Channels: 1}, float64(rate)/LipAudioRate).Samples
}

// prefixSum returns the running sums of v, with a leading 0.
func lipPrefixSum(v []float64) []float64 {
	out := make([]float64, len(v)+1)
	for i, x := range v {
		out[i+1] = out[i] + x
	}
	return out
}

// lipAnalyze frames mono (at LipAudioRate) at 10 ms with 20 ms windows and measures level, zero-crossing rate and the filter bank's band energies.
func lipAnalyze(mono []float64) lipFeatures {
	n := len(mono)
	frames := n/lipHopSamples + 1
	window := func(ps []float64, i int) float64 {
		a := max(0, i*lipHopSamples-lipWinSamples/2)
		b := min(n, i*lipHopSamples+lipWinSamples/2)
		if b <= a {
			return 0
		}
		return (ps[b] - ps[a]) / float64(b-a)
	}

	sq := make([]float64, n)
	zc := make([]float64, n)
	for i, x := range mono {
		sq[i] = x * x
		if i > 0 && (x >= 0) != (mono[i-1] >= 0) {
			zc[i] = 1
		}
	}
	psq, pzc := lipPrefixSum(sq), lipPrefixSum(zc)

	nb := len(lipBandCenters)
	bandPS := make([][]float64, nb)
	for b, fc := range lipBandCenters {
		s := slices.Clone(mono)
		sound.ProcessSamples(s, LipAudioRate, 1, sound.BandPass(fc, 4), sound.BandPass(fc, 4))
		for i, x := range s {
			s[i] = x * x
		}
		bandPS[b] = lipPrefixSum(s)
	}

	f := lipFeatures{
		db: make([]float64, frames), zcr: make([]float64, frames), centroid: make([]float64, frames),
		hf2: make([]float64, frames), hf5: make([]float64, frames), mid: make([]float64, frames), low: make([]float64, frames),
		f1: make([]float64, frames), f2: make([]float64, frames), f3: make([]float64, frames),
	}
	for i := range frames {
		f.db[i] = max(-120, 10*math.Log10(window(psq, i)+1e-12))
		f.zcr[i] = window(pzc, i)
		e := make([]float64, nb)
		var total, wsum float64
		for b := range nb {
			e[b] = window(bandPS[b], i)
			total += e[b]
			wsum += e[b] * lipBandCenters[b]
			switch fc := lipBandCenters[b]; {
			case fc >= 5000:
				f.hf5[i] += e[b]
				f.hf2[i] += e[b]
			case fc >= 2000:
				f.hf2[i] += e[b]
			case fc < 500:
				f.low[i] += e[b]
			}
			if fc := lipBandCenters[b]; fc >= 2000 && fc < 4500 {
				f.mid[i] += e[b]
			}
		}
		if total > 0 {
			f.centroid[i] = wsum / total
			f.hf2[i] /= total
			f.hf5[i] /= total
			f.mid[i] /= total
			f.low[i] /= total
		}
	}

	sorted := slices.Clone(f.db)
	slices.Sort(sorted)
	pct := func(p float64) float64 { return sorted[min(len(sorted)-1, int(p*float64(len(sorted))))] }
	f.peak = pct(0.98)
	f.thr = max(f.peak-35, pct(0.10)+10, -60)
	lpc := newLipLPC()
	for i := range frames {
		if f.db[i] > f.thr {
			f.f1[i], f.f2[i], f.f3[i] = lpc.formants(mono, i*lipHopSamples)
		}
	}
	return f
}

func lipSigmoid(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// Formants come from linear prediction: an all-pole fit to each 25 ms window whose spectral envelope peaks at the vocal tract's resonances rather than at the voice's harmonics.
const (
	lipLPCOrder = 18
	lipLPCWin   = 400
	lipLPCStep  = 20.0
	lipLPCLo    = 150.0
	lipLPCHi    = 4000.0
)

// lipLPC holds the window and the envelope's cosine and sine tables, shared by every frame.
type lipLPC struct {
	win, buf, env []float64
	cos, sin      [][]float64
}

func newLipLPC() *lipLPC {
	l := &lipLPC{win: make([]float64, lipLPCWin), buf: make([]float64, lipLPCWin)}
	for n := range l.win {
		l.win[n] = 0.54 - 0.46*math.Cos(2*math.Pi*float64(n)/float64(lipLPCWin-1))
	}
	for hz := lipLPCLo; hz <= lipLPCHi; hz += lipLPCStep {
		w := 2 * math.Pi * hz / LipAudioRate
		c, s := make([]float64, lipLPCOrder+1), make([]float64, lipLPCOrder+1)
		for k := range c {
			c[k], s[k] = math.Cos(w*float64(k)), math.Sin(w*float64(k))
		}
		l.cos, l.sin = append(l.cos, c), append(l.sin, s)
	}
	l.env = make([]float64, len(l.cos))
	return l
}

// formants returns F1, F2 and F3 of the window of mono centred on sample c: the three lowest peaks of the prediction envelope at or above 200 Hz and up to 4 kHz, F2 at least 1.2 times F1 and F3 1.1 times F2, each 0 when there is none.
func (l *lipLPC) formants(mono []float64, c int) (f1, f2, f3 float64) {
	// Pre-emphasis flattens the voice's spectral tilt so the fit spends its poles on formants.
	prev := 0.0
	for n := range l.buf {
		j := c - lipLPCWin/2 + n
		x := 0.0
		if j >= 0 && j < len(mono) {
			x = mono[j]
		}
		l.buf[n] = (x - 0.97*prev) * l.win[n]
		prev = x
	}
	var r [lipLPCOrder + 1]float64
	for k := range r {
		for n := k; n < lipLPCWin; n++ {
			r[k] += l.buf[n] * l.buf[n-k]
		}
	}
	if r[0] < 1e-10 {
		return 0, 0, 0
	}
	r[0] *= 1 + 1e-9
	// Levinson-Durbin recursion for the predictor a, with a[0] = 1.
	var a, tmp [lipLPCOrder + 1]float64
	a[0] = 1
	e := r[0]
	for i := 1; i <= lipLPCOrder; i++ {
		acc := r[i]
		for j := 1; j < i; j++ {
			acc += a[j] * r[i-j]
		}
		k := -acc / e
		tmp = a
		for j := 1; j < i; j++ {
			a[j] = tmp[j] + k*tmp[i-j]
		}
		a[i] = k
		e *= 1 - k*k
		if e <= 0 {
			break
		}
	}
	// The log envelope -log|A(f)|^2 on a 20 Hz grid, its peaks refined by parabolic interpolation.
	env := l.env
	for g := range env {
		var re, im float64
		for k, ak := range a {
			re += ak * l.cos[g][k]
			im -= ak * l.sin[g][k]
		}
		env[g] = -math.Log(re*re + im*im + 1e-30)
	}
	for g := 1; g+1 < len(env); g++ {
		if env[g] <= env[g-1] || env[g] < env[g+1] {
			continue
		}
		hz := lipLPCLo + float64(g)*lipLPCStep
		if den := env[g-1] - 2*env[g] + env[g+1]; den < 0 {
			hz += lipLPCStep * max(-0.5, min(0.5, 0.5*(env[g-1]-env[g+1])/den))
		}
		switch {
		case hz < 200:
		case f1 == 0:
			f1 = hz
		case f2 == 0:
			if hz >= 1.2*f1 {
				f2 = hz
			}
		case hz >= 1.1*f2:
			return f1, f2, hz
		}
	}
	return f1, f2, 0
}

// lipFrameProbs turns features into a probability over AllVisemes per frame by these rules: level below the voice-activity threshold is silence; high zero-crossing rate with most energy above 2 kHz is a fricative (SS when it reaches past 5 kHz, CH when it sits at 2-4.5 kHz, FF or TH when weak); a closure, silence or a voice bar 20 dB under its surroundings, is a plosive, its place from the burst that releases it by the burst's spectral centroid (PP low, KK middle, DD high), with up to 80 ms of the closure before the burst and up to 50 ms of dying voice after a release before a pause, or unknown for a voice bar of 30 to 150 ms between speech that ends without one, while silence without a burst stays a pause; other voiced frames are vowels by their nearest (F1, F2) prototype, NN when nearly all energy is below 500 Hz and the level is low, or RR when the third formant drops under about 1.95 kHz.
func lipFrameProbs(f lipFeatures) [][]float64 {
	n := len(f.db)
	nv := len(AllVisemes)
	speech := func(i int) bool { return i >= 0 && i < n && f.db[i] > f.thr }
	burstLike := func(i int) bool { return f.centroid[i] > 1500 && f.zcr[i] > 0.15 }
	// A closure is silence, or a voice bar: a level at least 20 dB under the loudest frame within 100 ms with nearly all its energy under 500 Hz.
	localMax := make([]float64, n)
	for i := range n {
		localMax[i] = slices.Max(f.db[max(0, i-10):min(n, i+11)])
	}
	closed := func(i int) bool {
		return i < 0 || i >= n || !speech(i) || (f.db[i] < localMax[i]-20 && f.low[i] > 0.9)
	}

	// releaseTail is how many frames from s are the voice a stop before a pause releases into and that dies away within 50 ms, frames that belong to the stop rather than to a sound of their own; 0 when speech goes on.
	releaseTail := func(s int) int {
		k := 0
		for k < 5 && !closed(s+k) {
			k++
		}
		// A pause is a closure longer than any stop holds, 150 ms.
		for j := s + k; j <= s+k+15; j++ {
			if j >= n {
				break
			}
			if !closed(j) {
				return 0
			}
		}
		return k
	}
	// place is the plosive viseme index of a burst or closure frame, -1 when no burst tells it.
	place := make([]int, n)
	burst := make([]bool, n)
	closure := make([]bool, n)
	for i := range n {
		if closed(i) || !closed(i-1) || !burstLike(i) {
			continue
		}
		run := 0
		for j := i; j < n && !closed(j) && burstLike(j); j++ {
			run++
		}
		if run > 3 {
			continue
		}
		p := lipIndex[VisemeDD]
		switch {
		case f.centroid[i] < 1800:
			p = lipIndex[VisemePP]
		case f.centroid[i] < 3200:
			p = lipIndex[VisemeKK]
		}
		tail := releaseTail(i + run)
		for j := i; j < i+run+tail; j++ {
			burst[j], place[j] = true, p
		}
		for j := i - 1; j >= max(0, i-8) && closed(j); j-- {
			closure[j], place[j] = true, p
		}
	}
	// A voice bar of 30 to 150 ms between speech is a stop even when its release makes no burst, as voiced stops often do. A gap of true silence without a burst stays a pause between words.
	for i := 1; i < n; {
		if !closed(i) || closed(i-1) {
			i++
			continue
		}
		e := i
		voiceBar := false
		for e < n && closed(e) {
			voiceBar = voiceBar || speech(e)
			e++
		}
		if voiceBar && e < n && e-i >= 3 && e-i <= 15 && !slices.Contains(closure[i:e], true) {
			for j := i; j < e; j++ {
				closure[j], place[j] = true, -1
			}
			for j := e; j < e+releaseTail(e); j++ {
				burst[j], place[j] = true, -1
			}
		}
		i = e
	}

	out := make([][]float64, n)
	for i := range n {
		p := make([]float64, nv)
		plosives := func(mass float64) {
			if place[i] < 0 {
				p[lipIndex[VisemePP]] += mass * 0.4
				p[lipIndex[VisemeDD]] += mass * 0.3
				p[lipIndex[VisemeKK]] += mass * 0.3
				return
			}
			for _, v := range []Viseme{VisemePP, VisemeDD, VisemeKK} {
				p[lipIndex[v]] += mass * 0.15
			}
			p[place[i]] += mass * 0.55
		}
		switch {
		case closure[i]:
			plosives(0.85)
			p[0] = 0.15
		case burst[i]:
			plosives(0.85)
			p[0] = 0.05
			for k := 1; k < nv; k++ {
				p[k] += 0.1 / float64(nv-1)
			}
		default:
			pS := lipSigmoid((f.thr - f.db[i]) / 1.5)
			pF := lipSigmoid((f.hf2[i]-0.35)/0.06) * lipSigmoid((f.zcr[i]-0.2)/0.04)
			sp := 1 - pS
			p[0] = pS

			weak := lipSigmoid(((f.peak - 18) - f.db[i]) / 3)
			ss, ch := f.hf5[i], f.mid[i]
			if ss+ch > 0 {
				ss, ch = ss/(ss+ch), ch/(ss+ch)
			} else {
				ss, ch = 0.5, 0.5
			}
			p[lipIndex[VisemeSS]] += sp * pF * (1 - weak) * ss
			p[lipIndex[VisemeCH]] += sp * pF * (1 - weak) * ch
			p[lipIndex[VisemeFF]] += sp * pF * weak * 0.55
			p[lipIndex[VisemeTH]] += sp * pF * weak * 0.45

			son := sp * (1 - pF)
			nasal := lipSigmoid((f.low[i]-0.85)/0.04) * lipSigmoid(((f.peak-12)-f.db[i])/3)
			p[lipIndex[VisemeNN]] += son * (0.05 + 0.8*nasal)
			// A third formant pulled down under about 1.95 kHz is the mark of r.
			rr := 0.0
			if f.f3[i] > 0 {
				rr = lipSigmoid((1950-f.f3[i])/120) * (1 - nasal)
			}
			p[lipIndex[VisemeRR]] += son * (0.05 + 0.75*rr)
			vowels := son * (0.9 - 0.8*nasal - 0.75*rr)
			if f1, f2 := f.f1[i], f.f2[i]; f1 > 0 {
				if f2 == 0 {
					f2 = f1
				}
				const sigma = 0.22
				w := make([]float64, len(lipVowels))
				var sum float64
				for k, pr := range lipVowels {
					d1, d2 := math.Log(f1/pr.f1), math.Log(f2/pr.f2)
					w[k] = math.Exp(-(d1*d1 + d2*d2) / (2 * sigma * sigma))
					sum += w[k]
				}
				// A shared floor keeps voiced frames clearly vowels for the aligner even when the formants miss every prototype.
				for k, pr := range lipVowels {
					share := 1 / float64(len(lipVowels))
					if sum > 1e-12 {
						share = 0.7*w[k]/sum + 0.3/float64(len(lipVowels))
					}
					p[lipIndex[pr.v]] += vowels * share
				}
			} else {
				p[lipIndex[VisemeAA]] += vowels
			}
		}
		// A floor keeps every class reachable for the aligner.
		var sum float64
		for _, x := range p {
			sum += x
		}
		for k := range p {
			p[k] = 0.97*p[k]/sum + 0.03/float64(nv)
		}
		out[i] = p
	}
	return out
}

// lipRun is a stretch of frames [start, end) showing viseme index v.
type lipRun struct {
	start, end, v int
	word          string
}

// lipSwitchLogP is the log probability of changing viseme between two frames when no text gives the order, a cost that keeps a stray frame or two from starting a viseme of their own.
const lipSwitchLogP = -4.0

// lipDecodeMaxHold caps the hold the Viterbi search itself enforces, 250 ms, since its states and back pointers grow with the hold.
const lipDecodeMaxHold = 25

// lipDecode recognizes visemes without text: a Viterbi search over a loop of every viseme for the sequence that maximizes the summed log probability of each frame's viseme, where each viseme holds for at least hold frames, the -smooth window, and every change costs lipSwitchLogP. A hold over lipDecodeMaxHold is met by folding shorter runs into their neighbours after the search.
func lipDecode(probs [][]float64, hold int) []lipRun {
	T, nv := len(probs), len(AllVisemes)
	dh := max(1, min(hold, lipDecodeMaxHold, T))
	first := make([]int, nv+1)
	for v := range nv {
		first[v+1] = first[v] + dh
	}
	N := first[nv]
	vOf := make([]int, N)
	for v := range nv {
		for k := first[v]; k < first[v+1]; k++ {
			vOf[k] = v
		}
	}
	last := func(v int) int { return first[v+1] - 1 }

	ninf := math.Inf(-1)
	cur, next := make([]float64, N), make([]float64, N)
	for k := range cur {
		cur[k] = ninf
	}
	for v := range nv {
		cur[first[v]] = math.Log(probs[0][v])
	}
	// back holds, per frame and sub-state, where the path came from: 0 the same sub-state, 1 the previous one, 2+v the last sub-state of viseme v.
	back := make([][]uint8, T)
	for i := 1; i < T; i++ {
		// The best and second best visemes to leave, so entering one never comes from itself.
		b1, b2 := -1, -1
		for v := range nv {
			switch x := cur[last(v)]; {
			case b1 < 0 || x > cur[last(b1)]:
				b1, b2 = v, b1
			case b2 < 0 || x > cur[last(b2)]:
				b2 = v
			}
		}
		bk := make([]uint8, N)
		for k := range N {
			v := vOf[k]
			best, from := ninf, uint8(0)
			if k == last(v) {
				best = cur[k]
			}
			if k > first[v] {
				if cur[k-1] > best {
					best, from = cur[k-1], 1
				}
			} else {
				src := b1
				if src == v {
					src = b2
				}
				if x := cur[last(src)] + lipSwitchLogP; x > best {
					best, from = x, uint8(2+src)
				}
			}
			next[k] = best
			if best > ninf {
				next[k] += math.Log(probs[i][v])
			}
			bk[k] = from
		}
		back[i] = bk
		cur, next = next, cur
	}

	// End in a viseme that has held its minimum, unless the audio is too short for any.
	end := -1
	for v := range nv {
		if k := last(v); !math.IsInf(cur[k], -1) && (end < 0 || cur[k] > cur[end]) {
			end = k
		}
	}
	if end < 0 {
		for k := range N {
			if end < 0 || cur[k] > cur[end] {
				end = k
			}
		}
	}
	path := make([]int, T)
	for i, k := T-1, end; i >= 0; i-- {
		path[i] = vOf[k]
		if i == 0 {
			break
		}
		switch b := back[i][k]; b {
		case 0:
		case 1:
			k--
		default:
			k = last(int(b) - 2)
		}
	}
	var runs []lipRun
	for i, v := range path {
		if len(runs) > 0 && runs[len(runs)-1].v == v {
			runs[len(runs)-1].end = i + 1
			continue
		}
		runs = append(runs, lipRun{start: i, end: i + 1, v: v})
	}
	if hold > dh {
		runs = lipMergeShort(runs, probs, hold)
	}
	return runs
}

// lipMergeShort folds runs shorter than hold frames, shortest first, into the neighbour whose viseme those frames favour more.
func lipMergeShort(runs []lipRun, probs [][]float64, hold int) []lipRun {
	for len(runs) > 1 {
		k := -1
		for i, r := range runs {
			if r.end-r.start < hold && (k < 0 || r.end-r.start < runs[k].end-runs[k].start) {
				k = i
			}
		}
		if k < 0 {
			break
		}
		mass := func(v int) float64 {
			var s float64
			for i := runs[k].start; i < runs[k].end; i++ {
				s += probs[i][v]
			}
			return s
		}
		into := k - 1
		if k == 0 || (k+1 < len(runs) && mass(runs[k+1].v) > mass(runs[k-1].v)) {
			into = k + 1
		}
		runs[into].start, runs[into].end = min(runs[into].start, runs[k].start), max(runs[into].end, runs[k].end)
		runs = slices.Delete(runs, k, k+1)
		// Join neighbours that now show the same viseme.
		for i := len(runs) - 1; i > 0; i-- {
			if runs[i].v == runs[i-1].v {
				runs[i-1].end = runs[i].end
				runs = slices.Delete(runs, i, i+1)
			}
		}
	}
	return runs
}

// lipState is one step of the text's viseme sequence; optional steps are silences the audio may skip.
type lipState struct {
	v        int
	optional bool
	word     string
}

// lipTextStates turns text into the viseme order TextToVisemesLang gives it, with an optional silence at each end, at each pause and between words.
func lipTextStates(text, lang string) ([]lipState, error) {
	cues, _, err := TextToVisemesLang(text, lang, 0)
	if err != nil {
		return nil, err
	}
	states := []lipState{{v: 0, optional: true}}
	addSil := func() {
		if states[len(states)-1].v != 0 {
			states = append(states, lipState{v: 0, optional: true})
		}
	}
	for _, c := range cues {
		if c.Viseme == VisemeSIL {
			addSil()
			continue
		}
		if c.Word != "" {
			addSil()
		}
		states = append(states, lipState{v: lipIndex[c.Viseme], word: c.Word})
	}
	addSil()
	return states, nil
}

// lipAlign is dynamic time warping of the state sequence against the frames: a monotonic path that visits every required state in order for at least its minimum frames (hold, or 3 for silences) and maximizes the summed log probability of each frame's state.
func lipAlign(probs [][]float64, states []lipState, hold int) ([]int, error) {
	T, S := len(probs), len(states)
	required := 0
	for _, s := range states {
		if !s.optional {
			required++
		}
	}
	if required > T {
		return nil, fmt.Errorf("the text has %d visemes but the audio only %d frames of %g s", required, T, LipAudioHop)
	}
	if required*hold > T {
		hold = max(1, T/required)
	}
	silHold := max(3, hold)
	first := make([]int, S+1)
	for j, s := range states {
		m := hold
		if s.v == 0 {
			m = silHold
		}
		first[j+1] = first[j] + m
	}
	N := first[S]
	last := func(j int) int { return first[j+1] - 1 }
	stateOf := make([]int, N)
	for j := range S {
		for k := first[j]; k < first[j+1]; k++ {
			stateOf[k] = j
		}
	}

	ninf := math.Inf(-1)
	cur, next := make([]float64, N), make([]float64, N)
	for k := range cur {
		cur[k] = ninf
	}
	// back holds, per frame and sub-state, where the path came from: 0 itself, 1 the previous sub-state, 2 the last sub-state of the state before, 3 that of the state two back across an optional one.
	back := make([][]uint8, T)
	logp := func(i, k int) float64 { return math.Log(probs[i][states[stateOf[k]].v]) }
	cur[first[0]] = logp(0, first[0])
	if states[0].optional && S > 1 {
		cur[first[1]] = logp(0, first[1])
	}
	for i := 1; i < T; i++ {
		b := make([]uint8, N)
		for k := range N {
			j := stateOf[k]
			best, from := ninf, uint8(0)
			if k == last(j) {
				best = cur[k]
			}
			if k > first[j] {
				if cur[k-1] > best {
					best, from = cur[k-1], 1
				}
			} else {
				if j >= 1 && cur[last(j-1)] > best {
					best, from = cur[last(j-1)], 2
				}
				if j >= 2 && states[j-1].optional && cur[last(j-2)] > best {
					best, from = cur[last(j-2)], 3
				}
			}
			next[k] = best
			if best > ninf {
				next[k] += logp(i, k)
			}
			b[k] = from
		}
		back[i] = b
		cur, next = next, cur
	}

	end := last(S - 1)
	if states[S-1].optional && S > 1 && cur[last(S-2)] > cur[end] {
		end = last(S - 2)
	}
	if math.IsInf(cur[end], -1) {
		return nil, errors.New("the text cannot be aligned to the audio")
	}
	path := make([]int, T)
	k := end
	for i := T - 1; i >= 0; i-- {
		path[i] = stateOf[k]
		if i == 0 {
			break
		}
		j := stateOf[k]
		switch back[i][k] {
		case 1:
			k--
		case 2:
			k = last(j - 1)
		case 3:
			k = last(j - 2)
		}
	}
	return path, nil
}

// lipPathRuns groups an aligned state path into runs.
func lipPathRuns(path []int, states []lipState) []lipRun {
	var runs []lipRun
	prev := -1
	for i, j := range path {
		if j == prev {
			runs[len(runs)-1].end = i + 1
			continue
		}
		prev = j
		s := states[j]
		if len(runs) > 0 && runs[len(runs)-1].v == s.v {
			runs[len(runs)-1].end = i + 1
			continue
		}
		runs = append(runs, lipRun{start: i, end: i + 1, v: s.v, word: s.word})
	}
	return runs
}

func lipRound6(x float64) float64 { return math.Round(x*1e6) / 1e6 }

// lipRunCues keys each run at its ends, inset by half the smooth window (at most half the run), so SampleLipSyncCurves blends each change over smooth seconds centred on the boundary.
func lipRunCues(runs []lipRun, duration, smooth float64) []VisemeCue {
	var cues []VisemeCue
	for i, r := range runs {
		s := max(0, (float64(r.start)-0.5)*LipAudioHop)
		e := min(duration, (float64(r.end)-0.5)*LipAudioHop)
		if i == len(runs)-1 {
			e = duration
		}
		e = max(e, s)
		a := min(smooth/2, (e-s)/2)
		tin, tout := s+a, e-a
		if i == 0 {
			tin = 0
		}
		if i == len(runs)-1 {
			tout = e
		}
		v := AllVisemes[r.v]
		cues = append(cues, VisemeCue{Time: lipRound6(tin), Viseme: v, Word: r.word})
		if tout > tin+1e-9 {
			cues = append(cues, VisemeCue{Time: lipRound6(tout), Viseme: v})
		}
	}
	return cues
}
