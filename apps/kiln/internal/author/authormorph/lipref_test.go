package authormorph

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

// The reference clip is a line spoken by a Klatt-style formant synthesizer from a phone script, so every phone's start and end is known exactly: a voiced source through cascaded formant resonators that glide between phones, nasal murmur, filtered noise for fricatives, voice bars, bursts and aspiration for stops.

type refClass int

const (
	refSil refClass = iota
	refVowel
	refApprox
	refNasal
	refFricU
	refFricV
	refStopU
	refStopV
)

// refPhoneSpec is a phone's acoustics: formant targets, and for noise its band and level in dB relative to the vowels.
type refPhoneSpec struct {
	class      refClass
	v          Viseme
	f1, f2, f3 float64
	noiseHz    float64
	noiseBW    float64
	noiseDB    float64
}

var refPhones = map[string]refPhoneSpec{
	"sil": {class: refSil, v: VisemeSIL},
	"AA":  {class: refVowel, v: VisemeAA, f1: 730, f2: 1090, f3: 2440},
	"AH":  {class: refVowel, v: VisemeAA, f1: 620, f2: 1200, f3: 2390},
	"EH":  {class: refVowel, v: VisemeE, f1: 530, f2: 1840, f3: 2480},
	"IY":  {class: refVowel, v: VisemeIH, f1: 280, f2: 2250, f3: 2950},
	"IH":  {class: refVowel, v: VisemeIH, f1: 390, f2: 1990, f3: 2550},
	"AO":  {class: refVowel, v: VisemeOH, f1: 570, f2: 860, f3: 2410},
	"OW":  {class: refVowel, v: VisemeOH, f1: 500, f2: 880, f3: 2400},
	"UW":  {class: refVowel, v: VisemeOU, f1: 310, f2: 870, f3: 2240},
	"R":   {class: refApprox, v: VisemeRR, f1: 320, f2: 1060, f3: 1450},
	"M":   {class: refNasal, v: VisemePP, f1: 250, f2: 1000, f3: 2200},
	"N":   {class: refNasal, v: VisemeNN, f1: 250, f2: 1500, f3: 2500},
	"F":   {class: refFricU, v: VisemeFF, noiseHz: 5000, noiseBW: 5000, noiseDB: -24},
	"DH":  {class: refFricV, v: VisemeTH, f1: 300, f2: 1600, f3: 2600, noiseHz: 4500, noiseBW: 4500, noiseDB: -28},
	"S":   {class: refFricU, v: VisemeSS, noiseHz: 6000, noiseBW: 2200, noiseDB: -12},
	"Z":   {class: refFricV, v: VisemeSS, f1: 250, f2: 1700, f3: 2600, noiseHz: 6000, noiseBW: 2200, noiseDB: -16},
	"SH":  {class: refFricU, v: VisemeCH, noiseHz: 2900, noiseBW: 1400, noiseDB: -10},
	"P":   {class: refStopU, v: VisemePP, noiseHz: 1000, noiseBW: 1800, noiseDB: -14},
	"B":   {class: refStopV, v: VisemePP, noiseHz: 1000, noiseBW: 1800, noiseDB: -18},
	"T":   {class: refStopU, v: VisemeDD, noiseHz: 4500, noiseBW: 3000, noiseDB: -12},
	"D":   {class: refStopV, v: VisemeDD, noiseHz: 4500, noiseBW: 3000, noiseDB: -16},
	"K":   {class: refStopU, v: VisemeKK, noiseHz: 2200, noiseBW: 1200, noiseDB: -12},
	"G":   {class: refStopV, v: VisemeKK, noiseHz: 2200, noiseBW: 1200, noiseDB: -16},
}

// refSeg is one phone of the script and its length in milliseconds.
type refSeg struct {
	phone string
	ms    float64
}

// refLine is the reference line: its text, whose spelling rules give exactly the script's visemes, and the script.
var refLine = struct {
	text   string
	script []refSeg
}{
	text: "Mama sees a big ship. Then go feed red fox food.",
	script: []refSeg{
		{"sil", 300},
		{"M", 70}, {"AA", 110}, {"M", 70}, {"AH", 80},
		{"S", 100}, {"IY", 110}, {"Z", 80},
		{"AH", 60},
		{"B", 75}, {"IH", 80}, {"G", 75},
		{"SH", 110}, {"IH", 80}, {"P", 90},
		{"sil", 350},
		{"DH", 60}, {"EH", 100}, {"N", 70},
		{"G", 75}, {"OW", 140},
		{"F", 90}, {"IY", 110}, {"D", 70},
		{"R", 70}, {"EH", 100}, {"D", 70},
		{"F", 90}, {"AO", 120}, {"K", 75}, {"S", 100},
		{"F", 90}, {"UW", 120}, {"D", 80},
		{"sil", 300},
	},
}

