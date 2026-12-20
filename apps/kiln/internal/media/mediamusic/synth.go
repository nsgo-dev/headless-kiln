package mediamusic

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasfx"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// Oscillator shapes.
const (
	oscPulse = iota
	oscTriangle
	oscTable
)

// instrument is how a channel sounds a note: an oscillator, an attack, decay to sustain and release envelope (seconds, sustain a level), the share of the note it is held, its gain and whether it has delayed vibrato.
type instrument struct {
	osc                    int
	duty                   float64
	attack, decay, sustain float64
	release, hold, gain    float64
	vibrato                bool
	table                  *[32]float64
}

// Vibrato: depth in semitones, rate in Hz, delay and fade-in in seconds.
const (
	vibratoDepth = 0.25
	vibratoRate  = 5.5
	vibratoDelay = 0.2
	vibratoFade  = 0.2
)

// instrument returns channel ch's instrument.
func (s *Song) instrument(ch int) instrument {
	switch ch {
	case Lead:
		return instrument{osc: oscPulse, duty: s.Mood.LeadDuty, attack: 0.004, decay: 0.12, sustain: 0.7, release: 0.08, hold: 0.92, gain: 0.22, vibrato: true}
	case Arp:
		return instrument{osc: oscPulse, duty: s.Mood.ArpDuty, attack: 0.002, decay: 0.05, sustain: 0.45, release: 0.03, hold: 0.6, gain: 0.11}
	case Bass:
		return instrument{osc: oscTriangle, attack: 0.003, sustain: 1, release: 0.03, hold: 0.9, gain: 0.38}
	case Harmony:
		t := wavetable(s.Mood.Wave)
		return instrument{osc: oscTable, attack: 0.02, decay: 0.2, sustain: 0.6, release: 0.12, hold: 0.95, gain: 0.13, table: &t}
	}
	return instrument{}
}

// wavetable returns a 32-step, 4-bit wave channel table as levels in -1..1 with no DC: soft is a sine, bright a saw and hollow a sine with its third harmonic.
func wavetable(shape string) [32]float64 {
	var t [32]float64
	var mean float64
	for i := range t {
		x := 2 * math.Pi * float64(i) / 32
		var v float64
		switch shape {
		case "bright":
			v = float64(i) / 2
		case "hollow":
			v = 8 + 7*(math.Sin(x)+0.5*math.Sin(3*x))/1.3
		default:
			v = 8 + 7*math.Sin(x)
		}
		t[i] = math.Round(min(max(v, 0), 15))
		mean += t[i]
	}
	mean /= 32
	for i := range t {
		t[i] = (t[i] - mean) / 7.5
	}
	return t
}

// triangleSteps is the NES triangle channel's 32-step sequence of 4-bit levels.
var triangleSteps = func() [32]float64 {
	var t [32]float64
	for i := range 16 {
		t[i] = float64(15-i)/7.5 - 1
		t[16+i] = float64(i)/7.5 - 1
	}
	return t
}()

// polyBLEP is the band-limiting correction of a unit step at phase t (0..1) for a phase increment dt.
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

// maxTail returns the most frames a note may ring past its gate, or a drum hit at all: half a bar, so that no tail reaches past the bar after the note's own.
func (s *Song) maxTail() int {
	return (s.FrameAt(StepsPerBar) - s.FrameAt(0)) / 2
}

// place sets every note's first frame and gate from the grid. The intro's last bar, a copy of the loop's last bar, is placed exactly a loop's length of frames before it, so that its samples are the loop's.
func (s *Song) place() {
	loopSteps, loopLen := s.Bars*StepsPerBar, s.Frames-s.LoopStart
	copyFrom := (s.Intro - 1) * StepsPerBar
	for ch := range s.Channels {
		in := s.instrument(ch)
		for i := range s.Channels[ch] {
			n := &s.Channels[ch][i]
			step, shift := n.Step, 0
			if s.Intro > 0 && step >= copyFrom && step < copyFrom+StepsPerBar {
				step, shift = step+loopSteps, loopLen
			}
			n.frame = s.FrameAt(step) - shift
			n.gate = max(1, int(math.Round(float64(s.FrameAt(step+n.Len)-s.FrameAt(step))*in.hold)))
		}
	}
}

// voice renders a pitched note: its gate and then its release.
func (s *Song) voice(in instrument, n Note) []float64 {
	rate := float64(s.Rate)
	atk, dec := int(math.Round(in.attack*rate)), int(math.Round(in.decay*rate))
	rel := min(max(1, int(math.Round(in.release*rate))), s.maxTail())
	level := func(i int) float64 {
		if i < atk {
			return float64(i) / float64(atk)
		}
		if j := i - atk; j < dec {
			return 1 - (1-in.sustain)*float64(j)/float64(dec)
		}
		return in.sustain
	}
	out := make([]float64, n.gate+rel)
	f := 440 * math.Pow(2, float64(n.Pitch-69)/12)
	end := level(n.gate)
	var ph float64
	for i := range out {
		t := float64(i) / rate
		fi := f
		if in.vibrato && t > vibratoDelay {
			ramp := min(1, (t-vibratoDelay)/vibratoFade)
			fi *= math.Pow(2, vibratoDepth*ramp*math.Sin(2*math.Pi*vibratoRate*(t-vibratoDelay))/12)
		}
		dt := fi / rate
		var v float64
		switch in.osc {
		case oscPulse:
			v = -1
			if ph < in.duty {
				v = 1
			}
			v += polyBLEP(ph, dt)
			v -= polyBLEP(math.Mod(ph+1-in.duty, 1), dt)
			v -= 2*in.duty - 1
		case oscTriangle:
			v = triangleSteps[int(ph*32)%32]
		case oscTable:
			v = in.table[int(ph*32)%32]
		}
		e := end
		if i < n.gate {
			e = level(i)
		} else {
			x := float64(i-n.gate) / float64(rel)
			e *= (1 - x) * (1 - x)
		}
		out[i] = v * e * in.gain * n.Vel
		ph += dt
		ph -= math.Floor(ph)
	}
	return out
}

