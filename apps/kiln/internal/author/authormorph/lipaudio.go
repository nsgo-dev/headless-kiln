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

// Lip sync from voice-over is heuristic: a transparent set of rules over energy, zero crossings and a band-pass filter bank, not a phoneme recognizer. It aims to open and close the mouth on time and rest it in silence; which mouth shape shows inside a voiced stretch is a rough guess unless -text supplies the order.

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
	hf3, hf5, mid, low []float64
	bands              [][]float64
	thr, peak          float64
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
	hold := max(1, int(math.Round(o.Smooth/LipAudioHop)))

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
		runs = lipMergeShort(lipLabelRuns(probs), probs, hold)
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
		hf3: make([]float64, frames), hf5: make([]float64, frames), mid: make([]float64, frames), low: make([]float64, frames),
		bands: make([][]float64, frames),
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
				f.hf3[i] += e[b]
			case fc >= 3000:
				f.hf3[i] += e[b]
			case fc < 500:
				f.low[i] += e[b]
			}
			if fc := lipBandCenters[b]; fc >= 2000 && fc < 4500 {
				f.mid[i] += e[b]
			}
		}
		if total > 0 {
			f.centroid[i] = wsum / total
			f.hf3[i] /= total
			f.hf5[i] /= total
			f.mid[i] /= total
			f.low[i] /= total
		}
		f.bands[i] = e
	}

	sorted := slices.Clone(f.db)
	slices.Sort(sorted)
	pct := func(p float64) float64 { return sorted[min(len(sorted)-1, int(p*float64(len(sorted))))] }
	f.peak = pct(0.98)
	f.thr = max(f.peak-35, pct(0.10)+10, -60)
	return f
}

func lipSigmoid(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// lipFormants estimates F1 and F2 as the two strongest peaks of the smoothed log band spectrum between 200 Hz and 3.2 kHz; a single peak returns it twice.
func lipFormants(e []float64) (f1, f2 float64, ok bool) {
	n := len(e)
	l := make([]float64, n)
	for b := range n {
		l[b] = math.Log(e[b] + 1e-14)
	}
	s := make([]float64, n)
	for b := range n {
		s[b] = (l[max(b-1, 0)] + 2*l[b] + l[min(b+1, n-1)]) / 4
	}
	type peak struct{ freq, level float64 }
	var peaks []peak
	ratio := lipBandCenters[1] / lipBandCenters[0]
	for b := 1; b < n-1; b++ {
		fc := lipBandCenters[b]
		if fc < 200 || fc > 3200 || s[b] <= s[b-1] || s[b] < s[b+1] {
			continue
		}
		// Parabolic interpolation in band index for a frequency between band centres.
		den := s[b-1] - 2*s[b] + s[b+1]
		d := 0.0
		if den < 0 {
			d = max(-0.5, min(0.5, 0.5*(s[b-1]-s[b+1])/den))
		}
		peaks = append(peaks, peak{fc * math.Pow(ratio, d), s[b]})
	}
	if len(peaks) == 0 {
		return 0, 0, false
	}
	slices.SortStableFunc(peaks, func(a, b peak) int {
		switch {
		case a.level > b.level:
			return -1
		case a.level < b.level:
			return 1
		}
		return 0
	})
	// The second formant is the strongest other peak at least 1.4 times away, so harmonic ripple around one formant does not count twice.
	a := peaks[0].freq
	for _, p := range peaks[1:] {
		if max(a, p.freq)/min(a, p.freq) >= 1.4 {
			return min(a, p.freq), max(a, p.freq), true
		}
	}
	return a, a, true
}

// lipFrameProbs turns features into a probability over AllVisemes per frame by these rules: level below the voice-activity threshold is silence; high zero-crossing rate with energy above 3 kHz is a fricative (SS when it reaches past 5 kHz, CH when it sits at 2-4.5 kHz, FF or TH when weak); a short burst with a high centroid and zero-crossing rate right after silence is a plosive, its place from the burst's spectral centroid (PP low, KK middle, DD high), with up to 80 ms of the closure before it; other voiced frames are vowels by their nearest (F1, F2) prototype, or NN when nearly all energy is below 500 Hz and the level is low.
func lipFrameProbs(f lipFeatures) [][]float64 {
	n := len(f.db)
	nv := len(AllVisemes)
	speech := func(i int) bool { return i >= 0 && i < n && f.db[i] > f.thr }
	burstLike := func(i int) bool { return f.centroid[i] > 1500 && f.zcr[i] > 0.15 }

	place := make([]int, n)
	burst := make([]bool, n)
	closure := make([]bool, n)
	for i := range n {
		if !speech(i) || speech(i-1) || !burstLike(i) {
			continue
		}
		run := 0
		for j := i; j < n && speech(j) && burstLike(j); j++ {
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
		for j := i; j < i+run; j++ {
			burst[j], place[j] = true, p
		}
		for j := i - 1; j >= max(0, i-8) && !speech(j); j-- {
			closure[j], place[j] = true, p
		}
	}

	out := make([][]float64, n)
	for i := range n {
		p := make([]float64, nv)
		plosives := func(mass float64) {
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
			pF := lipSigmoid((f.hf3[i]-0.4)/0.08) * lipSigmoid((f.zcr[i]-0.2)/0.04)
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
			p[lipIndex[VisemeRR]] += son * 0.05
			vowels := son * (0.9 - 0.8*nasal)
			if f1, f2, ok := lipFormants(f.bands[i]); ok {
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

func lipArgmax(p []float64) int {
	best := 0
	for k := 1; k < len(p); k++ {
		if p[k] > p[best] {
			best = k
		}
	}
	return best
}

// lipLabelRuns groups the per-frame most likely visemes into runs.
func lipLabelRuns(probs [][]float64) []lipRun {
	var runs []lipRun
	for i, p := range probs {
		v := lipArgmax(p)
		if len(runs) > 0 && runs[len(runs)-1].v == v {
			runs[len(runs)-1].end = i + 1
			continue
		}
		runs = append(runs, lipRun{start: i, end: i + 1, v: v})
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