// refSpan is a stretch [start, end) seconds showing viseme v.
type refSpan struct {
	v          Viseme
	start, end float64
}

// refVoice is how the script is spoken: sample rate, pitch, formant scale (about 1.15 for a woman's shorter vocal tract), tempo as a factor on every phone's length, and whether the file is stereo.
type refVoice struct {
	name     string
	rate     int
	f0       float64
	formants float64
	tempo    float64
	stereo   bool
	// floorDB, when not 0, adds a constant noise floor this many dB under the vowels.
	floorDB float64
}

var refVoices = []refVoice{
	{name: "low voice, 16 kHz", rate: 16000, f0: 120, formants: 1, tempo: 1},
	{name: "high voice, fast, 44.1 kHz stereo", rate: 44100, f0: 210, formants: 1.15, tempo: 0.85, stereo: true},
	{name: "low voice, slow, 22.05 kHz", rate: 22050, f0: 100, formants: 0.95, tempo: 1.25},
	{name: "mid voice, noise floor at -40 dB, 48 kHz", rate: 48000, f0: 160, formants: 1.08, tempo: 1, floorDB: -40},
}

// refTruth merges the script's phones, at tempo, into viseme spans.
func refTruth(script []refSeg, tempo float64) []refSpan {
	var out []refSpan
	t := 0.0
	for _, s := range script {
		v := refPhones[s.phone].v
		e := t + s.ms*tempo/1000
		if len(out) > 0 && out[len(out)-1].v == v {
			out[len(out)-1].end = e
		} else {
			out = append(out, refSpan{v, t, e})
		}
		t = e
	}
	return out
}

// refResonator is Klatt's two-pole resonator with unity gain at DC.
type refResonator struct{ y1, y2 float64 }

func (r *refResonator) step(x, f, bw, rate float64) float64 {
	T := 1 / rate
	c := -math.Exp(-2 * math.Pi * bw * T)
	b := 2 * math.Exp(-math.Pi*bw*T) * math.Cos(2*math.Pi*f*T)
	a := 1 - b - c
	y := a*x + b*r.y1 + c*r.y2
	r.y2, r.y1 = r.y1, y
	return y
}

type refNoise struct{ seed uint32 }

func (n *refNoise) next() float64 {
	n.seed = n.seed*1664525 + 1013904223
	return float64(n.seed>>8)/float64(1<<24)*2 - 1
}

func refRMS(s []float64) float64 {
	var e float64
	for _, x := range s {
		e += x * x
	}
	return math.Sqrt(e / float64(max(1, len(s))))
}