// drumGains are the drum hits' levels.
var drumGains = map[int]float64{Kick: 0.45, Snare: 0.3, Hat: 0.12}

// drumParams are the drum hits as sfxr sounds: the kick a pulse swept down in pitch, the snare and hat noise bursts, the hat high-passed.
var drumParams = map[int]mediasfx.Params{
	Kick:  {Wave: mediasfx.Square, Frequency: 0.3, Slide: -0.35, Sustain: 0.05, Punch: 0.5, Decay: 0.25, LowPass: 1, Volume: 0.8, NoiseSeed: 1},
	Snare: {Wave: mediasfx.Noise, Frequency: 0.55, Sustain: 0.03, Punch: 0.3, Decay: 0.22, HighPass: 0.08, LowPass: 1, Volume: 0.6, NoiseSeed: 2},
	Hat:   {Wave: mediasfx.Noise, Frequency: 0.85, Sustain: 0.005, Decay: 0.1, HighPass: 0.45, LowPass: 1, Volume: 0.5, NoiseSeed: 3},
}

// drumHits renders each drum once with kiln sfx's synthesizer at the song's rate, peak-normalized, at most maxTail long with a short fade where it is cut.
func (s *Song) drumHits() (map[int][]float64, error) {
	out := map[int][]float64{}
	for _, k := range []int{Kick, Snare, Hat} {
		buf := mediasfx.Synthesize(drumParams[k])
		if s.Rate != buf.SampleRate {
			var err error
			if buf, err = mediaaudioprep.Resample(buf, s.Rate); err != nil {
				return nil, err
			}
		}
		x := buf.Samples
		if n := s.maxTail(); len(x) > n {
			x = x[:n]
			fade := min(n, s.Rate/500)
			for i := range fade {
				x[n-1-i] *= float64(i) / float64(fade)
			}
		}
		var peak float64
		for _, v := range x {
			peak = max(peak, math.Abs(v))
		}
		for i := range x {
			x[i] *= drumGains[k] / peak
		}
		out[k] = x
	}
	return out, nil
}

// renderChannel renders channel ch. With passes 0 it is the song file: intro notes stop at the loop start and loop notes' tails past the end wrap to the loop start, or, in a stinger, stop at its end. With passes above 0 it plays the intro and then the loop passes times with every tail ringing on, as the file plays looped, for checking the seams.
func (s *Song) renderChannel(ch int, passes int, hits map[int][]float64) []float64 {
	loopLen := s.Frames - s.LoopStart
	size := s.Frames
	if passes > 0 {
		size = s.LoopStart + passes*loopLen + s.FrameAt(StepsPerBar)
	}
	out := make([]float64, size)
	in := s.instrument(ch)
	introEnd := s.Intro * StepsPerBar
	for _, n := range s.Channels[ch] {
		var x []float64
		if ch == Drums {
			h := hits[n.Pitch]
			x = make([]float64, len(h))
			for i, v := range h {
				x[i] = v * n.Vel
			}
		} else {
			x = s.voice(in, n)
		}
		inLoop := n.Step >= introEnd
		if passes > 0 {
			reps := 1
			if inLoop {
				reps = passes
			}
			for p := range reps {
				for k, v := range x {
					out[n.frame+p*loopLen+k] += v
				}
			}
			continue
		}
		for k, v := range x {
			i := n.frame + k
			if (!inLoop && i >= s.LoopStart) || (s.oneShot && i >= s.Frames) {
				break
			}
			if i >= s.Frames {
				i = s.LoopStart + (i-s.Frames)%loopLen
			}
			out[i] += v
		}
	}
	if s.oneShot && passes == 0 {
		// A stinger fades out over its last 5 ms, so whatever still rings at its end stops without a click.
		fade := min(len(out), s.Rate/200)
		for i := range fade {
			out[len(out)-1-i] *= float64(i) / float64(fade)
		}
	}
	return out
}

// Rendered is a rendered song: a mono stem per channel (nil for the wave channel when it is off) and their sum, before any loudness normalization.
type Rendered struct {
	Stems [NumChannels][]float64
	Mix   []float64
}

// Render renders the song file's channels and their mix.
func (s *Song) Render() (Rendered, error) {
	return s.render(0)
}

func (s *Song) render(passes int) (Rendered, error) {
	hits, err := s.drumHits()
	if err != nil {
		return Rendered{}, err
	}
	var r Rendered
	for ch := range NumChannels {
		if ch == Harmony && !s.Wave {
			continue
		}
		r.Stems[ch] = s.renderChannel(ch, passes, hits)
	}
	r.Mix = make([]float64, len(r.Stems[Lead]))
	for ch := range NumChannels {
		for i, v := range r.Stems[ch] {
			r.Mix[i] += v
		}
	}
	return r, nil
}

// Buffer returns samples as a mono buffer at the song's rate with its loop.
func (s *Song) Buffer(samples []float64) *audioconv.Buffer {
	return &audioconv.Buffer{SampleRate: s.Rate, Channels: 1, Samples: samples, Loop: &audioconv.Loop{Start: s.LoopStart, End: s.Frames}}
}
