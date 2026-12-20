package mediababble

import (
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// DefaultSpeed is the default reveal rate in characters per second, the pace of a typical RPG text box.
const DefaultSpeed = 30

// Options are how a line is revealed and rendered.
type Options struct {
	// Speed is the typewriter's reveal rate in characters per second.
	Speed float64
	// Every makes blip mode sound only every Every-th voiced glyph, counting from the first; 1 sounds each.
	Every int
	// Pauses are the typewriter's punctuation pauses: a step multiplier after each rune; nil pauses nowhere.
	Pauses map[rune]float32
	// Rate is the sample rate in Hz.
	Rate int
	// Seed varies the letters' pitches and the noise; the same text, voice, options and seed give the same samples.
	Seed uint64
}

// DefaultOptions are the options kiln babble starts from.
func DefaultOptions() Options {
	return Options{Speed: DefaultSpeed, Every: 1, Pauses: DefaultPauses(), Rate: 44100, Seed: 1}
}

// Validate reports the first option out of range, named as its flag.
func (o Options) Validate() error {
	switch {
	case !(o.Speed >= 1 && o.Speed <= 1000):
		return fmt.Errorf("speed must be 1..1000 characters per second, got %g", o.Speed)
	case o.Every < 1:
		return fmt.Errorf("every must be at least 1, got %d", o.Every)
	case o.Rate < 8000 || o.Rate > 192000:
		return fmt.Errorf("rate must be 8000..192000 Hz, got %d", o.Rate)
	}
	return nil
}

// Event is one sound of a line: a blip or a syllable.
type Event struct {
	// Glyphs are the indices of the glyphs it voices, the first being the one whose reveal starts it.
	Glyphs []int `json:"glyphs"`
	// Text is the voiced glyphs' text.
	Text string `json:"text"`
	// Start and End are seconds from the line's start; End is Start plus Frames samples.
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	// StartFrame and Frames place it in the line's samples.
	StartFrame int `json:"startFrame"`
	Frames     int `json:"frames"`
	// Pitch is the fundamental in Hz it starts at, and Glide the change in semitones over it, including a question's rise or a statement's fall.
	Pitch float64 `json:"pitch"`
	Glide float64 `json:"glide"`
	// Vowel is the vowel whose formants colour it.
	Vowel string `json:"vowel"`
	// Onset is the consonant burst in front of a syllable, empty for none.
	Onset string `json:"onset,omitempty"`
	// Inflection is "question", "exclaim" or "statement" for the last sound before such punctuation.
	Inflection string `json:"inflection,omitempty"`
}

// Result is a synthesized line.
type Result struct {
	Glyphs []Glyph
	Events []Event
	// Buf is the line's mono samples, peaking near 0.8, before any loudness normalization.
	Buf *audioconv.Buffer
}

// Tail is the silence in seconds after the line's last sound or reveal.
const Tail = 0.08

// formants are F1..F3 in Hz of each vowel for a scale of 1.
var formants = map[byte][3]float64{
	'a': {800, 1200, 2500},
	'e': {500, 1900, 2550},
	'i': {320, 2300, 3000},
	'o': {500, 900, 2400},
	'u': {350, 800, 2300},
	0:   {550, 1500, 2500},
}

// hash64 hashes seed and the parts, so a sound depends only on what it voices.
func hash64(seed uint64, parts ...string) uint64 {
	h := fnv.New64a()
	var b [8]byte
	for i := range b {
		b[i] = byte(seed >> (8 * i))
	}
	h.Write(b[:])
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return h.Sum64()
}

// unit maps a hash to [-1, 1].
func unit(h uint64) float64 {
	return float64(h>>11)/float64(uint64(1)<<52) - 1
}

// letterPitch is the pitch the voice gives to key: a fixed offset within PitchVar semitones, whole semitones for a stepped voice.
func letterPitch(v Voice, seed uint64, key string) float64 {
	st := unit(hash64(seed, "pitch", key)) * v.PitchVar
	if v.Steps {
		st = math.Round(st)
	}
	return v.Pitch * math.Pow(2, st/12)
}

// inflection is the punctuation that ends the run of glyphs after index i up to the next voiced glyph: "question", "exclaim", "statement" or "".
func inflection(glyphs []Glyph, i int) string {
	for j := i + 1; j < len(glyphs); j++ {
		g := glyphs[j]
		if !g.Icon && voiced(g.Rune) {
			return ""
		}
		switch g.Rune {
		case '?', '？', '¿':
			return "question"
		case '!', '！', '¡':
			return "exclaim"
		case '.', '。', '…':
			return "statement"
		}
	}
	return ""
}

// inflectionGlide is the pitch change a sentence's last sound gets, in semitones.
var inflectionGlide = map[string]float64{"question": 5, "exclaim": 2, "statement": -2}

// Synthesize reveals markup as NSGo Game's typewriter does at o.Speed (see Glyphs) and voices it with v in mode, which is blip or syllable; an empty mode uses the voice's own. Each sound starts at the reveal of its first glyph and ends before the next sound starts, and is rendered from its text, the voice and the seed alone, so a word sounds the same wherever it falls.
func Synthesize(markup string, v Voice, mode string, o Options) (Result, error) {
	if mode == "" {
		mode = v.Mode
	}
	v.Mode = mode
	if err := v.Validate(); err != nil {
		return Result{}, err
	}
	if err := o.Validate(); err != nil {
		return Result{}, err
	}
	glyphs := Glyphs(markup, o.Speed, o.Pauses)
	if len(glyphs) == 0 {
		return Result{}, errors.New("the line has no text")
	}
	rate := float64(o.Rate)
	type span struct {
		first, last int
		key, text   string
		vowel       byte
		onset       string
	}
	var spans []span
	switch mode {
	case ModeBlip:
		k := 0
		for i, g := range glyphs {
			if g.Icon || !voiced(g.Rune) {
				continue
			}
			if k%o.Every == 0 {
				key := strings.ToLower(g.Text)
				r := baseLetter(g.Rune)
				vowel := byte(0)
				if isVowelLetter(r) {
					vowel = byte(r)
				} else {
					vowel = "aeiou"[hash64(o.Seed, "vowel", key)%5]
				}
				spans = append(spans, span{first: i, last: i, key: key, text: g.Text, vowel: vowel})
			}
			k++
		}
	case ModeSyllable:
		for _, s := range Syllables(glyphs) {
			var b strings.Builder
			for gi := s.First; gi <= s.Last; gi++ {
				b.WriteString(glyphs[gi].Text)
			}
			spans = append(spans, span{first: s.First, last: s.Last, key: s.Text, text: b.String(), vowel: s.Vowel, onset: s.Onset})
		}
	}

	events := make([]Event, len(spans))
	end := RevealEnd(glyphs)
	for n, s := range spans {
		// The time to the next sound, summed from the glyphs' gaps so equal text gives equal lengths.
		next := len(glyphs)
		if n+1 < len(spans) {
			next = spans[n+1].first
		}
		room := 0.0
		for gi := s.first; gi < next; gi++ {
			room += glyphs[gi].Gap
		}
		want := v.Blip
		if mode == ModeSyllable {
			want = 0
			for gi := s.first; gi <= s.last; gi++ {
				want += glyphs[gi].Gap
			}
			want = min(max(want, v.Blip), 4*v.Blip)
		}
		dur := min(want, 0.92*room)
		ev := Event{Text: s.text, Start: glyphs[s.first].Reveal, Vowel: vowelName(s.vowel), Onset: s.onset}
		for gi := s.first; gi <= s.last; gi++ {
			ev.Glyphs = append(ev.Glyphs, gi)
		}
		ev.StartFrame = int(math.Round(ev.Start * rate))
		ev.Frames = max(1, int(math.Round(dur*rate)))
		ev.End = ev.Start + float64(ev.Frames)/rate
		ev.Pitch = letterPitch(v, o.Seed, s.key)
		ev.Glide = v.Glide
		if inf := inflection(glyphs, s.last); inf != "" {
			ev.Inflection = inf
			ev.Glide += inflectionGlide[inf]
		}
		events[n] = ev
		end = max(end, ev.End)
	}

	frames := int(math.Ceil((end + Tail) * rate))
	buf := &audioconv.Buffer{SampleRate: o.Rate, Channels: 1, Samples: make([]float64, frames)}
	for n, ev := range events {
		s := spans[n]
		gain := 0.8
		if ev.Inflection == "exclaim" {
			gain = 0.95
		}
		samples := render(v, ev, s.vowel, hash64(o.Seed, "noise", mode, s.key, ev.Inflection), o.Rate, gain)
		for i, x := range samples {
			buf.Samples[ev.StartFrame+i] += x
		}
	}
	return Result{Glyphs: glyphs, Events: events, Buf: buf}, nil
}

func vowelName(v byte) string {
	if v == 0 {
		return "schwa"
	}
	return string(v)
}

// resonator is an RBJ band-pass biquad with 0 dB peak gain.
type resonator struct {
	b0, b2, a1, a2 float64
	x1, x2, y1, y2 float64
}

// newResonator centres a resonator on f Hz with a bandwidth of bw Hz.
func newResonator(f, bw float64, rate int) *resonator {
	f = min(f, 0.45*float64(rate))
	w := 2 * math.Pi * f / float64(rate)
	alpha := math.Sin(w) / (2 * f / bw)
	a0 := 1 + alpha
	return &resonator{b0: alpha / a0, b2: -alpha / a0, a1: -2 * math.Cos(w) / a0, a2: (1 - alpha) / a0}
}

func (r *resonator) step(x float64) float64 {
	y := r.b0*x + r.b2*r.x2 - r.a1*r.y1 - r.a2*r.y2
	r.x2, r.x1 = r.x1, x
	r.y2, r.y1 = r.y1, y
	return y
}

// polyBLEP smooths the step of a naive saw or square at phase t for a phase increment dt.
func polyBLEP(t, dt float64) float64 {
	switch {
	case t < dt:
		t /= dt
		return t + t - t*t - 1
	case t > 1-dt:
		t = (t - 1) / dt
		return t*t + t + t + 1
	}
	return 0
}

// render synthesizes one event: the voice's oscillator through the vowel's formants under an envelope, after a noise burst for a syllable's consonant onset, scaled to peak at gain.
func render(v Voice, ev Event, vowel byte, seed uint64, rate int, gain float64) []float64 {
	n := ev.Frames
	fs := float64(rate)
	rng := rand.New(rand.NewPCG(seed, 0x626162626c65)) // "babble"
	out := make([]float64, n)

	// Onset burst: a band of noise in front of the vowel, which starts part way into it.
	var burst, burstF, burstBW float64
	switch ev.Onset {
	case OnsetPlosive:
		burst, burstF, burstBW = 0.012, 1800+900*unit(seed>>3), 1600
	case OnsetSibilant:
		burst, burstF, burstBW = 0.035, 6200+600*unit(seed>>5), 3000
	case OnsetFricative:
		burst, burstF, burstBW = 0.022, 3200, 3500
	}
	burstN := min(int(burst*fs), n/2)
	voiceAt := burstN / 2
	if burstN > 0 {
		bp := newResonator(burstF, burstBW, rate)
		for i := range burstN {
			x := float64(i) / float64(burstN)
			env := math.Exp(-4*x) * min(1, float64(i)/(0.002*fs))
			out[i] += 0.6 * env * bp.step(rng.Float64()*2-1)
		}
	}

	f := formants[vowel]
	scale := v.Formant
	res := [3]*resonator{newResonator(f[0]*scale, 90*scale, rate), newResonator(f[1]*scale, 110*scale, rate), newResonator(f[2]*scale, 150*scale, rate)}
	fgain := [3]float64{1, 0.55, 0.25}
	lpA := 0.0
	if v.LowPass > 0 {
		lpA = 1 - math.Exp(-2*math.Pi*v.LowPass/fs)
	}
	var lp, phase float64
	vn := n - voiceAt
	attack := max(1, min(int(0.005*fs), vn/4))
	release := max(1, min(int(0.02*fs), vn/3))
	for i := range vn {
		t := float64(i) / fs
		x := float64(i) / float64(vn)
		st := ev.Glide*x + v.Vibrato*math.Sin(2*math.Pi*6*t)
		hz := ev.Pitch * math.Pow(2, st/12)
		dt := hz / fs
		var src float64
		switch v.Wave {
		case WaveSine:
			src = math.Sin(2 * math.Pi * phase)
		case WaveTriangle:
			src = 4*math.Abs(phase-0.5) - 1
		case WaveSaw:
			src = 2*phase - 1 - polyBLEP(phase, dt)
		case WaveSquare:
			src = 1.0
			if phase >= 0.5 {
				src = -1
			}
			src += polyBLEP(phase, dt) - polyBLEP(math.Mod(phase+0.5, 1), dt)
		case WaveNoise:
			src = rng.Float64()*2 - 1
		}
		if v.Breath > 0 && v.Wave != WaveNoise {
			src = (1-v.Breath)*src + v.Breath*(rng.Float64()*2-1)
		}
		phase += dt
		phase -= math.Floor(phase)
		y := 0.4 * src
		for k, r := range res {
			y += fgain[k] * r.step(src)
		}
		if lpA > 0 {
			lp += lpA * (y - lp)
			y = lp
		}
		if v.Buzz > 0 {
			y *= 0.55 + 0.45*math.Sin(2*math.Pi*v.Buzz*t)
		}
		env := math.Exp(-1.5 * x)
		if i < attack {
			env *= float64(i) / float64(attack)
		}
		if r := vn - 1 - i; r < release {
			env *= 0.5 - 0.5*math.Cos(math.Pi*float64(r)/float64(release))
		}
		out[voiceAt+i] += env * y
	}
	peak := 0.0
	for _, x := range out {
		peak = max(peak, math.Abs(x))
	}
	if peak > 0 {
		g := gain / peak
		for i := range out {
			out[i] *= g
		}
	}
	return out
}