// refSynth renders the script in voice y as mono samples.
func refSynth(script []refSeg, y refVoice) []float64 {
	fs := float64(y.rate)
	type span struct {
		spec   refPhoneSpec
		a, b   int
		prevF  [3]float64
		hasPrv bool
	}
	var spans []span
	n := 0
	var last [3]float64
	hasLast := false
	for _, s := range script {
		sp := refPhones[s.phone]
		sp.f1, sp.f2, sp.f3 = sp.f1*y.formants, sp.f2*y.formants, sp.f3*y.formants
		k := int(math.Round(s.ms * y.tempo / 1000 * fs))
		spans = append(spans, span{spec: sp, a: n, b: n + k, prevF: last, hasPrv: hasLast})
		n += k
		if sp.f1 > 0 {
			last, hasLast = [3]float64{sp.f1, sp.f2, sp.f3}, true
		} else if sp.class == refSil {
			hasLast = false
		}
	}

	// Voiced part: per-sample formants, bandwidths and voicing level.
	f := make([][3]float64, n)
	bw := make([][3]float64, n)
	av := make([]float64, n)
	vowel := make([]bool, n)
	for si, s := range spans {
		tgt := [3]float64{s.spec.f1, s.spec.f2, s.spec.f3}
		// Stops and voiceless fricatives keep the neighbouring vowels' formants so the voiced stream never jumps.
		if s.spec.f1 == 0 {
			tgt = s.prevF
			if !s.hasPrv && si+1 < len(spans) {
				nx := spans[si+1].spec
				tgt = [3]float64{nx.f1, nx.f2, nx.f3}
			}
		}
		from := tgt
		if s.hasPrv && s.spec.f1 > 0 {
			from = s.prevF
		}
		glide := int(0.035 * fs)
		for i := s.a; i < s.b; i++ {
			u := min(1, float64(i-s.a)/float64(glide))
			for k := range 3 {
				f[i][k] = from[k] + (tgt[k]-from[k])*u
			}
			bw[i] = [3]float64{80, 110, 160}
			switch s.spec.class {
			case refVowel:
				av[i], vowel[i] = 1, true
			case refApprox:
				av[i] = 0.7
			case refNasal:
				av[i] = 0.45
				bw[i] = [3]float64{100, 350, 450}
			case refFricV:
				av[i] = 0.25
			case refStopV:
				// The voice bar of the closure, then the release into the vowel.
				if float64(i-s.a) < 0.75*float64(s.b-s.a) {
					av[i] = 0.08
					f[i] = [3]float64{180, f[i][1], f[i][2]}
					bw[i] = [3]float64{150, 400, 500}
				} else {
					av[i] = 0.5
				}
			}
		}
	}
	// Smooth voicing on and off over 8 ms.
	ramp := int(0.008 * fs)
	smoothAV := make([]float64, n)
	var acc float64
	for i := range n {
		acc += av[i]
		if i >= ramp {
			acc -= av[i-ramp]
		}
		smoothAV[i] = acc / float64(min(i+1, ramp))
	}

	voiced := make([]float64, n)
	var rg refResonator
	var r [5]refResonator
	phase := 0.0
	prev := 0.0
	for i := range n {
		t := float64(i) / fs
		f0 := y.f0 * (1 - 0.06*t + 0.03*math.Sin(2*math.Pi*1.3*t))
		phase += f0 / fs
		x := 0.0
		if phase >= 1 {
			phase--
			x = 1
		}
		g := rg.step(x, 0, 100, fs)
		y := g * smoothAV[i]
		for k := range 3 {
			y = r[k].step(y, f[i][k], bw[i][k], fs)
		}
		y = r[3].step(y, 3500, 250, fs)
		y = r[4].step(y, 4500, 300, fs)
		voiced[i] = y - prev
		prev = y
	}
	var vs []float64
	for i := range n {
		if vowel[i] {
			vs = append(vs, voiced[i])
		}
	}
	ref := 0.12
	scale := ref / refRMS(vs)
	out := make([]float64, n)
	for i := range n {
		out[i] = voiced[i] * scale
	}

	// Noise parts: frication, bursts and aspiration, each shaped by its band and set to its level below the vowels.
	noise := &refNoise{seed: 2723}
	addNoise := func(a, b int, hz, bwHz, db float64) {
		if b <= a {
			return
		}
		seg := make([]float64, b-a)
		var r1, r2 refResonator
		for i := range seg {
			seg[i] = r2.step(r1.step(noise.next(), hz, bwHz, fs), hz, bwHz, fs)
		}
		g := ref * math.Pow(10, db/20) / max(1e-12, refRMS(seg))
		edge := min(int(0.006*fs), len(seg)/2)
		for i := range seg {
			w := 1.0
			if i < edge {
				w = float64(i) / float64(edge)
			} else if len(seg)-1-i < edge {
				w = float64(len(seg)-1-i) / float64(edge)
			}
			out[a+i] += seg[i] * g * w
		}
	}
	for si, s := range spans {
		switch s.spec.class {
		case refFricU, refFricV:
			addNoise(s.a, s.b, s.spec.noiseHz, s.spec.noiseBW, s.spec.noiseDB)
		case refStopU:
			rel := s.a + int(0.7*float64(s.b-s.a))
			burst := rel + int(0.012*fs)
			addNoise(rel, min(burst, s.b), s.spec.noiseHz, s.spec.noiseBW, s.spec.noiseDB)
			// Aspiration through the next vowel's upper formants until the stop ends.
			if si+1 < len(spans) && spans[si+1].spec.f2 > 0 {
				addNoise(burst, s.b, spans[si+1].spec.f2, 900, -24)
			}
		case refStopV:
			rel := s.a + int(0.75*float64(s.b-s.a))
			addNoise(rel, min(rel+int(0.01*fs), s.b), s.spec.noiseHz, s.spec.noiseBW, s.spec.noiseDB)
		}
	}
	if y.floorDB != 0 {
		g := ref * math.Pow(10, y.floorDB/20) * math.Sqrt(3)
		for i := range out {
			out[i] += g * noise.next()
		}
	}
	return out
}

// refSpans turns cues into viseme spans with boundaries midway between the cues of a change, the times lipOnsets uses.
func refSpans(cues []VisemeCue, duration float64) []refSpan {
	on := lipOnsets(cues)
	out := make([]refSpan, len(on))
	for i, o := range on {
		end := duration
		if i+1 < len(on) {
			end = on[i+1].t
		}
		out[i] = refSpan{o.v, o.t, end}
	}
	return out
}

func refAt(spans []refSpan, t float64) Viseme {
	for _, s := range spans {
		if t >= s.start && t < s.end {
			return s.v
		}
	}
	return VisemeSIL
}

// refAccuracy is the share of a 10 ms grid over the clip where pred shows the true viseme.
func refAccuracy(truth, pred []refSpan, duration float64) float64 {
	var hit, all int
	for t := 0.005; t < duration; t += 0.01 {
		all++
		if refAt(truth, t) == refAt(pred, t) {
			hit++
		}
	}
	return float64(hit) / float64(all)
}

// refBoundaryErrors pairs the spoken spans of truth and pred in order, which must show the same visemes, and returns how far each predicted start, and each end before a silence, is from the truth.
func refBoundaryErrors(truth, pred []refSpan) ([]float64, error) {
	spoken := func(spans []refSpan) (out []refSpan, endsAtSil []bool) {
		for i, s := range spans {
			if s.v != VisemeSIL {
				out = append(out, s)
				endsAtSil = append(endsAtSil, i+1 < len(spans) && spans[i+1].v == VisemeSIL)
			}
		}
		return out, endsAtSil
	}
	ts, tEnd := spoken(truth)
	ps, _ := spoken(pred)
	if len(ts) != len(ps) {
		return nil, fmt.Errorf("%d spoken visemes, want %d", len(ps), len(ts))
	}
	var errs []float64
	for i := range ts {
		if ts[i].v != ps[i].v {
			return nil, fmt.Errorf("viseme %d is %s, want %s", i, ps[i].v, ts[i].v)
		}
		errs = append(errs, math.Abs(ps[i].start-ts[i].start))
		if tEnd[i] {
			errs = append(errs, math.Abs(ps[i].end-ts[i].end))
		}
	}
	return errs, nil
}

// refSilenceEdges returns how far each true start and end of speech around a silence is from the nearest predicted one. A stop before a pause is silent until its release, so its end may also be heard where its closure begins.
func refSilenceEdges(truth, pred []refSpan) []float64 {
	nearest := func(ts []float64, spans []refSpan, on bool) float64 {
		best := math.Inf(1)
		for i := 1; i < len(spans); i++ {
			if (spans[i-1].v == VisemeSIL) == on && (spans[i].v == VisemeSIL) != on {
				for _, t := range ts {
					best = min(best, math.Abs(spans[i].start-t))
				}
			}
		}
		return best
	}
	var errs []float64
	for i := 1; i < len(truth); i++ {
		prev, cur := truth[i-1], truth[i]
		switch {
		case prev.v == VisemeSIL && cur.v != VisemeSIL:
			errs = append(errs, nearest([]float64{cur.start}, pred, true))
		case prev.v != VisemeSIL && cur.v == VisemeSIL:
			ts := []float64{cur.start}
			if slices.Contains(lipPlosiveSet, prev.v) {
				ts = append(ts, prev.start)
			}
			errs = append(errs, nearest(ts, pred, false))
		}
	}
	return errs
}

func refMedian(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	return s[len(s)/2]
}

func refPCM(y refVoice) sound.PCM {
	mono := refSynth(refLine.script, y)
	if !y.stereo {
		return sound.PCM{Samples: mono, SampleRate: y.rate, Channels: 1}
	}
	pcm := sound.PCM{SampleRate: y.rate, Channels: 2}
	for _, x := range mono {
		pcm.Samples = append(pcm.Samples, x, 0.8*x)
	}
	return pcm
}

func TestLipReferenceScriptMatchesSpelling(t *testing.T) {
	cues, err := TextToVisemes(refLine.text, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []Viseme
	for _, c := range cues {
		if c.Viseme != VisemeSIL && (len(got) == 0 || got[len(got)-1] != c.Viseme || c.Word != "") {
			got = append(got, c.Viseme)
		}
	}
	var want []Viseme
	for _, s := range refTruth(refLine.script, 1) {
		if s.v != VisemeSIL {
			want = append(want, s.v)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("spelling gives %v, script %v", got, want)
	}
}

// refAnalyse runs LipAudioCues on the reference line in voice y and returns the true and predicted viseme spans.
func refAnalyse(t *testing.T, y refVoice, text string) (truth, pred []refSpan, duration float64) {
	t.Helper()
	pcm := refPCM(y)
	duration = float64(pcm.Frames()) / float64(pcm.SampleRate)
	cues, rep, err := LipAudioCues(pcm, LipAudioOptions{Text: text, Smooth: DefaultLipAudioSmooth})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Aligned != (text != "") {
		t.Fatalf("%s: aligned %v", y.name, rep.Aligned)
	}
	return refTruth(refLine.script, y.tempo), refSpans(cues, duration), duration
}

// The tolerances the documentation states for kiln lip -audio -text: every viseme boundary within 60 ms of the reference line's phone timing, half within 25 ms, and 85% of the clip showing the right viseme.
func TestLipAudioReferenceTextBoundaries(t *testing.T) {
	for _, y := range refVoices {
		truth, pred, dur := refAnalyse(t, y, refLine.text)
		errs, err := refBoundaryErrors(truth, pred)
		if err != nil {
			t.Fatalf("%s: %v\npred %v", y.name, err, pred)
		}
		acc := refAccuracy(truth, pred, dur)
		worst := slices.Max(errs)
		t.Logf("%s: %d boundaries, median %.0f ms, worst %.0f ms, %.0f%% of frames right", y.name, len(errs), refMedian(errs)*1000, worst*1000, acc*100)
		if worst > 0.06+1e-6 || refMedian(errs) > 0.025+1e-6 || acc < 0.85 {
			t.Errorf("%s: worst boundary %.0f ms (want <= 60), median %.0f ms (want <= 25), %.0f%% of frames right (want >= 85)\npred %v", y.name, worst*1000, refMedian(errs)*1000, acc*100, pred)
		}
	}
}

// Without text speech starts and stops within 30 ms of the truth, and more than half the clip shows the right viseme.
func TestLipAudioReferenceRecognition(t *testing.T) {
	for _, y := range refVoices {
		truth, pred, dur := refAnalyse(t, y, "")
		edges := refSilenceEdges(truth, pred)
		acc := refAccuracy(truth, pred, dur)
		t.Logf("%s: speech edges within %.0f ms, %.0f%% of frames right", y.name, slices.Max(edges)*1000, acc*100)
		if slices.Max(edges) > 0.03+1e-6 || acc < 0.55 {
			t.Errorf("%s: speech edges within %.0f ms (want <= 30), %.0f%% of frames right (want >= 55)\npred %v", y.name, slices.Max(edges)*1000, acc*100, pred)
		}
	}
}

// A pause between words with no stop in it is never read as one without text, and from 80 ms on it shows as silence.
func TestLipAudioWordGapStaysSilent(t *testing.T) {
	for _, y := range refVoices[:2] {
		for _, gap := range []float64{60, 100, 140} {
			script := []refSeg{{"sil", 300}, {"AA", 250}, {"sil", gap}, {"EH", 250}, {"sil", 300}}
			pcm := sound.PCM{Samples: refSynth(script, y), SampleRate: y.rate, Channels: 1}
			dur := float64(pcm.Frames()) / float64(pcm.SampleRate)
			cues, _, err := LipAudioCues(pcm, LipAudioOptions{Smooth: DefaultLipAudioSmooth})
			if err != nil {
				t.Fatal(err)
			}
			pred := refSpans(cues, dur)
			mid := (0.3 + 0.25 + gap/2000) * y.tempo
			if gap*y.tempo >= 80 && refAt(pred, mid) != VisemeSIL {
				t.Errorf("%s, %.0f ms gap: %s mid-gap, want SIL\npred %v", y.name, gap, refAt(pred, mid), pred)
			}
			for _, s := range pred {
				if slices.Contains(lipPlosiveSet, s.v) {
					t.Errorf("%s, %.0f ms gap: plosive %v\npred %v", y.name, gap, s, pred)
				}
			}
		}
	}
}
